package safego

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	return &buf
}

func TestCallTurnsAPanicIntoAnError(t *testing.T) {
	logs := captureLogs(t)
	err := Call(context.Background(), "close auctions", func() error {
		var rows []int
		return fmt.Errorf("row %d", rows[0])
	})
	if err == nil || !strings.Contains(err.Error(), "panic in close auctions") {
		t.Fatalf("err = %v", err)
	}
	for _, want := range []string{`"task":"close auctions"`, "index out of range", "safego_test.go"} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("log is missing %q: %s", want, logs)
		}
	}
}

func TestCallPassesResultsThrough(t *testing.T) {
	logs := captureLogs(t)
	want := errors.New("failed")
	if err := Call(context.Background(), "task", func() error { return want }); !errors.Is(err, want) {
		t.Fatalf("err = %v", err)
	}
	if err := Call(context.Background(), "task", func() error { return nil }); err != nil {
		t.Fatalf("err = %v", err)
	}
	if logs.Len() != 0 {
		t.Errorf("unexpected log: %s", logs)
	}
}

func TestRunLetsALoopContinue(t *testing.T) {
	captureLogs(t)
	runs := 0
	for range 3 {
		Run(context.Background(), "loop", func() {
			runs++
			panic("bad row")
		})
	}
	if runs != 3 {
		t.Fatalf("runs = %d, want 3", runs)
	}
}
