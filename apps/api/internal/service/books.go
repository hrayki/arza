package service

import (
	"cmp"
	"context"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/catalog"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service/access"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func (s *Service) ListBookEditions(ctx context.Context, bookID uuid.UUID) ([]catalog.Edition, error) {
	e, err := s.GetEntity(ctx, bookID)
	if err != nil {
		return nil, err
	}
	if e.Type != domain.TypeBook {
		return nil, domain.Invalid("id", "not a book")
	}
	workID := domain.Read[domain.BookMetadata](e.Metadata).ProviderID
	ol, ok := s.providerFor(catalog.KindBook).(catalog.EditionProvider)
	if workID == "" || !ok {
		return nil, errNoCatalog
	}
	editions, err := ol.Editions(ctx, workID)
	return editions, outside(err)
}

func (s *Service) SetBookEdition(ctx context.Context, bookID uuid.UUID, editionID string) (*domain.Entity, error) {
	if _, err := access.Writer(ctx); err != nil {
		return nil, err
	}
	e, err := s.GetEntity(ctx, bookID)
	if err != nil {
		return nil, err
	}
	if e.Type != domain.TypeBook {
		return nil, domain.Invalid("id", "not a book")
	}
	books := s.providerFor(catalog.KindBook)
	ol, ok := books.(catalog.EditionProvider)
	if !ok {
		return nil, domain.Invalid("edition_id", "book catalog unavailable")
	}
	ed, err := ol.Edition(ctx, strings.TrimSpace(editionID))
	if err != nil {
		return nil, outside(err)
	}
	made := s.blobs.begin()
	defer made.settle(ctx)
	var kept error
	learned := domain.Patch(e.Metadata, func(b *domain.BookMetadata) {
		b.Pages, b.ISBN = cmp.Or(ed.Pages, b.Pages), cmp.Or(ed.ISBN, b.ISBN)
		b.Publisher, b.Published = cmp.Or(ed.Publisher, b.Publisher), cmp.Or(ed.Published, b.Published)
		b.EditionFormat, b.EditionTitle = cmp.Or(ed.Format, b.EditionFormat), cmp.Or(ed.Title, b.EditionTitle)
		if y, err := strconv.Atoi(editionYear.FindString(ed.Published)); err == nil {
			b.Year = y
		}
		kept = s.keepPicture(ctx, made, b.Common(), ed.Cover)
	})
	if kept != nil {
		return nil, kept
	}
	in := UpdateEntityInput{Properties: domain.Fields(domain.BookProperties{EditionID: ed.ID})}
	if title := strings.TrimSpace(ed.Title); title != "" {
		in.Title = &title
	}
	return s.changeEntity(ctx, func(tx *store.Tx) (*domain.Entity, error) {
		was, err := patchMetadata(ctx, tx, bookID, learned)
		if err != nil {
			return nil, err
		}
		if err := tx.FetchedFrom(ctx, bookID, books.Name()); err != nil {
			return nil, err
		}
		return updateRecording(ctx, tx, bookID, in, was)
	})
}

var editionYear = regexp.MustCompile(`\b[12]\d{3}\b`)
