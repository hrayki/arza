package service

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type NoteCard struct {
	Note    domain.EntitySummary `json:"note" of:"note"`
	Words   string               `json:"words,omitempty" doc:"What it says first, without the Markdown."`
	Picture *domain.Picture      `json:"picture,omitempty" doc:"Its first picture, when it is a stored one. One on another site is only fetched when somebody asks for it."`
}

type NotesPage struct {
	Notes  []NoteCard `json:"notes" doc:"The pinned ones, then the last changed first."`
	Total  int        `json:"total"`
	Pinned int        `json:"pinned" doc:"How many of all of them are pinned."`
}

const (
	excerptReads = 3000
	excerptSays  = 320
)

func (s *Service) ListNotes(ctx context.Context, folder *uuid.UUID, limit, offset int) (*NotesPage, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	limit, offset = pageOf(limit, offset)
	page := &NotesPage{}
	if page.Total, page.Pinned, err = view.CountNotes(ctx, folder); err != nil {
		return nil, err
	}
	starts, err := view.NoteStarts(ctx, folder, excerptReads, limit, offset)
	if err != nil {
		return nil, err
	}
	page.Notes, err = noteCards(ctx, view, starts)
	return page, err
}

func noteCards(ctx context.Context, view *store.Queries, starts []store.NoteStart) ([]NoteCard, error) {
	cards := make([]NoteCard, len(starts))
	stored := map[int]uuid.UUID{}
	for i, start := range starts {
		excerpt := domain.ExcerptOf(start.Start, excerptSays)
		cards[i] = NoteCard{Note: start.Note, Words: excerpt.Words}
		if id, isStored := strings.CutPrefix(excerpt.Picture, "arza:"); isStored {
			if parsed, err := uuid.Parse(id); err == nil {
				stored[i] = parsed
			}
		}
	}
	ids := make([]uuid.UUID, 0, len(stored))
	for _, id := range stored {
		ids = append(ids, id)
	}
	files, err := view.SummariesOf(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i, id := range stored {
		if file, ok := files[id]; ok && file.Type == domain.TypeFile && fileOf(file.Metadata).Thumb != "" {
			cards[i].Picture = &domain.Picture{ID: id, Version: int64(file.Version)}
		}
	}
	return cards, nil
}
