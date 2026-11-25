package service

import (
	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/guides"
)

// GuideService serves the markdown guides that ship with the server.
type GuideService struct {
	list   []guides.Guide
	bySlug map[string]guides.Guide
}

// NewGuideService indexes guides that were loaded at startup.
func NewGuideService(list []guides.Guide) *GuideService {
	s := &GuideService{list: list, bySlug: make(map[string]guides.Guide, len(list))}
	for _, g := range list {
		s.bySlug[g.Slug] = g
	}
	return s
}

// List returns every guide, newest first.
func (s *GuideService) List() []guides.Guide { return s.list }

// Get returns one guide by slug.
func (s *GuideService) Get(slug string) (guides.Guide, error) {
	g, ok := s.bySlug[slug]
	if !ok {
		return guides.Guide{}, apierr.NotFound("Guide not found.")
	}
	return g, nil
}
