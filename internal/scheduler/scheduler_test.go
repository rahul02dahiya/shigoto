package scheduler

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestProjectIsolationAndCancellation(t *testing.T) {
	s, err := New(2, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	starts := make(chan string, 3)
	run := func(id string) func(context.Context) error {
		return func(ctx context.Context) error { starts <- id; <-ctx.Done(); return ctx.Err() }
	}
	a, _ := s.Submit(context.Background(), Job{"a", "one", run("a")})
	b, _ := s.Submit(context.Background(), Job{"b", "one", run("b")})
	c, _ := s.Submit(context.Background(), Job{"c", "two", run("c")})
	first := map[string]bool{}
	for i := 0; i < 2; i++ {
		select {
		case id := <-starts:
			first[id] = true
		case <-time.After(2 * time.Second):
			t.Fatal("jobs not admitted")
		}
	}
	if !first["a"] || !first["c"] {
		t.Fatalf("wrong jobs started %v", first)
	}
	if !s.Cancel("a") {
		t.Fatal("missing active job")
	}
	select {
	case r := <-a:
		if !errors.Is(r.Err, context.Canceled) {
			t.Fatal(r)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancel timeout")
	}
	select {
	case id := <-starts:
		if id != "b" {
			t.Fatal(id)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("slot not released")
	}
	s.Close()
	for _, ch := range []<-chan Result{b, c} {
		select {
		case r := <-ch:
			if !errors.Is(r.Err, context.Canceled) {
				t.Fatal(r)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("close timeout")
		}
	}
}
