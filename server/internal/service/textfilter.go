package service

import (
	"net/http"
	"slices"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/textfilter"
)

// CodeObjectionableContent is returned for text holding a listed slur, sexual
// solicitation or threat.
const CodeObjectionableContent = "OBJECTIONABLE_CONTENT"

// requireCleanText refuses text other people would read when it holds
// something on the textfilter list. Call it beside the length checks, before
// anything is written. The error never quotes the text. When editing something
// stored, pass only what changed (changedText, addedText), so text saved before
// the list existed never blocks an unrelated edit.
func requireCleanText(fields ...string) error {
	if slices.ContainsFunc(fields, textfilter.Objectionable) {
		return apierr.New(http.StatusBadRequest, CodeObjectionableContent, "Remove the offensive language and try again.")
	}
	return nil
}

// changedText is the new value of a field, or "" when an edit leaves it alone.
func changedText(stored string, next *string) string {
	if next == nil || *next == stored {
		return ""
	}
	return *next
}

// addedText lists the entries of next that aren't stored yet.
func addedText(stored, next []string) []string {
	var added []string
	for _, v := range next {
		if !slices.Contains(stored, v) {
			added = append(added, v)
		}
	}
	return added
}
