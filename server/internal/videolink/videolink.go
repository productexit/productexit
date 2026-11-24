// Package videolink turns pasted YouTube, Vimeo and Loom links into safe embeds.
package videolink

import (
	"errors"
	"net/url"
	"regexp"
	"strings"

	"github.com/productexit/productexit/server/internal/models"
)

var (
	youtubeID = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	vimeoID   = regexp.MustCompile(`^[0-9]{5,12}$`)
	loomID    = regexp.MustCompile(`^[A-Za-z0-9]{16,64}$`)
)

// Message is shown when a link is not an accepted video.
const Message = "Use a YouTube, Vimeo or Loom link."

// ErrInvalid means the link is not an accepted video.
var ErrInvalid = errors.New("unsupported video link")

// Parse turns a pasted video link into its embed form. An empty link
// means "no video" and returns nil. Only these three hosts are accepted, and
// the embed URL is rebuilt from the extracted id, never copied from the input.
func Parse(raw string) (*models.MediaVideo, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	if len(raw) > 300 {
		return nil, ErrInvalid
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, ErrInvalid
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	parts := strings.FieldsFunc(u.Path, func(r rune) bool { return r == '/' })
	last := func(i int) string {
		if i < len(parts) {
			return parts[i]
		}
		return ""
	}
	bad := ErrInvalid

	switch host {
	case "youtube.com", "m.youtube.com", "music.youtube.com", "youtube-nocookie.com":
		id := ""
		switch last(0) {
		case "watch":
			id = u.Query().Get("v")
		case "embed", "shorts", "live", "v":
			id = last(1)
		}
		if !youtubeID.MatchString(id) {
			return nil, bad
		}
		return &models.MediaVideo{Provider: "youtube", URL: "https://www.youtube.com/watch?v=" + id,
			EmbedURL: "https://www.youtube-nocookie.com/embed/" + id + "?rel=0"}, nil
	case "youtu.be":
		if id := last(0); youtubeID.MatchString(id) {
			return &models.MediaVideo{Provider: "youtube", URL: "https://www.youtube.com/watch?v=" + id,
				EmbedURL: "https://www.youtube-nocookie.com/embed/" + id + "?rel=0"}, nil
		}
	case "vimeo.com", "player.vimeo.com":
		id := last(0)
		if id == "video" {
			id = last(1)
		}
		if vimeoID.MatchString(id) {
			return &models.MediaVideo{Provider: "vimeo", URL: "https://vimeo.com/" + id,
				EmbedURL: "https://player.vimeo.com/video/" + id + "?dnt=1"}, nil
		}
	case "loom.com":
		if (last(0) == "share" || last(0) == "embed") && loomID.MatchString(last(1)) {
			id := last(1)
			return &models.MediaVideo{Provider: "loom", URL: "https://www.loom.com/share/" + id,
				EmbedURL: "https://www.loom.com/embed/" + id}, nil
		}
	}
	return nil, bad
}
