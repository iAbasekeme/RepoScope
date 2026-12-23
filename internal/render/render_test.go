package render

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestCount(t *testing.T) {
	tests := map[int]string{0: "0", 7: "7", 999: "999", 1000: "1,000", 12345: "12,345", 1234567: "1,234,567", -4200: "-4,200"}
	for in, want := range tests {
		if got := Count(in); got != want {
			t.Errorf("Count(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestCompact(t *testing.T) {
	tests := map[int]string{950: "950", 1000: "1k", 12345: "12.3k", 2500000: "2.5M"}
	for in, want := range tests {
		if got := Compact(in); got != want {
			t.Errorf("Compact(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestAgoAndUntil(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	ago := map[time.Duration]string{
		10 * time.Second:     "just now",
		time.Minute:          "1 minute ago",
		5 * time.Hour:        "5 hours ago",
		3 * 24 * time.Hour:   "3 days ago",
		65 * 24 * time.Hour:  "2 months ago",
		800 * 24 * time.Hour: "2 years ago",
	}
	for d, want := range ago {
		if got := Ago(now.Add(-d), now); got != want {
			t.Errorf("Ago(-%s) = %q, want %q", d, got, want)
		}
	}
	if got := Ago(time.Time{}, now); got != "never" {
		t.Errorf("Ago(zero) = %q", got)
	}

	until := map[time.Duration]string{
		-time.Second:                    "now",
		30 * time.Second:                "in 30s",
		22*time.Minute + 10*time.Second: "in 23m",
		time.Hour:                       "in 1h",
		time.Hour + 5*time.Minute:       "in 1h5m",
	}
	for d, want := range until {
		if got := Until(now.Add(d), now); got != want {
			t.Errorf("Until(+%s) = %q, want %q", d, got, want)
		}
	}
}

func TestTruncate(t *testing.T) {
	if got := Truncate("hello world", 5); got != "hell…" {
		t.Errorf("got %q", got)
	}
	if got := Truncate("héllo", 10); got != "héllo" {
		t.Errorf("got %q", got)
	}
}

func TestTableAlignmentIgnoresColor(t *testing.T) {
	st := Styler{Enabled: true}
	tb := Table{Headers: []string{"A", "B"}}
	tb.AddRow(Cell{Text: "x", Style: st.Red}, Plain("1"))
	tb.AddRow(Plain("longer"), Plain("2"))
	var buf bytes.Buffer
	if err := tb.Render(&buf); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("lines: %q", lines)
	}
	if lines[0] != "A       B" {
		t.Errorf("header = %q", lines[0])
	}
	if lines[1] != "\x1b[31mx\x1b[0m       1" {
		t.Errorf("styled row = %q", lines[1])
	}
	if lines[2] != "longer  2" {
		t.Errorf("row = %q", lines[2])
	}
}

func TestLeaders(t *testing.T) {
	got := leaders([]int{3, 9, 9, 1}, true)
	want := []bool{false, true, true, false}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("leaders = %v, want %v", got, want)
		}
	}
	for _, b := range leaders([]int{5, 5}, true) {
		if b {
			t.Error("equal values should not be highlighted")
		}
	}
}
