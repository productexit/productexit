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

func (h *handlers) dataRoomRoutes(r chi.Router) {
	r.Get("/studio/products/{productId}/data-room", withUser(h.studioDataRoom))
	r.With(h.limitUser("dataroom_user")).Post("/studio/products/{productId}/data-room/folders", withUser(h.addDataRoomFolder))
	r.With(h.limitUser("dataroom_user")).Put("/studio/products/{productId}/data-room/folders/order", withUser(h.reorderDataRoomFolders))
	r.With(h.limitUser("dataroom_user")).Patch("/studio/products/{productId}/data-room/folders/{folderId}", withUser(h.updateDataRoomFolder))
	r.With(h.limitUser("dataroom_user")).Delete("/studio/products/{productId}/data-room/folders/{folderId}", withUser(h.deleteDataRoomFolder))
	r.With(h.limitUser("dataroom_user")).Post("/studio/products/{productId}/data-room/folders/{folderId}/files", withUser(h.uploadDataRoomFile))
	r.With(h.limitUser("dataroom_user")).Post("/studio/products/{productId}/data-room/files/{fileId}/replace", withUser(h.replaceDataRoomFile))
	r.With(h.limitUser("dataroom_user")).Delete("/studio/products/{productId}/data-room/files/{fileId}", withUser(h.deleteDataRoomFile))
	r.With(h.limitUser("dataroom_user")).Put("/studio/products/{productId}/data-room/folders/{folderId}/grants", withUser(h.grantDataRoomFolder))
	r.With(h.limitUser("dataroom_user")).Delete("/studio/products/{productId}/data-room/folders/{folderId}/grants/{userId}", withUser(h.revokeDataRoomFolder))
	r.With(h.limitUser("dataroom_user")).Post("/studio/products/{productId}/data-room/questions/{questionId}/answer", withUser(h.answerDataRoomQuestion))
	r.With(h.limitUser("dataroom_user")).Post("/studio/products/{productId}/data-room/questions/{questionId}/close", withUser(h.closeDataRoomQuestionStudio))

	r.Get("/listings/{listingId}/data-room", withUser(h.listingDataRoom))
	r.With(h.limitUser("dataroom_user")).Post("/listings/{listingId}/data-room/questions", withUser(h.askListingQuestion))
	r.With(h.limitUser("dataroom_user")).Post("/listings/{listingId}/data-room/questions/{questionId}/close", withUser(h.closeListingQuestion))
	r.Get("/deals/{dealId}/data-room", withUser(h.dealDataRoom))
	r.With(h.limitUser("dataroom_user")).Post("/deals/{dealId}/data-room/questions", withUser(h.askDealQuestion))
	r.With(h.limitUser("dataroom_user")).Post("/deals/{dealId}/data-room/questions/{questionId}/answer", withUser(h.answerDealQuestion))
	r.With(h.limitUser("dataroom_user")).Post("/deals/{dealId}/data-room/questions/{questionId}/close", withUser(h.closeDealQuestion))

	r.With(h.limitUser("dataroom_read_user")).Get("/data-room/files/{fileId}", h.withStaffTwoFactor(h.dataRoomFile))
}

func writeRoom(w http.ResponseWriter, room models.DataRoom) {
	writeJSON(w, http.StatusOK, map[string]any{"room": room})
}

func (h *handlers) studioDataRoom(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	productID, err := uuidParam(r, "productId")
	if err != nil {
		return err
	}
	room, err := h.deps.DataRoom.Studio(r.Context(), userID, productID)
	if err != nil {
		return err
	}
	writeRoom(w, room)
	return nil
}

func (h *handlers) addDataRoomFolder(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	productID, err := uuidParam(r, "productId")
	if err != nil {
		return err
	}
	var in service.FolderInput
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	room, err := h.deps.DataRoom.AddFolder(r.Context(), userID, productID, in)
	if err != nil {
		return err
	}
	writeRoom(w, room)
	return nil
}

func (h *handlers) updateDataRoomFolder(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	productID, folderID, err := productAnd(r, "folderId")
	if err != nil {
		return err
	}
	var in service.FolderPatch
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	room, err := h.deps.DataRoom.UpdateFolder(r.Context(), userID, productID, folderID, in)
	if err != nil {
		return err
	}
	writeRoom(w, room)
	return nil
}

func (h *handlers) deleteDataRoomFolder(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	productID, folderID, err := productAnd(r, "folderId")
	if err != nil {
		return err
	}
	room, err := h.deps.DataRoom.DeleteFolder(r.Context(), userID, productID, folderID)
	if err != nil {
		return err
	}
	writeRoom(w, room)
	return nil
}

func (h *handlers) reorderDataRoomFolders(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	productID, err := uuidParam(r, "productId")
	if err != nil {
		return err
	}
	var in struct {
		IDs []uuid.UUID `json:"ids"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	room, err := h.deps.DataRoom.ReorderFolders(r.Context(), userID, productID, in.IDs)
	if err != nil {
		return err
	}
	writeRoom(w, room)
	return nil
}

func (h *handlers) uploadDataRoomFile(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	productID, folderID, err := productAnd(r, "folderId")
	if err != nil {
		return err
	}
	data, name, err := readDataRoomUpload(w, r)
	if err != nil {
		return err
	}
	room, err := h.deps.DataRoom.UploadFile(r.Context(), userID, productID, folderID, name, data)
	if err != nil {
		return err
	}
	writeRoom(w, room)
	return nil
}

func (h *handlers) replaceDataRoomFile(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	productID, fileID, err := productAnd(r, "fileId")
	if err != nil {
		return err
	}
	data, name, err := readDataRoomUpload(w, r)
	if err != nil {
		return err
	}
	room, err := h.deps.DataRoom.ReplaceFile(r.Context(), userID, productID, fileID, name, data)
	if err != nil {
		return err
	}
	writeRoom(w, room)
	return nil
}

func (h *handlers) deleteDataRoomFile(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	productID, fileID, err := productAnd(r, "fileId")
	if err != nil {
		return err
	}
	room, err := h.deps.DataRoom.DeleteFile(r.Context(), userID, productID, fileID)
	if err != nil {
		return err
	}
	writeRoom(w, room)
	return nil
}

func (h *handlers) grantDataRoomFolder(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	productID, folderID, err := productAnd(r, "folderId")
	if err != nil {
		return err
	}
	var in struct {
		UserID uuid.UUID `json:"userId"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	room, err := h.deps.DataRoom.Grant(r.Context(), userID, productID, folderID, in.UserID)
	if err != nil {
		return err
	}
	writeRoom(w, room)
	return nil
}

func (h *handlers) revokeDataRoomFolder(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	productID, folderID, err := productAnd(r, "folderId")
	if err != nil {
		return err
	}
	buyerID, err := uuidParam(r, "userId")
	if err != nil {
		return err
	}
	room, err := h.deps.DataRoom.Revoke(r.Context(), userID, productID, folderID, buyerID)
	if err != nil {
		return err
	}
	writeRoom(w, room)
	return nil
}

func (h *handlers) answerDataRoomQuestion(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	_, questionID, err := productAnd(r, "questionId")
	if err != nil {
		return err
	}
	var in struct {
		Answer  string      `json:"answer"`
		FileIDs []uuid.UUID `json:"fileIds"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	room, err := h.deps.DataRoom.Answer(r.Context(), userID, questionID, in.Answer, in.FileIDs)
	if err != nil {
		return err
	}
	writeRoom(w, room)
	return nil
}

func (h *handlers) closeDataRoomQuestionStudio(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	productID, questionID, err := productAnd(r, "questionId")
	if err != nil {
		return err
	}
	if _, err := h.deps.DataRoom.CloseQuestion(r.Context(), userID, questionID); err != nil {
		return err
	}
	room, err := h.deps.DataRoom.Studio(r.Context(), userID, productID)
	if err != nil {
		return err
	}
	writeRoom(w, room)
	return nil
}

func (h *handlers) listingDataRoom(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	listingID, err := uuidParam(r, "listingId")
	if err != nil {
		return err
	}
	room, err := h.deps.DataRoom.Listing(r.Context(), userID, listingID)
	if err != nil {
		return err
	}
	writeRoom(w, room)
	return nil
}

func (h *handlers) askListingQuestion(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	listingID, err := uuidParam(r, "listingId")
	if err != nil {
		return err
	}
	in, err := readQuestion(w, r)
	if err != nil {
		return err
	}
	room, err := h.deps.DataRoom.AskOnListing(r.Context(), userID, listingID, in.FolderID, in.Question)
	if err != nil {
		return err
	}
	writeRoom(w, room)
	return nil
}

func (h *handlers) closeListingQuestion(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	listingID, questionID, err := twoIDs(r, "listingId", "questionId")
	if err != nil {
		return err
	}
	if _, err := h.deps.DataRoom.CloseQuestion(r.Context(), userID, questionID); err != nil {
		return err
	}
	room, err := h.deps.DataRoom.Listing(r.Context(), userID, listingID)
	if err != nil {
		return err
	}
	writeRoom(w, room)
	return nil
}

func (h *handlers) dealDataRoom(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	dealID, err := uuidParam(r, "dealId")
	if err != nil {
		return err
	}
	room, err := h.deps.DataRoom.Deal(r.Context(), userID, dealID)
	if err != nil {
		return err
	}
	writeRoom(w, room)
	return nil
}

func (h *handlers) askDealQuestion(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	dealID, err := uuidParam(r, "dealId")
	if err != nil {
		return err
	}
	in, err := readQuestion(w, r)
	if err != nil {
		return err
	}
	room, err := h.deps.DataRoom.AskOnDeal(r.Context(), userID, dealID, in.FolderID, in.Question)
	if err != nil {
		return err
	}
	writeRoom(w, room)
	return nil
}

func (h *handlers) answerDealQuestion(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	dealID, questionID, err := twoIDs(r, "dealId", "questionId")
	if err != nil {
		return err
	}
	var in struct {
		Answer  string      `json:"answer"`
		FileIDs []uuid.UUID `json:"fileIds"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	if _, err := h.deps.DataRoom.Answer(r.Context(), userID, questionID, in.Answer, in.FileIDs); err != nil {
		return err
	}
	room, err := h.deps.DataRoom.Deal(r.Context(), userID, dealID)
	if err != nil {
		return err
	}
	writeRoom(w, room)
	return nil
}

func (h *handlers) closeDealQuestion(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	dealID, questionID, err := twoIDs(r, "dealId", "questionId")
	if err != nil {
		return err
	}
	if _, err := h.deps.DataRoom.CloseQuestion(r.Context(), userID, questionID); err != nil {
		return err
	}
	room, err := h.deps.DataRoom.Deal(r.Context(), userID, dealID)
	if err != nil {
		return err
	}
	writeRoom(w, room)
	return nil
}

// dataRoomFile serves a file to someone allowed to see it. The token is required,
// so the SPA fetches it as a blob. ?download=1 is refused for a view-only folder.
func (h *handlers) dataRoomFile(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	fileID, err := uuidParam(r, "fileId")
	if err != nil {
		return err
	}
	body, name, contentType, err := h.deps.DataRoom.OpenFile(r.Context(), userID, fileID, r.URL.Query().Get("download") == "1")
	if err != nil {
		return err
	}
	disposition := "inline"
	if r.URL.Query().Get("download") == "1" {
		disposition = "attachment"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": name}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Cache-Control", "private, no-store")
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(body))
	return nil
}

func productAnd(r *http.Request, second string) (uuid.UUID, uuid.UUID, error) {
	return twoIDs(r, "productId", second)
}

func twoIDs(r *http.Request, a, b string) (uuid.UUID, uuid.UUID, error) {
	first, err := uuidParam(r, a)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	second, err := uuidParam(r, b)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	return first, second, nil
}

type questionBody struct {
	Question string     `json:"question"`
	FolderID *uuid.UUID `json:"folderId"`
}

func readQuestion(w http.ResponseWriter, r *http.Request) (questionBody, error) {
	var in questionBody
	err := decodeJSON(w, r, &in)
	return in, err
}

func readDataRoomUpload(w http.ResponseWriter, r *http.Request) ([]byte, string, error) {
	const max = int64(models.MaxDataRoomBytes)
	r.Body = http.MaxBytesReader(w, r.Body, max+8192)
	if err := r.ParseMultipartForm(max); err != nil {
		return nil, "", apierr.Validation("Use a PDF, image, CSV, Excel, Word, text or zip file under 50 MB.")
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		return nil, "", apierr.Validation("Choose a file to upload.")
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, max+1))
	if err != nil {
		return nil, "", err
	}
	if int64(len(data)) > max {
		return nil, "", apierr.Validation("Files must be 50 MB or smaller.")
	}
	name := "file"
	if hdr != nil {
		name = hdr.Filename
	}
	return data, name, nil
}
