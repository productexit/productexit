package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/siteinfo"
)

func TestAutofillDraft(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `<title>Ledgerly | Invoicing for freelancers</title>
			<meta name="description" content="Send invoices and get paid faster.">`)
	}))
	defer srv.Close()
	svc := NewAutofillService(siteinfo.New(siteinfo.Options{AllowPrivate: true}), slog.New(slog.DiscardHandler))

	d, err := svc.Draft(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if d.Name != "Ledgerly" || d.Tagline != "Invoicing for freelancers" || d.WebsiteURL != srv.URL {
		t.Errorf("draft = %+v", d)
	}
	if d.Category == nil || *d.Category != "finance" {
		t.Errorf("category = %v", d.Category)
	}
	if d.BillingModel != nil {
		t.Errorf("billing model guessed from nothing: %v", *d.BillingModel)
	}
	if d.TechStack == nil {
		t.Error("techStack must be an empty list, not null")
	}
}

func TestAutofillErrors(t *testing.T) {
	svc := NewAutofillService(siteinfo.New(siteinfo.Options{}), slog.New(slog.DiscardHandler))
	var ae *apierr.Error

	_, err := svc.Draft(context.Background(), "not a url")
	if !errors.As(err, &ae) || ae.Status != http.StatusBadRequest {
		t.Errorf("bad URL: %v", err)
	}
	_, err = svc.Draft(context.Background(), "http://127.0.0.1")
	if !errors.As(err, &ae) || ae.Status != http.StatusUnprocessableEntity {
		t.Errorf("private URL: %v", err)
	}
}
