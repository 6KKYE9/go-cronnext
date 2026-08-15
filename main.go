package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"
)

func main() {
	n := flag.Int("n", 5, "算出接下来几次")
	from := flag.String("from", "", "从哪个时刻算起，默认现在")
	prev := flag.Bool("prev", false, "反过来算上一次该在什么时候")
	quiet := flag.Bool("q", false, "只输出时间，不带说明")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "用法: cronnext [选项] <cron 表达式>")
		fmt.Fprintln(os.Stderr, `  cronnext "0 3 * * *"`)
		fmt.Fprintln(os.Stderr, `  cronnext -n 10 "*/15 * * * *"`)
		fmt.Fprintln(os.Stderr, `  cronnext @daily`)
		flag.PrintDefaults()
	}
	flag.Parse()

	if flag.NArg() == 0 {
		flag.Usage()
		os.Exit(2)
	}
	// cron 表达式带空格，shell 没加引号时会被拆开，拼回来
	expr := strings.Join(flag.Args(), " ")

	s, err := Parse(expr)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	ref := time.Now()
	if *from != "" {
		t, err := parseWhen(*from)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		ref = t
	}

	if !*quiet {
		fmt.Printf("表达式  %s\n", s.Expr)
		fmt.Printf("含义    %s\n", s.Describe())
		fmt.Printf("基准    %s\n\n", ref.Format("2006-01-02 15:04:05 Mon"))
	}

	if *prev {
		t, ok := s.Prev(ref)
		if !ok {
			fmt.Fprintln(os.Stderr, "往前四年都没有匹配的时刻")
			os.Exit(1)
		}
		fmt.Println(t.Format("2006-01-02 15:04 Mon"))
		return
	}

	times := s.NextN(ref, *n)
	if len(times) == 0 {
		fmt.Fprintln(os.Stderr, "这个表达式永远不会触发，检查一下日和月是不是配不上（比如 2 月 30 日）")
		os.Exit(1)
	}
	for i, t := range times {
		if *quiet {
			fmt.Println(t.Format("2006-01-02 15:04"))
			continue
		}
		fmt.Printf("%d. %s  （%s后）\n", i+1,
			t.Format("2006-01-02 15:04 Mon"), until(ref, t))
	}
}

func parseWhen(s string) (time.Time, error) {
	for _, l := range []string{
		"2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02",
	} {
		if t, err := time.Parse(l, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("看不懂的时间: %q（试试 2026-08-15 14:30）", s)
}

// until 说还有多久，只留最大的两个单位
func until(from, to time.Time) string {
	d := to.Sub(from)
	if d < time.Minute {
		return fmt.Sprintf("%d 秒", int(d.Seconds()))
	}
	var parts []string
	for _, u := range []struct {
		name string
		size time.Duration
	}{
		{"天", 24 * time.Hour}, {"小时", time.Hour}, {"分", time.Minute},
	} {
		if d < u.size {
			continue
		}
		k := d / u.size
		d -= k * u.size
		parts = append(parts, fmt.Sprintf("%d %s", k, u.name))
		if len(parts) == 2 {
			break
		}
	}
	if len(parts) == 0 {
		return "不到 1 分钟"
	}
	return strings.Join(parts, " ")
}
