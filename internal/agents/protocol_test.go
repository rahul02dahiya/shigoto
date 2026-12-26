package agents

import (
	"strings"
	"testing"
)

func TestProtocol(t *testing.T) {
	first := `{"v":1,"runId":"a","seq":1,"type":"started","ts":"2026-01-01T00:00:00Z","payload":{}}`
	last := `{"v":1,"runId":"a","seq":2,"type":"completed","ts":"2026-01-01T00:00:01Z","payload":{}}`
	var count int
	if err := Parse(strings.NewReader(first+"\n"+last), "a", func(Event) error { count++; return nil }); err != nil || count != 2 {
		t.Fatalf("%v count=%d", err, count)
	}
	for _, input := range []string{first, first + "\n" + strings.Replace(last, `"seq":2`, `"seq":3`, 1), last, first + "\n" + last + "\n" + last} {
		if err := Parse(strings.NewReader(input), "a", func(Event) error { return nil }); err == nil {
			t.Fatal("accepted malformed protocol")
		}
	}
	if got := SafeLog("secret\x1b[0m", []string{"secret"}); strings.Contains(got, "secret") || strings.Contains(got, "\x1b") {
		t.Fatal(got)
	}
}
