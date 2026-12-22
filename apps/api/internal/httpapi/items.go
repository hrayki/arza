package httpapi

import (
	"context"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func (s *Server) registerItems() {
	huma.Register(s.api, op("listEntities", "GET /api/v1/entities", "List items", "The last changed first."),
		func(ctx context.Context, in *struct {
			Type     []domain.Type   `query:"type"`
			ParentID string          `query:"parent_id"`
			RootOnly bool            `query:"root_only" doc:"Only items that aren't in a folder."`
			Kind     domain.FileKind `query:"kind" doc:"Only files of this kind."`
			Newest   bool            `query:"newest" doc:"List the newest first, not the last changed."`
			Limit    int             `query:"limit"`
			Offset   int             `query:"offset"`
		}) (*out[[]domain.EntitySummary], error) {
			pid, err := domain.ParseOptionalID("parent_id", in.ParentID)
			if err != nil {
				return nil, s.refuse(ctx, err)
			}
			res, err := s.svc.ListEntities(ctx, domain.ListFilter{
				Types: in.Type, ParentID: pid, RootOnly: in.RootOnly, Kind: in.Kind, Newest: in.Newest, Limit: in.Limit, Offset: in.Offset,
			})
			return answer(ctx, s, res, err)
		})

	huma.Register(s.api, op("listNotes", "GET /api/v1/notes", "List notes with what they say first", "The pinned ones, then the last changed first."),
		func(ctx context.Context, in *struct {
			FolderID string `query:"folder_id" doc:"Only the notes in this folder, without those in folders inside it."`
			Limit    int    `query:"limit" doc:"Defaults to 100, at most 500."`
			Offset   int    `query:"offset"`
		}) (*out[*service.NotesPage], error) {
			folder, err := domain.ParseOptionalID("folder_id", in.FolderID)
			if err != nil {
				return nil, s.refuse(ctx, err)
			}
			res, err := s.svc.ListNotes(ctx, folder, in.Limit, in.Offset)
			return answer(ctx, s, res, err)
		})

	huma.Register(s.api, longText(op("createEntity", "POST /api/v1/entities", "Create an item", "Files, albums and tracks come from uploads instead.")),
		func(ctx context.Context, in *struct{ Body service.CreateEntityInput }) (*out[*domain.Entity], error) {
			e, err := s.svc.CreateEntity(ctx, in.Body)
			return answer(ctx, s, e, err)
		})

	huma.Register(s.api, op("getEntity", "GET /api/v1/entities/{id}", "Read an item and its links"),
		readOne(s, func(ctx context.Context, id uuid.UUID) (found struct {
			Entity    *domain.Entity    `json:"entity"`
			Relations []domain.Relation `json:"relations"`
		}, err error) {
			if found.Entity, err = s.svc.GetEntity(ctx, id); err != nil {
				return found, err
			}
			found.Relations, err = s.svc.ListRelations(ctx, id)
			return found, err
		}))

	huma.Register(s.api, longText(op("updateEntity", "PATCH /api/v1/entities/{id}", "Change an item", "Only the fields given change.")),
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body service.UpdateEntityInput
		}) (*out[*domain.Entity], error) {
			return withID(ctx, s, in.ID, func(ctx context.Context, id uuid.UUID) (*domain.Entity, error) {
				return s.svc.UpdateEntity(ctx, id, in.Body)
			})
		})

	huma.Register(s.api, op("deleteEntity", "DELETE /api/v1/entities/{id}", "Move an item to the trash", "What is inside it goes along."), readOne(s, s.svc.DeleteEntity))

	huma.Register(s.api, op("searchEntities", "GET /api/v1/search", "Search titles and text",
		"A web address finds the article saved from it first."),
		func(ctx context.Context, in *struct {
			Q     string          `query:"q"`
			Type  []domain.Type   `query:"type"`
			Kind  domain.FileKind `query:"kind" doc:"Only files of this kind."`
			Limit int             `query:"limit"`
		}) (*out[[]domain.EntitySummary], error) {
			res, err := s.svc.Search(ctx, in.Q, in.Type, in.Kind, in.Limit)
			return answer(ctx, s, res, err)
		})

	huma.Register(s.api, op("linkEntities", "POST /api/v1/relations", "Link two items"),
		func(ctx context.Context, in *struct {
			Body struct {
				SourceID string `json:"source_id"`
				TargetID string `json:"target_id"`
				Label    string `json:"label,omitempty"`
			}
		}) (*nothing, error) {
			source, target, err := linkEnds(in.Body.SourceID, in.Body.TargetID)
			if err == nil {
				err = s.svc.LinkEntities(ctx, source, target, in.Body.Label)
			}
			return done(ctx, s, err)
		})

	huma.Register(s.api, op("unlinkEntities", "DELETE /api/v1/relations", "Remove a link between two items", "Series and playlists change with setSeriesItems and setPlaylistTracks instead."),
		func(ctx context.Context, in *struct {
			SourceID string `query:"source_id"`
			TargetID string `query:"target_id"`
		}) (*nothing, error) {
			source, target, err := linkEnds(in.SourceID, in.TargetID)
			if err == nil {
				_, err = s.svc.UnlinkEntities(ctx, source, target)
			}
			return done(ctx, s, err)
		})

	huma.Register(s.api, op("getEntityLinks", "GET /api/v1/entities/{id}/links", "List what an item links to and what links to it"), readOne(s, s.svc.EntityLinks))
}

func linkEnds(source, target string) (uuid.UUID, uuid.UUID, error) {
	from, err := domain.ParseID("source_id", source)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	to, err := domain.ParseID("target_id", target)
	return from, to, err
}
