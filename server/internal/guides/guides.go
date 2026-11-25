// Package guides parses the markdown guides that ship with the server.
// A guide is a file with frontmatter (title, description, date, author, tags)
// followed by a markdown body. The slug is the file name without ".md".
package guides

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
	"time"
)

// Guide is one article.
type Guide struct {
	Slug        string
	Title       string
	Description string
	Date        time.Time
	Author      string
	Tags        []string
	Body        string
}

// Load parses every *.md file directly inside dir and returns the guides
// newest first. Any malformed file is an error, so a bad guide stops startup.
func Load(fsys fs.FS, dir string) ([]Guide, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, err
	}
	out := make([]Guide, 0, len(entries))
	seen := map[string]bool{}
	for _, e := range entries {
		if e.IsDir() || path.Ext(e.Name()) != ".md" {
			continue
		}
		src, err := fs.ReadFile(fsys, path.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		slug := strings.TrimSuffix(e.Name(), ".md")
		g, err := Parse(slug, string(src))
		if err != nil {
			return nil, fmt.Errorf("guide %s: %w", e.Name(), err)
		}
		if seen[slug] {
			return nil, fmt.Errorf("guide %s: duplicate slug", slug)
		}
		seen[slug] = true
		out = append(out, g)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].Date.Equal(out[j].Date) {
			return out[i].Date.After(out[j].Date)
		}
		return out[i].Slug < out[j].Slug
	})
	return out, nil
}

// Parse reads one guide. The frontmatter is "key: value" lines between two
// "---" lines. tags is a bracketed list: [a, b].
func Parse(slug, src string) (Guide, error) {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	if !strings.HasPrefix(src, "---\n") {
		return Guide{}, errors.New("missing frontmatter")
	}
	rest := src[len("---\n"):]
	end := strings.Index(rest, "\n---\n")
	if end < 0 {
		return Guide{}, errors.New("unterminated frontmatter")
	}
	meta := map[string]string{}
	for _, line := range strings.Split(rest[:end], "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			return Guide{}, fmt.Errorf("bad frontmatter line %q", line)
		}
		meta[strings.TrimSpace(k)] = unquote(strings.TrimSpace(v))
	}
	g := Guide{
		Slug:        slug,
		Title:       meta["title"],
		Description: meta["description"],
		Author:      meta["author"],
		Body:        strings.TrimSpace(rest[end+len("\n---\n"):]) + "\n",
	}
	for _, req := range []string{"title", "description", "author", "date"} {
		if meta[req] == "" {
			return Guide{}, fmt.Errorf("frontmatter needs %q", req)
		}
	}
	d, err := time.Parse("2006-01-02", meta["date"])
	if err != nil {
		return Guide{}, fmt.Errorf("date must be YYYY-MM-DD: %w", err)
	}
	g.Date = d
	if t := meta["tags"]; t != "" {
		t = strings.TrimSuffix(strings.TrimPrefix(t, "["), "]")
		for _, tag := range strings.Split(t, ",") {
			if tag = strings.TrimSpace(unquote(strings.TrimSpace(tag))); tag != "" {
				g.Tags = append(g.Tags, tag)
			}
		}
	}
	if g.Slug == "" || strings.ContainsAny(g.Slug, " /\\") {
		return Guide{}, fmt.Errorf("invalid slug %q", g.Slug)
	}
	return g, nil
}

func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' && s[len(s)-1] == '"' || s[0] == '\'' && s[len(s)-1] == '\'') {
		return s[1 : len(s)-1]
	}
	return s
}
