package service

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
)

func TestCleanProfile(t *testing.T) {
	got, err := cleanProfile("  Ada ", "Lovelace", "Ada@Example.com", "  Built engines. ", []string{" Math ", "Math", "", "Engines"})
	if err != nil {
		t.Fatal(err)
	}
	if got.first != "Ada" || got.last != "Lovelace" || got.display != "Ada Lovelace" || got.email != "ada@example.com" {
		t.Fatalf("fields: %+v", got)
	}
	if len(got.expertise) != 2 || got.expertise[0] != "Math" || got.about != "Built engines." {
		t.Fatalf("text: %+v", got)
	}
	if _, err := cleanProfile("", "Lovelace", "ada@example.com", "", nil); err == nil {
		t.Fatal("expected a missing first name to fail")
	}
	tooMany := make([]string, 13)
	for i := range tooMany {
		tooMany[i] = strings.Repeat("a", i+1)
	}
	if _, err := cleanProfile("Ada", "Lovelace", "ada@example.com", "", tooMany); err == nil {
		t.Fatal("expected too many qualifications to fail")
	}
}

func TestCleanWorkLocation(t *testing.T) {
	state, city, err := cleanWorkLocation("ca", "  Oakland ")
	if err != nil || state != "CA" || city != "Oakland" {
		t.Fatalf("%s %s %v", state, city, err)
	}
	if _, _, err := cleanWorkLocation("ZZ", ""); err == nil {
		t.Fatal("expected an unknown state to fail")
	}
}

func TestSniffImage(t *testing.T) {
	if ext, ok := sniffImage([]byte{0xFF, 0xD8, 0xFF, 0x00}); !ok || ext != ".jpg" {
		t.Fatalf("jpeg: %s %v", ext, ok)
	}
	png := []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 0x00}
	if ext, ok := sniffImage(png); !ok || ext != ".png" {
		t.Fatalf("png: %s %v", ext, ok)
	}
	if _, ok := sniffImage([]byte("GIF89a....")); ok {
		t.Fatal("gif should be rejected")
	}
}

func TestCheckrNotConfigured(t *testing.T) {
	svc := NewProfileService(nil, nil, ProfileOptions{})
	_, _, err := svc.StartBackgroundCheck(t.Context(), uuid.Nil, "CA", "")
	var apiErr *apierr.Error
	if !errors.As(err, &apiErr) || apiErr.Status != 503 {
		t.Fatalf("got %v", err)
	}
}

func TestWebhookRejectsBadSignature(t *testing.T) {
	svc := NewProfileService(nil, nil, ProfileOptions{WebhookSecret: "secret"})
	err := svc.HandleCheckrWebhook(t.Context(), []byte(`{"type":"report.completed"}`), "deadbeef")
	var apiErr *apierr.Error
	if !errors.As(err, &apiErr) || apiErr.Code != "UNAUTHORIZED" {
		t.Fatalf("got %v", err)
	}
}
