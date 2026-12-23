package httpserver

import (
	"bytes"
	"io"
	"mime"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/service"
)

// Room for the largest message: every file at the size cap, plus the text and
// multipart framing.
const maxMessageRequestBytes = service.MaxAttachments*service.MaxAttachmentBytes + 1<<20

func (h *handlers) messageRoutes(r chi.Router) {
	r.With(h.limitUser("messages_user_hour"), h.limitUser("messages_user_day")).Post("/listings/{listingId}/conversations", withUser(h.inquire))
	r.Get("/me/conversations", withUser(h.listConversations))
	r.Get("/me/conversations/unread", withUser(h.unreadConversations))
	r.Get("/conversations/{conversationId}", withUser(h.getConversation))
	r.With(h.limitUser("messages_user_hour"), h.limitUser("messages_user_day")).Post("/conversations/{conversationId}/messages", withUser(h.replyToConversation))
	r.Post("/conversations/{conversationId}/read", withUser(h.markConversationRead))
	r.Put("/messages/{messageId}/like", withUser(h.likeMessage))
	r.Delete("/messages/{messageId}/like", withUser(h.unlikeMessage))
	r.With(h.limitUser("report_user")).Post("/messages/{messageId}/report", withUser(h.reportMessage))
	r.Get("/attachments/{attachmentId}", withUser(h.downloadAttachment))
}

// readMessageForm parses a multipart message: a "body" field and any number of "files".
func readMessageForm(w http.ResponseWriter, r *http.Request) (string, []service.UploadedFile, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxMessageRequestBytes)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		return "", nil, apierr.Validation("Send a message of up to 4,000 characters and at most 5 files of 10 MB each.")
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	files, err := formFiles(r)
	if err != nil {
		return "", nil, err
	}
	return r.FormValue("body"), files, nil
}

// formFiles reads the "files" of a parsed multipart form, each up to MaxAttachmentBytes.
func formFiles(r *http.Request) ([]service.UploadedFile, error) {
	var files []service.UploadedFile
	for _, fh := range r.MultipartForm.File["files"] {
		if fh.Size > service.MaxAttachmentBytes {
			return nil, apierr.Validation("\"" + fh.Filename + "\" is larger than 10 MB.")
		}
		f, err := fh.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(f, service.MaxAttachmentBytes+1))
		_ = f.Close()
		if err != nil {
			return nil, err
		}
		files = append(files, service.UploadedFile{Filename: fh.Filename, Data: data})
	}
	return files, nil
}

func (h *handlers) inquire(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	listingID, err := uuidParam(r, "listingId")
	if err != nil {
		return err
	}
	body, files, err := readMessageForm(w, r)
	if err != nil {
		return err
	}
	sent, err := h.deps.Messages.Inquire(r.Context(), userID, listingID, body, files)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, sent)
	return nil
}

func (h *handlers) replyToConversation(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "conversationId")
	if err != nil {
		return err
	}
	body, files, err := readMessageForm(w, r)
	if err != nil {
		return err
	}
	sent, err := h.deps.Messages.Reply(r.Context(), userID, id, body, files)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, sent)
	return nil
}

func (h *handlers) listConversations(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	list, err := h.deps.Messages.Conversations(r.Context(), userID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversations": list})
	return nil
}

func (h *handlers) unreadConversations(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	n, err := h.deps.Messages.UnreadCount(r.Context(), userID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]int{"count": n})
	return nil
}

func (h *handlers) getConversation(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "conversationId")
	if err != nil {
		return err
	}
	c, err := h.deps.Messages.Conversation(r.Context(), userID, id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversation": c})
	return nil
}

func (h *handlers) markConversationRead(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "conversationId")
	if err != nil {
		return err
	}
	if err := h.deps.Messages.MarkRead(r.Context(), userID, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) setLike(w http.ResponseWriter, r *http.Request, userID uuid.UUID, liked bool) error {
	id, err := uuidParam(r, "messageId")
	if err != nil {
		return err
	}
	if err := h.deps.Messages.SetLike(r.Context(), userID, id, liked); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) likeMessage(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	return h.setLike(w, r, userID, true)
}

func (h *handlers) unlikeMessage(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	return h.setLike(w, r, userID, false)
}

func (h *handlers) reportMessage(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "messageId")
	if err != nil {
		return err
	}
	var in struct {
		Reason  string `json:"reason"`
		Details string `json:"details"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := h.deps.Messages.Report(r.Context(), userID, id, in.Reason, in.Details); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// downloadAttachment serves a file to a party of its conversation. Only types
// that cannot run script are shown inline; everything else downloads.
func (h *handlers) downloadAttachment(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "attachmentId")
	if err != nil {
		return err
	}
	f, err := h.deps.Messages.Attachment(r.Context(), userID, id)
	if err != nil {
		return err
	}
	disposition := "attachment"
	if models.PreviewableType(f.ContentType) {
		disposition = "inline"
	}
	w.Header().Set("Content-Type", f.ContentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": f.Filename}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(f.Data))
	return nil
}
