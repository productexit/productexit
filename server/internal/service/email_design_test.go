package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/gif"
	"image/png"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/storage"
)

const mailOrigin = "https://productexit.test"

func designFixture(t *testing.T) (*AdminService, uuid.UUID) {
	t.Helper()
	news, _ := newsletterFixture(t)
	pool := news.pool
	admin := newUser(t, pool, "Admin")
	cleanupUsers(t, pool, admin)
	exec(t, pool, `UPDATE users SET platform_role = 'admin' WHERE id = $1`, admin)
	t.Cleanup(func() {
		exec(t, pool, `DELETE FROM email_design`)
		exec(t, pool, `DELETE FROM email_templates WHERE updated_by = $1 OR updated_by IS NULL`, admin)
	})
	return NewAdminService(pool).WithMailer(news.mailer).WithEmailSite(storage.NewImages(t.TempDir(), nil), mailOrigin), admin
}

func textBlock(s string) []emailtpl.Block { return []emailtpl.Block{{Type: "text", Text: s}} }

func composed(t *testing.T, s *AdminService, key string) emailtpl.Rendered {
	t.Helper()
	def, _ := emailtpl.Lookup(key)
	r, err := composeEmail(context.Background(), s.pool, mailOrigin, key, def.Samples(), "")
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestSaveEmailBlocks(t *testing.T) {
	s, admin := designFixture(t)
	ctx := context.Background()
	const key = emailtpl.PasswordChanged
	blocks := []emailtpl.Block{{Type: "heading", Text: "Changed"}, {Type: "text", Text: "Hello **{{.Name}}**"}}
	v, err := s.SaveEmailTemplate(ctx, admin, key, emailtpl.Content{Subject: "Hey {{.Name}}", Body: "ignored", Blocks: blocks})
	if err != nil {
		t.Fatal(err)
	}
	if want := emailtpl.TextTemplate(blocks); v.Body != want || !v.BlocksSaved || !v.Customized || len(v.Blocks) != 2 {
		t.Fatalf("saved = %+v, want body %q", v, want)
	}
	if r := composed(t, s, key); !strings.Contains(r.HTML, ">Changed</h2>") || !strings.Contains(r.Text, "Changed\n\nHello ") || strings.Contains(r.Text, "**") {
		t.Fatalf("composed: %q\n%s", r.Text, r.HTML)
	}
	// The admin iPhone app sends only a subject and a body.
	if _, err := s.SaveEmailTemplate(ctx, admin, key, emailtpl.Content{Subject: "x", Body: "flat"}); codeOf(err) != "EMAIL_HAS_BLOCKS" {
		t.Fatalf("a text save over blocks: %v", err)
	}
	if v, err = s.ResetEmailTemplate(ctx, admin, key); err != nil || v.BlocksSaved || v.Customized {
		t.Fatalf("reset: %v %+v", err, v)
	}
	if v, err = s.SaveEmailTemplate(ctx, admin, key, emailtpl.Content{Subject: "x", Body: "flat"}); err != nil || v.Body != "flat\n" || v.BlocksSaved || len(v.Blocks) != 1 {
		t.Fatalf("a text save on a text email: %v %+v", err, v)
	}
	if _, err := s.SaveEmailTemplate(ctx, admin, key, emailtpl.Content{Subject: "x", Blocks: textBlock("{{.Nope}}")}); err == nil {
		t.Fatal("an unknown placeholder was saved")
	}
	if _, err := s.SaveEmailTemplate(ctx, admin, emailtpl.AdminSecurityAlert, emailtpl.Content{Subject: "x", Blocks: textBlock("x")}); err == nil {
		t.Fatal("the security alert was edited")
	}
}

func TestBrokenDesignsNeverStopAnEmail(t *testing.T) {
	s, admin := designFixture(t)
	const key = emailtpl.PasswordChanged
	def, _ := emailtpl.Lookup(key)
	_, builtIn, _ := emailtpl.Render(def.Subject, def.Body, def.Samples())
	for name, blocks := range map[string]string{
		"unknown type": `[{"type": "hologram"}]`,
		"not blocks":   `{"a": 1}`,
		"placeholder":  `[{"type": "text", "text": "{{.Gone}}"}]`,
	} {
		exec(t, s.pool, `INSERT INTO email_templates (key, subject, body, blocks, updated_by) VALUES ($1, 'Edited', 'Edited', $2::jsonb, $3)
			ON CONFLICT (key) DO UPDATE SET blocks = EXCLUDED.blocks`, key, blocks, admin)
		if r := composed(t, s, key); r.Text != builtIn || r.HTML == "" {
			t.Errorf("%s: sent %q", name, r.Text)
		}
	}
	exec(t, s.pool, `DELETE FROM email_templates WHERE key = $1`, key)
	for _, design := range []string{`{"textColor": "red;}"}`, `[1]`, `{"font": 4}`} {
		exec(t, s.pool, `INSERT INTO email_design (design) VALUES ($1::jsonb) ON CONFLICT (id) DO UPDATE SET design = EXCLUDED.design`, design)
		if r := composed(t, s, key); r.Text != builtIn || !strings.Contains(r.HTML, emailtpl.DefaultDesign().TextColor) || strings.Contains(r.HTML, "red;") {
			t.Errorf("design %s was used", design)
		}
	}
}

func TestEmailDesign(t *testing.T) {
	s, admin := designFixture(t)
	ctx := context.Background()
	d := emailtpl.DefaultDesign()
	d.ButtonColor, d.PageColor, d.FooterText = "#0a7f42", "#fafad2", "1 Main St"
	p, err := s.PreviewEmailDesign(ctx, admin, d, emailtpl.OfferReceived)
	if err != nil || !strings.Contains(p.HTML, "#0a7f42") || !strings.Contains(p.HTML, "Unsubscribe") {
		t.Fatalf("preview: %v", err)
	}
	if got, err := s.EmailDesign(ctx, admin); err != nil || got.Customized || got.Design != emailtpl.DefaultDesign() || len(got.Fonts) < 5 {
		t.Fatalf("a preview must not save: %v %+v", err, got)
	}
	got, err := s.SaveEmailDesign(ctx, admin, d)
	if err != nil || !got.Customized || got.Design != d {
		t.Fatalf("save: %v %+v", err, got)
	}
	if r := composed(t, s, emailtpl.PasswordChanged); !strings.Contains(r.HTML, "#fafad2") || !strings.Contains(r.Text, "1 Main St") {
		t.Fatal("the saved design isn't used")
	}
	if r := composed(t, s, emailtpl.AdminSecurityAlert); strings.Contains(r.HTML, "#fafad2") {
		t.Fatal("the security alert must keep the built-in design")
	}
	d.TextColor = "blue"
	if _, err := s.SaveEmailDesign(ctx, admin, d); err == nil {
		t.Fatal("a bad color was saved")
	}
	if got, err = s.ResetEmailDesign(ctx, admin); err != nil || got.Customized || got.Design != emailtpl.DefaultDesign() {
		t.Fatalf("reset: %v %+v", err, got)
	}
	other := newUser(t, s.pool, "Member")
	cleanupUsers(t, s.pool, other)
	if _, err := s.SaveEmailDesign(ctx, other, emailtpl.DefaultDesign()); err == nil {
		t.Fatal("only admins may save a design")
	}
	if _, err := s.UploadEmailImage(ctx, other, testPNG(t)); err == nil {
		t.Fatal("only admins may upload")
	}
}

func testPNG(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestUploadEmailImage(t *testing.T) {
	s, admin := designFixture(t)
	ctx := context.Background()
	var g bytes.Buffer
	if err := gif.Encode(&g, image.NewRGBA(image.Rect(0, 0, 4, 4)), nil); err != nil {
		t.Fatal(err)
	}
	for ext, data := range map[string][]byte{".png": testPNG(t), ".gif": g.Bytes()} {
		u, err := s.UploadEmailImage(ctx, admin, data)
		if err != nil || !strings.HasPrefix(u, mailOrigin+emailtpl.ImagePath) || !strings.HasSuffix(u, ext) {
			t.Fatalf("%s: %q %v", ext, u, err)
		}
		body, ct, err := s.OpenEmailImage(ctx, strings.TrimPrefix(u, mailOrigin+emailtpl.ImagePath))
		if err != nil || len(body) == 0 || ct != "image/"+ext[1:] {
			t.Fatalf("%s: read back %v %s", ext, err, ct)
		}
		d := emailtpl.DefaultDesign()
		d.LogoURL = u
		if err := d.Validate(mailOrigin); err != nil {
			t.Fatal(err)
		}
	}
	webp, _ := base64.StdEncoding.DecodeString("UklGRiQAAABXRUJQVlA4IBgAAAAwAQCdASoBAAEAAgA0JaQAA3AA/vuUAAA=")
	for name, data := range map[string][]byte{
		"svg": []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), "empty": nil, "webp": webp, "broken gif": []byte("GIF89a..."),
		"too big": append(testPNG(t), make([]byte, 1<<20)...),
	} {
		if _, err := s.UploadEmailImage(ctx, admin, data); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	for _, name := range []string{"../x.png", "nope.png", ""} {
		if _, _, err := s.OpenEmailImage(ctx, name); err == nil {
			t.Errorf("%q was served", name)
		}
	}
}

// Emails sent straight away, not through the outbox, have the design too.
func TestDirectEmailsHaveAnHTMLPart(t *testing.T) {
	news, smtp := newsletterFixture(t)
	news.sendConfirmation(context.Background(), "reader@example.com", mailOrigin+"/newsletter/confirm?token=abc")
	news.mailWG.Wait()
	msgs := smtp.Messages()
	if len(msgs) != 1 || !strings.Contains(msgs[0], "text/html") {
		t.Fatalf("messages = %v", msgs)
	}
	s := NewAdminService(news.pool).WithMailer(news.mailer).WithEmailSite(nil, mailOrigin)
	if err := s.sendTemplate(context.Background(), "x@example.com", emailtpl.AccountReinstated, map[string]string{"Name": "Sam", "Email": "x@example.com", "URL": mailOrigin}); err != nil {
		t.Fatal(err)
	}
	if msgs = smtp.Messages(); !strings.Contains(msgs[len(msgs)-1], "text/html") {
		t.Fatal("admin emails have no HTML part")
	}
}

func TestEveryTemplateHasAGroup(t *testing.T) {
	for _, d := range emailtpl.All() {
		if !slices.Contains(emailtpl.Groups, d.Group()) {
			t.Errorf("%s has no group: add it to groups.go", d.Key)
		}
	}
}

// A block type from a newer release must not stop the page that can remove it.
func TestUnknownStoredBlocksAreListedAsBuiltIn(t *testing.T) {
	s, admin := designFixture(t)
	ctx := context.Background()
	const key = emailtpl.PasswordChanged
	def, _ := emailtpl.Lookup(key)
	for _, blocks := range []string{`[{"type": "hologram"}]`, `[{"type": "box", "blocks": [{"type": "hologram"}]}]`, `{"a": 1}`} {
		exec(t, s.pool, `INSERT INTO email_templates (key, subject, body, blocks, updated_by) VALUES ($1, 'Edited', 'Edited', $2::jsonb, $3)
			ON CONFLICT (key) DO UPDATE SET blocks = EXCLUDED.blocks`, key, blocks, admin)
		list, err := s.EmailTemplates(ctx, admin)
		if err != nil {
			t.Fatal(err)
		}
		at := slices.IndexFunc(list.Templates, func(v models.EmailTemplateView) bool { return v.Key == key })
		if v := list.Templates[at]; v.Subject != def.Subject || v.Body != def.Body || !v.Customized || strings.Contains(fmt.Sprint(v.Blocks), "hologram") {
			t.Errorf("%s: listed as %+v", blocks, v)
		}
	}
}
