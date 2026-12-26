package gate

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestGate(t *testing.T) {
	g := New(1, 20*time.Millisecond)
	leave, err := g.Enter(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.Enter(context.Background()); !Busy(err) {
		t.Fatalf("second caller = %v, want busy", err)
	}
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := g.Enter(gone); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled caller = %v", err)
	}
	leave()
	if leave, err = g.Enter(context.Background()); err != nil {
		t.Fatalf("after the first left = %v", err)
	}
	leave()
}

func TestHeld(t *testing.T) {
	g := New(1, time.Millisecond).Using(64)
	before := Held()
	leave, err := g.Enter(t.Context())
	if err != nil || Held() != before+64 {
		t.Fatalf("held %d, %v", Held(), err)
	}
	if _, err := g.Enter(t.Context()); err == nil || Held() != before+64 {
		t.Fatal("a refused job holds nothing")
	}
	leave()
	if Held() != before {
		t.Fatal("a finished job holds nothing")
	}
}
