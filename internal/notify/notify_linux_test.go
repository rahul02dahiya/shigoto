//go:build linux

package notify

import (
	"context"
	"testing"
)

func TestFallbackAndSuccess(t *testing.T) {
	if got := send(context.Background(), false, "/does/not/exist", "completed", "uncommitted", "pending"); got != "disabled" {
		t.Fatal(got)
	}
	if got := send(context.Background(), true, "/does/not/exist", "completed", "uncommitted", "pending"); got != "unavailable" {
		t.Fatal(got)
	}
	if got := send(context.Background(), true, "/usr/bin/true", "completed", "uncommitted", "pending"); got != "sent" {
		t.Fatal(got)
	}
}
