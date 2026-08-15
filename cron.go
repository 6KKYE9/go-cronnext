package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Schedule 是解析好的 cron 表达式。每个字段用位图存哪些值命中，
// 比每次遍历列表快，也省得处理重复值。
type Schedule struct {
	Minute  uint64 // 0-59
	Hour    uint64 // 0-23
	Dom     uint64 // 1-31
	Month   uint64 // 1-12
	Dow     uint64 // 0-6，0 是周日
	domStar bool   // 日字段是不是 *，决定 dom/dow 怎么组合
	dowStar bool
	Expr    string
}

type field struct {
	name     string
	min, max int
	names    map[string]int
}

var (
	fMinute = field{"分钟", 0, 59, nil}
	fHour   = field{"小时", 0, 23, nil}
	fDom    = field{"日", 1, 31, nil}
	fMonth  = field{"月", 1, 12, map[string]int{
		"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6,
		"jul": 7, "aug": 8, "sep": 9, "oct": 10, "nov": 11, "dec": 12,
	}}
	fDow = field{"星期", 0, 6, map[string]int{
		"sun": 0, "mon": 1, "tue": 2, "wed": 3, "thu": 4, "fri": 5, "sat": 6,
	}}
)

// 常见的简写，省得每次去查五个星号的顺序
var macros = map[string]string{
	"@yearly":   "0 0 1 1 *",
	"@annually": "0 0 1 1 *",
	"@monthly":  "0 0 1 * *",
	"@weekly":   "0 0 * * 0",
	"@daily":    "0 0 * * *",
	"@midnight": "0 0 * * *",
	"@hourly":   "0 * * * *",
}

// Parse 解析五段式 cron。不支持秒，因为标准 crontab 就是五段，
// 六段的那套是 Quartz 的方言，混在一起只会让人搞错。
func Parse(expr string) (*Schedule, error) {
	orig := strings.TrimSpace(expr)
	e := strings.ToLower(orig)
	if m, ok := macros[e]; ok {
		e = m
	}
	parts := strings.Fields(e)
	if len(parts) == 6 {
		return nil, fmt.Errorf("给了 6 段，这里只认标准的 5 段（分 时 日 月 周），秒级请用别的工具")
	}
	if len(parts) != 5 {
		return nil, fmt.Errorf("cron 得是 5 段，实际 %d 段: %q", len(parts), orig)
	}

	s := &Schedule{Expr: orig}
	var err error
	if s.Minute, err = parseField(parts[0], fMinute); err != nil {
		return nil, err
	}
	if s.Hour, err = parseField(parts[1], fHour); err != nil {
		return nil, err
	}
	if s.Dom, err = parseField(parts[2], fDom); err != nil {
		return nil, err
	}
	if s.Month, err = parseField(parts[3], fMonth); err != nil {
		return nil, err
	}
	if s.Dow, err = parseField(parts[4], fDow); err != nil {
		return nil, err
	}
	s.domStar = isStar(parts[2])
	s.dowStar = isStar(parts[4])
	return s, nil
}

func isStar(s string) bool {
	return s == "*" || s == "?"
}

// parseField 处理一个字段，认 *、1、1-5、*/2、1-10/3、逗号列表
func parseField(s string, f field) (uint64, error) {
	var bits uint64
	for _, part := range strings.Split(s, ",") {
		b, err := parseRange(strings.TrimSpace(part), f)
		if err != nil {
			return 0, err
		}
		bits |= b
	}
	if bits == 0 {
		return 0, fmt.Errorf("%s字段 %q 一个值都没匹配上", f.name, s)
	}
	return bits, nil
}

func parseRange(s string, f field) (uint64, error) {
	if s == "" {
		return 0, fmt.Errorf("%s字段有个空的部分，多打了逗号？", f.name)
	}
	step := 1
	if i := strings.Index(s, "/"); i >= 0 {
		var err error
		step, err = strconv.Atoi(s[i+1:])
		if err != nil || step <= 0 {
			return 0, fmt.Errorf("%s字段的步长 %q 不对，得是正整数", f.name, s[i+1:])
		}
		s = s[:i]
	}

	lo, hi := f.min, f.max
	switch {
	case s == "*" || s == "?":
		// 全范围，lo hi 已经是了
	case strings.Contains(s, "-"):
		ps := strings.SplitN(s, "-", 2)
		var err error
		if lo, err = parseValue(ps[0], f); err != nil {
			return 0, err
		}
		if hi, err = parseValue(ps[1], f); err != nil {
			return 0, err
		}
		if lo > hi {
			// 跨界的范围比如 fri-mon，拆成两段
			var bits uint64
			for v := lo; v <= f.max; v += step {
				bits |= 1 << uint(v)
			}
			for v := f.min; v <= hi; v += step {
				bits |= 1 << uint(v)
			}
			return bits, nil
		}
	default:
		v, err := parseValue(s, f)
		if err != nil {
			return 0, err
		}
		if step > 1 {
			// 5/10 表示从 5 开始每隔 10，crontab 的实际行为就是这样
			hi = f.max
			lo = v
		} else {
			lo, hi = v, v
		}
	}

	var bits uint64
	for v := lo; v <= hi; v += step {
		bits |= 1 << uint(v)
	}
	return bits, nil
}

func parseValue(s string, f field) (int, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if f.names != nil {
		if v, ok := f.names[s]; ok {
			return v, nil
		}
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("%s字段看不懂 %q", f.name, s)
	}
	// 星期里 7 也是周日，很多 crontab 都这么写
	if f.name == "星期" && v == 7 {
		return 0, nil
	}
	if v < f.min || v > f.max {
		return 0, fmt.Errorf("%s字段的 %d 超出范围 %d-%d", f.name, v, f.min, f.max)
	}
	return v, nil
}

// Next 返回严格晚于 from 的下一个执行时刻。
// 一分钟一分钟往前试，最多试四年——四年一定能覆盖闰年 2 月 29 日，
// 试满还没找到就是表达式永远不会成立（比如 2 月 30 日）。
func (s *Schedule) Next(from time.Time) (time.Time, bool) {
	t := from.Truncate(time.Minute).Add(time.Minute)
	limit := t.AddDate(4, 0, 0)
	for t.Before(limit) {
		if s.match(t) {
			return t, true
		}
		// 月份不对就直接跳到下个月 1 号，省掉一堆无用的分钟级迭代
		if s.Month&(1<<uint(int(t.Month()))) == 0 {
			t = time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location()).AddDate(0, 1, 0)
			continue
		}
		if !s.matchDay(t) {
			t = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location()).AddDate(0, 0, 1)
			continue
		}
		if s.Hour&(1<<uint(t.Hour())) == 0 {
			t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), 0, 0, 0, t.Location()).Add(time.Hour)
			continue
		}
		t = t.Add(time.Minute)
	}
	return time.Time{}, false
}

// NextN 连着算 n 个执行时刻
func (s *Schedule) NextN(from time.Time, n int) []time.Time {
	var out []time.Time
	cur := from
	for i := 0; i < n; i++ {
		next, ok := s.Next(cur)
		if !ok {
			break
		}
		out = append(out, next)
		cur = next
	}
	return out
}

// Prev 往前找上一个执行时刻，用来确认「上次本该几点跑」
func (s *Schedule) Prev(from time.Time) (time.Time, bool) {
	t := from.Truncate(time.Minute).Add(-time.Minute)
	limit := t.AddDate(-4, 0, 0)
	for t.After(limit) {
		if s.match(t) {
			return t, true
		}
		t = t.Add(-time.Minute)
	}
	return time.Time{}, false
}

func (s *Schedule) match(t time.Time) bool {
	return s.Minute&(1<<uint(t.Minute())) != 0 &&
		s.Hour&(1<<uint(t.Hour())) != 0 &&
		s.Month&(1<<uint(int(t.Month()))) != 0 &&
		s.matchDay(t)
}

// matchDay 是 cron 最反直觉的地方：日和星期两个字段是「或」不是「与」。
// "0 0 1 * 1" 是「每月 1 号，加上每个周一」，不是「1 号且是周一」。
// 但只有当两个字段都不是 * 时才是或；有一个是 * 就只看另一个。
func (s *Schedule) matchDay(t time.Time) bool {
	domHit := s.Dom&(1<<uint(t.Day())) != 0
	dowHit := s.Dow&(1<<uint(int(t.Weekday()))) != 0
	if s.domStar && s.dowStar {
		return true
	}
	if s.domStar {
		return dowHit
	}
	if s.dowStar {
		return domHit
	}
	return domHit || dowHit
}

// Describe 把表达式说成人话，方便 review crontab 的时候快速确认
func (s *Schedule) Describe() string {
	var b strings.Builder
	b.WriteString(describeTime(s))
	if !s.domStar || !s.dowStar {
		b.WriteString("，")
		b.WriteString(describeDay(s))
	}
	if s.Month != fullMask(fMonth) {
		b.WriteString("，只在 ")
		b.WriteString(listMonths(s.Month))
	}
	return b.String()
}

func describeTime(s *Schedule) string {
	minEvery := everyStep(s.Minute, fMinute)
	hourEvery := everyStep(s.Hour, fHour)
	minFull := s.Minute == fullMask(fMinute)
	hourFull := s.Hour == fullMask(fHour)

	switch {
	case minFull && hourFull:
		return "每分钟"
	case minEvery > 1 && hourFull:
		return fmt.Sprintf("每 %d 分钟", minEvery)
	case minFull:
		return fmt.Sprintf("%s 的每一分钟", listVals(s.Hour, "点"))
	case hourFull:
		return fmt.Sprintf("每小时的 %s", listVals(s.Minute, "分"))
	case hourEvery > 1:
		return fmt.Sprintf("每 %d 小时的 %s", hourEvery, listVals(s.Minute, "分"))
	default:
		return fmt.Sprintf("%s%s", listVals(s.Hour, "点"), listVals(s.Minute, "分"))
	}
}

func describeDay(s *Schedule) string {
	var parts []string
	if !s.domStar {
		parts = append(parts, "每月 "+listVals(s.Dom, "号"))
	}
	if !s.dowStar {
		parts = append(parts, listDows(s.Dow))
	}
	// 两个都有就是「或」，说清楚免得误会
	return strings.Join(parts, " 或 ")
}

func fullMask(f field) uint64 {
	var m uint64
	for v := f.min; v <= f.max; v++ {
		m |= 1 << uint(v)
	}
	return m
}

// everyStep 看这个位图是不是等间隔的，是就返回间隔，不是返回 0
func everyStep(bits uint64, f field) int {
	var vals []int
	for v := f.min; v <= f.max; v++ {
		if bits&(1<<uint(v)) != 0 {
			vals = append(vals, v)
		}
	}
	if len(vals) < 2 {
		return 0
	}
	step := vals[1] - vals[0]
	for i := 2; i < len(vals); i++ {
		if vals[i]-vals[i-1] != step {
			return 0
		}
	}
	// 得从 0 或字段最小值起算才叫「每 N」，不然说法会误导
	if vals[0] != f.min {
		return 0
	}
	return step
}

func listVals(bits uint64, unit string) string {
	var out []string
	for v := 0; v < 64; v++ {
		if bits&(1<<uint(v)) != 0 {
			out = append(out, strconv.Itoa(v)+unit)
		}
		if len(out) >= 6 { // 太多就省略，说人话不是列清单
			return strings.Join(out, "、") + "等"
		}
	}
	return strings.Join(out, "、")
}

var dowNames = []string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}

func listDows(bits uint64) string {
	var out []string
	for v := 0; v <= 6; v++ {
		if bits&(1<<uint(v)) != 0 {
			out = append(out, dowNames[v])
		}
	}
	return strings.Join(out, "、")
}

var monthNames = []string{"", "1月", "2月", "3月", "4月", "5月", "6月",
	"7月", "8月", "9月", "10月", "11月", "12月"}

func listMonths(bits uint64) string {
	var out []string
	for v := 1; v <= 12; v++ {
		if bits&(1<<uint(v)) != 0 {
			out = append(out, monthNames[v])
		}
	}
	return strings.Join(out, "、")
}
