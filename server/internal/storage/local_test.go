package storage

import (
	"bytes"
	"errors"
	"testing"
)

func TestLocalRoundTrip(t *testing.T) {
	dir := t.TempDir()
	st := NewLocal(dir)
	ctx := t.Context()
	key := "11111111-1111-1111-1111-111111111111/22222222-2222-2222-2222-222222222222"
	body := []byte("pnl,2026\n")
	if err := st.Put(ctx, key, body, "text/csv"); err != nil {
		t.Fatal(err)
	}
	got, err := st.Get(ctx, key)
	if err != nil || !bytes.Equal(got, body) {
		t.Fatalf("Get() = %q %v", got, err)
	}
	if err := st.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Get(ctx, key); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after delete: %v", err)
	}
	if err := st.Put(ctx, "../escape", body, "text/plain"); err == nil {
		t.Fatal("a key that leaves the directory must fail")
	}
}

func TestDirBeside(t *testing.T) {
	if got := DirBeside("/var/lib/productexit/avatars"); got != "/var/lib/productexit/dataroom" {
		t.Fatalf("DirBeside = %s", got)
	}
	if DirBeside("") == "" {
		t.Fatal("an empty avatar dir still needs a data-room dir")
	}
}
