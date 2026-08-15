package main

import (
	"testing"
	"time"
)

// 2026-08-15 是周六
var base = time.Date(2026, 8, 15, 10, 30, 0, 0, time.UTC)

func mustParse(t *testing.T, expr string) *Schedule {
	t.Helper()
	s, err := Parse(expr)
	if err != nil {
		t.Fatalf("Parse(%q): %v", expr, err)
	}
	return s
}

func TestNextBasic(t *testing.T) {
	cases := []struct {
		expr string
		want string
	}{
		{"* * * * *", "2026-08-15 10:31"},
		{"0 * * * *", "2026-08-15 11:00"},
		{"30 * * * *", "2026-08-15 11:30"}, // 当前正好 10:30，下一次是 11:30 不是现在
		{"0 3 * * *", "2026-08-16 03:00"},
		{"0 0 1 * *", "2026-09-01 00:00"},
		{"*/15 * * * *", "2026-08-15 10:45"},
		{"0 0 * * 1", "2026-08-17 00:00"}, // 下一个周一
		{"0 0 * * 0", "2026-08-16 00:00"}, // 下一个周日
		{"0 0 * * 7", "2026-08-16 00:00"}, // 7 也是周日
		{"0 0 1 1 *", "2027-01-01 00:00"},
		{"0 0 29 2 *", "2028-02-29 00:00"}, // 闰日，得跨两年找到
		{"@daily", "2026-08-16 00:00"},
		{"@hourly", "2026-08-15 11:00"},
		{"@weekly", "2026-08-16 00:00"},
		{"@monthly", "2026-09-01 00:00"},
		{"@yearly", "2027-01-01 00:00"},
		{"0 0 1 jan *", "2027-01-01 00:00"},     // 月份用英文
		{"0 0 * * mon", "2026-08-17 00:00"},     // 星期用英文
		{"0 9-17 * * *", "2026-08-15 11:00"},    // 区间
		{"0 9,12,18 * * *", "2026-08-15 12:00"}, // 列表
		{"0 0 */10 * *", "2026-08-21 00:00"},    // 日的步长
	}
	for _, c := range cases {
		s := mustParse(t, c.expr)
		got, ok := s.Next(base)
		if !ok {
			t.Errorf("%q 算不出下次执行", c.expr)
			continue
		}
		if g := got.Format("2006-01-02 15:04"); g != c.want {
			t.Errorf("%q 下次 = %s，想要 %s", c.expr, g, c.want)
		}
	}
}

// 严格晚于基准，不能返回基准本身
func TestNextIsStrictlyAfter(t *testing.T) {
	s := mustParse(t, "30 10 * * *")
	got, ok := s.Next(base) // base 就是 10:30
	if !ok {
		t.Fatal("算不出")
	}
	if !got.After(base) {
		t.Errorf("下次 %v 应该严格晚于基准 %v", got, base)
	}
	if got.Format("2006-01-02") != "2026-08-16" {
		t.Errorf("应该是明天同一时刻，得到 %v", got)
	}
}

// cron 最反直觉的地方：日和星期都不是 * 时是「或」不是「与」
func TestDomDowIsOr(t *testing.T) {
	s := mustParse(t, "0 0 1 * 1") // 每月 1 号，或者每个周一
	times := s.NextN(base, 6)
	if len(times) < 6 {
		t.Fatalf("只算出 %d 个", len(times))
	}
	// 8/17 周一、8/24 周一、8/31 周一、9/1 是 1 号、9/7 周一...
	want := []string{"2026-08-17", "2026-08-24", "2026-08-31", "2026-09-01", "2026-09-07"}
	for i, w := range want {
		if got := times[i].Format("2006-01-02"); got != w {
			t.Errorf("第 %d 次 = %s，想要 %s", i+1, got, w)
		}
	}
}

// 有一个是 * 时就只看另一个，不是或
func TestDomDowOneStar(t *testing.T) {
	// 日是 *，只看星期
	s := mustParse(t, "0 0 * * 1")
	times := s.NextN(base, 3)
	for _, tm := range times {
		if tm.Weekday() != time.Monday {
			t.Errorf("%v 不是周一，日为 * 时应该只看星期", tm)
		}
	}
	// 星期是 *，只看日
	s = mustParse(t, "0 0 15 * *")
	times = s.NextN(base, 3)
	for _, tm := range times {
		if tm.Day() != 15 {
			t.Errorf("%v 不是 15 号", tm)
		}
	}
}

func TestNextN(t *testing.T) {
	s := mustParse(t, "0 */6 * * *")
	times := s.NextN(base, 5)
	want := []string{
		"2026-08-15 12:00", "2026-08-15 18:00",
		"2026-08-16 00:00", "2026-08-16 06:00", "2026-08-16 12:00",
	}
	if len(times) != 5 {
		t.Fatalf("想要 5 个，得到 %d", len(times))
	}
	for i, w := range want {
		if got := times[i].Format("2006-01-02 15:04"); got != w {
			t.Errorf("第 %d 个 = %s，想要 %s", i+1, got, w)
		}
	}
}

func TestPrev(t *testing.T) {
	s := mustParse(t, "0 3 * * *")
	got, ok := s.Prev(base)
	if !ok {
		t.Fatal("算不出上次")
	}
	if g := got.Format("2006-01-02 15:04"); g != "2026-08-15 03:00" {
		t.Errorf("上次 = %s，想要 2026-08-15 03:00", g)
	}
	if !got.Before(base) {
		t.Error("上次应该早于基准")
	}
}

// 永远不成立的表达式要老实说算不出，不能死循环
func TestNextImpossible(t *testing.T) {
	s := mustParse(t, "0 0 30 2 *") // 2 月 30 日
	if _, ok := s.Next(base); ok {
		t.Error("2 月 30 日不该有匹配时刻")
	}
	if len(s.NextN(base, 3)) != 0 {
		t.Error("NextN 也该是空的")
	}
}

func TestParseErrors(t *testing.T) {
	cases := []string{
		"",
		"* * * *",      // 少一段
		"* * * * * *",  // 六段（Quartz 方言，明确不支持）
		"60 * * * *",   // 分钟越界
		"* 24 * * *",   // 小时越界
		"* * 32 * *",   // 日越界
		"* * * 13 *",   // 月越界
		"* * * * 8",    // 星期越界
		"abc * * * *",  // 不是数字
		"*/0 * * * *",  // 步长为 0
		"*/-1 * * * *", // 负步长
		"1,,2 * * * *", // 空的列表项
		"* * * xyz *",  // 月份名不认识
	}
	for _, c := range cases {
		if _, err := Parse(c); err == nil {
			t.Errorf("%q 应该报错", c)
		}
	}
}

// 六段式要给出明确提示，而不是笼统说格式错
func TestParseSixFieldsHint(t *testing.T) {
	_, err := Parse("0 0 3 * * *")
	if err == nil {
		t.Fatal("应该报错")
	}
	if !contains(err.Error(), "6 段") {
		t.Errorf("错误信息该提到 6 段: %v", err)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}

// 跨界的星期区间，比如周五到周一
func TestWrappedRange(t *testing.T) {
	s := mustParse(t, "0 0 * * fri-mon")
	want := map[time.Weekday]bool{
		time.Friday: true, time.Saturday: true,
		time.Sunday: true, time.Monday: true,
	}
	for _, tm := range s.NextN(base, 8) {
		if !want[tm.Weekday()] {
			t.Errorf("%v（%v）不在 fri-mon 范围内", tm.Format("2006-01-02"), tm.Weekday())
		}
	}
}

// 5/10 表示从 5 开始每隔 10，不是「第 5 个每 10」
func TestStepFromValue(t *testing.T) {
	s := mustParse(t, "5/20 * * * *")
	times := s.NextN(base, 3)
	want := []string{"10:45", "11:05", "11:25"}
	for i, w := range want {
		if got := times[i].Format("15:04"); got != w {
			t.Errorf("第 %d 个 = %s，想要 %s", i+1, got, w)
		}
	}
}

func TestDescribe(t *testing.T) {
	cases := map[string]string{
		"* * * * *":   "每分钟",
		"*/5 * * * *": "每 5 分钟",
		"0 * * * *":   "每小时的 0分",
		"0 3 * * *":   "3点0分",
		"0 0 * * 1":   "0点0分，周一",
		"0 0 1 * *":   "0点0分，每月 1号",
		"0 0 1 * 1":   "0点0分，每月 1号 或 周一",
		"0 0 1 1 *":   "0点0分，每月 1号，只在 1月",
	}
	for expr, want := range cases {
		s := mustParse(t, expr)
		if got := s.Describe(); got != want {
			t.Errorf("Describe(%q) = %q，想要 %q", expr, got, want)
		}
	}
}

// 位图去重：重复写的值不该造成任何影响
func TestDuplicateValues(t *testing.T) {
	a := mustParse(t, "0,0,0 3 * * *")
	b := mustParse(t, "0 3 * * *")
	if a.Minute != b.Minute {
		t.Error("重复的值应该被位图自动去重")
	}
}

// ? 和 * 等价，Quartz 习惯写 ?
func TestQuestionMark(t *testing.T) {
	a := mustParse(t, "0 0 * * ?")
	b := mustParse(t, "0 0 * * *")
	if a.Dow != b.Dow || a.dowStar != b.dowStar {
		t.Error("? 应该和 * 等价")
	}
}
