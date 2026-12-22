package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/catalog"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/media"
	"github.com/hrayki/arza/apps/api/internal/service/access"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func (s *Service) providerFor(kind catalog.Kind) catalog.Provider {
	for _, p := range s.catalogs {
		if p.Supports(kind) {
			return p
		}
	}
	return nil
}

func unknownKind(kind catalog.Kind) error {
	return domain.Invalid("kind", "there is no kind %q; use movie, show, book, game, podcast or article", kind)
}

func (s *Service) SearchCatalog(ctx context.Context, kind catalog.Kind, query string) ([]catalog.Result, error) {
	who, err := access.Asker(ctx)
	if err != nil {
		return nil, err
	}
	if kind == catalog.KindArticle && !who.IsOwner() {
		return nil, domain.Invalid("kind", "articles have no catalog to search; add one by its address")
	}
	p := s.providerFor(kind)
	if p == nil {
		return nil, unknownKind(kind)
	}
	found, err := p.Search(ctx, strings.TrimSpace(query), kind)
	return found, outside(err)
}

const (
	TitleAdded    = "added"
	TitleExisting = "already in library"
	TitleRestored = "restored from trash"
)

func (s *Service) AddTitle(ctx context.Context, kind catalog.Kind, providerID string, status domain.Status) (*domain.Entity, bool, error) {
	e, outcome, err := s.AddCatalogTitle(ctx, kind, providerID, status)
	if err == nil && outcome == TitleAdded {
		if _, err := s.fileUnderCatalogSeries(ctx, e); err != nil {
			s.log.Warn("file a title under its series", "id", e.ID, "err", err)
		}
	}
	return e, outcome == TitleExisting, err
}

func knownTitle(ctx context.Context, tx *store.Tx, provider, providerID string, status domain.Status) (*domain.Entity, string, error) {
	known, err := tx.FindByExternalID(ctx, provider, providerID)
	if err != nil || known == nil {
		return nil, "", err
	}
	if !known.Trashed {
		e, err := tx.GetEntity(ctx, known.ID, false)
		return e, TitleExisting, err
	}
	e, err := restoreLast(ctx, tx, known.ID)
	if err != nil {
		return nil, "", err
	}
	if status != "" && status != statusOf(e.Properties) {
		e, err = updateEntity(ctx, tx, known.ID, UpdateEntityInput{Properties: domain.Fields(domain.TitleProperties{Status: status})})
	}
	return e, TitleRestored, err
}

func statusOf(props map[string]any) domain.Status {
	return domain.Read[domain.TitleProperties](props).Status
}

func (s *Service) keepPicture(ctx context.Context, made *batch, about *domain.TitleMetadata, picture string) error {
	if picture == "" {
		return nil
	}
	for _, key := range media.Keys(picture) {
		if err := made.hold(ctx, key); err != nil {
			return err
		}
	}
	if keys, err := s.cacher.Cache(ctx, picture); err == nil {
		about.Poster, about.PosterURL = &domain.Cover{Small: keys["s"], Large: keys["l"]}, ""
	} else {
		about.PosterURL = picture
	}
	return nil
}

func (s *Service) AddCatalogTitle(ctx context.Context, kind catalog.Kind, providerID string, status domain.Status) (*domain.Entity, string, error) {
	if _, err := access.Writer(ctx); err != nil {
		return nil, "", err
	}
	prov := s.providerFor(kind)
	if prov == nil {
		return nil, "", unknownKind(kind)
	}
	entityType, err := domain.LookupType(domain.Type(kind))
	if err != nil {
		return nil, "", err
	}
	props, err := entityType.ApplyProperties(map[string]any{}, domain.Fields(domain.TitleProperties{Status: cmp.Or(status, domain.StatusWant)}))
	if err != nil {
		return nil, "", err
	}
	if kind == catalog.KindArticle {
		if providerID, err = catalog.CanonicalURL(providerID); err != nil {
			return nil, "", err
		}
	}
	var e *domain.Entity
	outcome := TitleAdded
	if err := s.library.Change(ctx, func(tx *store.Tx) (err error) {
		e, outcome, err = knownTitle(ctx, tx, prov.Name(), providerID, status)
		return err
	}); err != nil {
		return nil, "", err
	}
	if e != nil {
		s.publishTitle(e, outcome)
		return e, outcome, nil
	}
	if kind == catalog.KindArticle {
		if err := s.noteFetch(ctx, providerID); err != nil {
			return nil, "", err
		}
	}
	t, err := prov.Fetch(ctx, kind, providerID)
	if err != nil {
		return nil, "", outside(err)
	}
	made := s.blobs.begin()
	defer made.settle(ctx)
	about := t.Details.Common()
	about.Provider, about.ProviderID = prov.Name(), t.ID
	if err := s.keepPicture(ctx, made, about, t.Poster); err != nil {
		return nil, "", err
	}
	empty := ""
	src := prov.Name()
	now := time.Now().UTC()
	added := &domain.Entity{
		ID: domain.NewID(), Type: entityType.Name, Title: t.Title, Body: &empty,
		Properties: props, Metadata: domain.Fields(t.Details), MetadataSource: &src, MetadataFetchedAt: &now,
	}
	err = s.library.Change(ctx, func(tx *store.Tx) (err error) {
		if e, outcome, err = knownTitle(ctx, tx, prov.Name(), t.ID, status); err != nil || e != nil {
			return err
		}
		outcome = TitleAdded
		if err := tx.InsertEntity(ctx, added); err != nil {
			return err
		}
		if err := tx.SetExternalID(ctx, added.ID, prov.Name(), t.ID); err != nil {
			return err
		}
		if t.Copy != nil && t.Copy.HTML != "" {
			if err := tx.PutArticleCopy(ctx, added.ID, t.Copy.HTML); err != nil {
				return err
			}
			if err := tx.SetFileText(ctx, added.ID, t.Copy.Text); err != nil {
				return err
			}
		}
		for i, ep := range t.Episodes {
			if err := tx.InsertEntity(ctx, episodeEntity(added.ID, ep, numberOf(ep, i))); err != nil {
				return err
			}
		}
		if err := tx.Record(ctx, &added.ID, domain.ActionCreated, subject(added)); err != nil {
			return err
		}
		e, err = tx.GetEntity(ctx, added.ID, false)
		return err
	})
	if err != nil {
		return nil, "", err
	}
	s.publishTitle(e, outcome)
	return e, outcome, nil
}

func (s *Service) publishTitle(e *domain.Entity, outcome string) {
	switch outcome {
	case TitleAdded:
		s.publish(e.Type, e.ID, nil, live.Created)
	case TitleRestored:
		s.publish(e.Type, e.ID, nil, live.Updated)
	}
}

type LibraryTitle struct {
	ID     uuid.UUID     `json:"id"`
	Status domain.Status `json:"status"`
}

func (s *Service) TitlesInLibrary(ctx context.Context, results []catalog.Result) (map[string]LibraryTitle, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]LibraryTitle{}
	for _, r := range results {
		known, err := view.FindByExternalID(ctx, r.Provider, r.ID)
		if err != nil {
			return nil, err
		}
		if known == nil || known.Trashed {
			continue
		}
		e, err := view.GetEntity(ctx, known.ID, false)
		if err != nil {
			return nil, err
		}
		out[r.ID] = LibraryTitle{ID: e.ID, Status: statusOf(e.Properties)}
	}
	return out, nil
}

func (s *Service) GetArticleCopy(ctx context.Context, id uuid.UUID) (string, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return "", err
	}
	return view.GetArticleCopy(ctx, id)
}

type ArticleHighlights struct {
	Article domain.EntitySummary `json:"article" of:"article"`
	Quotes  []string             `json:"quotes" doc:"In the order they were highlighted."`
}

func (s *Service) ListHighlights(ctx context.Context) ([]ArticleHighlights, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	articles, err := view.ArticlesWithQuotes(ctx)
	if err != nil {
		return nil, err
	}
	out := []ArticleHighlights{}
	for _, a := range articles {
		if quotes := domain.QuotesIn(a.Body); len(quotes) > 0 {
			out = append(out, ArticleHighlights{Article: a.Article, Quotes: quotes})
		}
	}
	return out, nil
}

type TitleRequest struct {
	Kind       catalog.Kind
	ProviderID string
	Status     domain.Status
	Title      string
	SeriesID   *uuid.UUID
	Position   *float64
	Label      string
}

type TitleResult struct {
	ProviderID string        `json:"provider_id"`
	ID         *uuid.UUID    `json:"id,omitempty"`
	Title      string        `json:"title,omitempty"`
	Result     string        `json:"result,omitempty"`
	Status     domain.Status `json:"status,omitempty"`
	Note       string        `json:"note,omitempty"`
	Series     string        `json:"series,omitempty"`
	Error      string        `json:"error,omitempty"`
}

func (s *Service) canFileUnder(ctx context.Context, r TitleRequest) error {
	if r.SeriesID == nil {
		if r.Position != nil || r.Label != "" {
			return domain.Invalid("series_id", "position and label say where a title goes in a series, so give series_id as well")
		}
		return nil
	}
	ser, err := s.GetEntity(ctx, *r.SeriesID)
	if errors.Is(err, domain.ErrNotFound) || (err == nil && ser.Type != domain.TypeSeries) {
		return domain.Invalid("series_id", "no series with id %s", *r.SeriesID)
	} else if err != nil {
		return err
	}
	if kind := domain.Read[domain.SeriesProperties](ser.Properties).Kind; string(kind) != string(r.Kind) {
		return domain.Invalid("series_id", "%q is a series of %ss, not of %ss", ser.Title, kind, r.Kind)
	}
	return nil
}

func (s *Service) AddTitleWith(ctx context.Context, r TitleRequest) (*TitleResult, error) {
	if err := s.canFileUnder(ctx, r); err != nil {
		return nil, err
	}
	e, outcome, err := s.AddCatalogTitle(ctx, r.Kind, strings.TrimSpace(r.ProviderID), r.Status)
	if err != nil {
		return nil, err
	}
	res := &TitleResult{ProviderID: r.ProviderID, ID: &e.ID, Title: e.Title, Result: outcome}
	var notes []string
	if title := strings.TrimSpace(r.Title); title != "" && title != e.Title {
		if outcome == TitleExisting {
			notes = append(notes, "title not changed")
		} else if renamed, err := s.UpdateEntity(ctx, e.ID, UpdateEntityInput{Title: &title}); err != nil {
			_, why := s.Explain(ctx, "rename a new title", err)
			notes = append(notes, "title not changed: "+why)
		} else {
			e, res.Title = renamed, renamed.Title
		}
	}
	if outcome == TitleExisting {
		res.Status = statusOf(e.Properties)
		if r.Status != "" && r.Status != res.Status {
			notes = append(notes, "status not changed")
		}
	}
	res.Note = strings.Join(notes, "; ")
	var ch *SeriesChangeResult
	switch {
	case r.SeriesID != nil:
		ch, err = s.ChangeSeries(ctx, *r.SeriesID, SeriesChange{Add: []SeriesEntry{{ID: e.ID, Position: r.Position, Label: r.Label}}})
	case outcome == TitleAdded:
		ch, err = s.fileUnderCatalogSeries(ctx, e)
	}
	if err != nil {
		_, why := s.Explain(ctx, "file a new title under its series", err)
		res.Series = "not added to the series: " + why
		return res, nil
	}
	if ch == nil {
		return res, nil
	}
	switch {
	case len(ch.Notes) > 0:
		res.Series = ch.Notes[0]
	case len(ch.Changes) > 0:
		c := ch.Changes[0]
		for _, other := range ch.Changes {
			if other.ID == e.ID {
				c = other
			}
		}
		res.Series = fmt.Sprintf("added to %q at position %s", ch.Title, formatPosition(*c.Position))
		if c.Note != "" {
			res.Series += "; " + c.Note
		}
	}
	return res, nil
}
