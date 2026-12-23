package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/service"
)

func send(h http.Handler, method, path, contentType string, body []byte, header http.Header) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	req.Header = header.Clone()
	req.Header.Set("Content-Type", contentType)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func reviewForm(t *testing.T, files map[string]string) (string, []byte) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	day := time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly)
	_ = w.WriteField("periodFrom", day)
	_ = w.WriteField("periodTo", day)
	for name, data := range files {
		f, err := w.CreateFormFile("files", name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(f, data)
	}
	_ = w.Close()
	return w.FormDataContentType(), buf.Bytes()
}

func TestChannelEndpoints(t *testing.T) {
	pool := newUnsubscribePool(t)
	ctx := context.Background()
	signer := auth.NewSigner("0123456789abcdef0123456789abcdef", 15*time.Minute)
	authSvc, err := service.NewAuthService(pool, signer, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(Deps{
		Logger: slog.New(slog.DiscardHandler), DB: pool, Auth: authSvc, Signer: signer,
		Admin: service.NewAdminService(pool), Studio: service.NewStudioService(pool),
	})
	tokenFor := func(role string) (uuid.UUID, http.Header) {
		id := insertOptionalUser(t, pool, "Channel "+role)
		execOptional(t, pool, `UPDATE users SET platform_role = $2 WHERE id = $1`, id, role)
		t.Cleanup(func() {
			_, _ = pool.Exec(ctx, `DELETE FROM audit_log WHERE actor_id = $1`, id)
			_, _ = pool.Exec(ctx, `DELETE FROM products WHERE owner_id = $1`, id)
		})
		access, _, err := signer.Sign(id, "x@example.com")
		if err != nil {
			t.Fatal(err)
		}
		return id, http.Header{"Authorization": {"Bearer " + access}}
	}
	_, admin := tokenFor("admin")
	_, support := tokenFor("support")
	seller, owner := tokenFor("user")
	_, stranger := tokenFor("user")

	var productID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO products (owner_id, name, tagline, category, billing_model, stage, asset_type, started_on)
		VALUES ($1, 'Channel', '', 'education', 'subscription', 'pre_revenue', 'social_channel', current_date) RETURNING id`, seller).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/studio/products/" + productID.String() + "/channel"
	const js = "application/json"
	details := []byte(`{"platform":"youtube","channelUrl":"youtube.com/@channeltest/videos","niche":"Finance","subscribers":10,"monthlyViews":20,
		"monetized":true,"brandAccount":true,"activeStrikes":0,"contentNotes":"","monthlyRevenueCents":5000,"monthlyProfitCents":null}`)

	if rec := send(h, http.MethodPut, base, js, details, stranger); rec.Code != http.StatusNotFound {
		t.Fatalf("stranger = %d", rec.Code)
	}
	if rec := send(h, http.MethodPut, base, js, []byte(`{"platform":"youtube"}`), owner); rec.Code != http.StatusBadRequest {
		t.Fatalf("incomplete = %d", rec.Code)
	}
	rec := send(h, http.MethodPut, base, js, details, owner)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"channelUrl":"https://www.youtube.com/@channeltest"`) || !strings.Contains(rec.Body.String(), `"channelReview":null`) {
		t.Fatalf("save = %d %s", rec.Code, rec.Body)
	}

	// Uploads.
	ct, body := reviewForm(t, map[string]string{"a.html": "<html></html>"})
	if rec := send(h, http.MethodPost, base+"/revenue-review", ct, body, owner); rec.Code != http.StatusBadRequest {
		t.Fatalf("html = %d", rec.Code)
	}
	ct, body = reviewForm(t, map[string]string{"1": "a", "2": "a", "3": "a", "4": "a", "5": "a", "6": "a"})
	if rec := send(h, http.MethodPost, base+"/revenue-review", ct, body, owner); rec.Code != http.StatusBadRequest {
		t.Fatalf("six files = %d", rec.Code)
	}
	ct, body = reviewForm(t, map[string]string{"big.csv": strings.Repeat("a", maxChannelReviewRequestBytes)})
	if rec := send(h, http.MethodPost, base+"/revenue-review", ct, body, owner); rec.Code != http.StatusBadRequest {
		t.Fatalf("oversized = %d", rec.Code)
	}
	if rec := send(h, http.MethodPost, base+"/revenue-review", js, []byte(`{}`), owner); rec.Code != http.StatusBadRequest {
		t.Fatalf("not multipart = %d", rec.Code)
	}
	ct, body = reviewForm(t, map[string]string{"adsense.csv": "month,revenue\n1,2\n"})
	if rec := send(h, http.MethodPost, base+"/revenue-review", ct, body, stranger); rec.Code != http.StatusNotFound {
		t.Fatalf("stranger's upload = %d", rec.Code)
	}
	rec = send(h, http.MethodPost, base+"/revenue-review", ct, body, owner)
	var saved struct {
		Product struct{ ChannelReview models.ChannelReview }
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &saved); err != nil || rec.Code != http.StatusOK || len(saved.Product.ChannelReview.Files) != 1 {
		t.Fatalf("upload = %d %s", rec.Code, rec.Body)
	}
	review := saved.Product.ChannelReview

	// Staff routes are for admins only.
	reviews := "/api/v1/admin/channel-reviews"
	file := reviews + "/" + review.ID.String() + "/files/" + review.Files[0].ID.String()
	decision := reviews + "/" + review.ID.String() + "/decision"
	setting := "/api/v1/admin/settings/channel-listings"
	for _, rt := range []struct{ method, path string }{
		{http.MethodGet, reviews}, {http.MethodGet, file}, {http.MethodPost, decision}, {http.MethodGet, setting}, {http.MethodPut, setting},
	} {
		if rec := do(h, rt.method, rt.path, nil); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s anonymous = %d", rt.method, rt.path, rec.Code)
		}
		for _, hdr := range []http.Header{support, owner} {
			if rec := do(h, rt.method, rt.path, hdr); rec.Code != http.StatusForbidden {
				t.Errorf("%s %s = %d, want 403", rt.method, rt.path, rec.Code)
			}
		}
	}
	if rec := do(h, http.MethodGet, reviews+"?status=nope", admin); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown status = %d", rec.Code)
	}
	if rec := do(h, http.MethodGet, reviews, admin); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), review.ID.String()) {
		t.Errorf("queue = %d %s", rec.Code, rec.Body)
	}
	rec = do(h, http.MethodGet, file, admin)
	if rec.Code != http.StatusOK || rec.Body.String() != "month,revenue\n1,2\n" || rec.Header().Get("X-Content-Type-Options") != "nosniff" ||
		rec.Header().Get("Content-Disposition") != "attachment; filename=adsense.csv" || rec.Header().Get("Content-Type") != "application/octet-stream" {
		t.Errorf("download = %d %v", rec.Code, rec.Header())
	}
	if rec := send(h, http.MethodPost, decision, js, []byte(`{"decision":"decline"}`), admin); rec.Code != http.StatusBadRequest {
		t.Errorf("decline without a reason = %d", rec.Code)
	}
	if rec := send(h, http.MethodPost, decision, js, []byte(`{"decision":"approve"}`), admin); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"review":{`) || !strings.Contains(rec.Body.String(), `"status":"approved"`) {
		t.Errorf("approve = %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, http.MethodDelete, base+"/revenue-review", owner); rec.Code != http.StatusConflict {
		t.Errorf("withdraw with nothing pending = %d", rec.Code)
	}

	// The switch. Other packages' tests change it in the same database, so this
	// one never writes it (TestAdminChannelListingsSetting does).
	if rec := send(h, http.MethodPut, setting, js, []byte(`{}`), admin); rec.Code != http.StatusBadRequest {
		t.Errorf("empty setting = %d", rec.Code)
	}
	if rec := do(h, http.MethodGet, setting, admin); rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), `{"enabled":`) {
		t.Errorf("read = %d %s", rec.Code, rec.Body)
	}
}
