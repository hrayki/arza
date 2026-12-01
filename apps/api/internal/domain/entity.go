package domain

import (
	"slices"
	"time"

	"github.com/google/uuid"
)

type Entity struct {
	ID                uuid.UUID      `json:"id"`
	Type              string         `json:"type"`
	Title             string         `json:"title"`
	Body              *string        `json:"body,omitempty"`
	Properties        map[string]any `json:"properties"`
	ParentID          *uuid.UUID     `json:"parent_id,omitempty"`
	Metadata          map[string]any `json:"metadata"`
	MetadataSource    *string        `json:"metadata_source,omitempty"`
	MetadataFetchedAt *time.Time     `json:"metadata_fetched_at,omitempty"`
	Version           int            `json:"version"`
	Locked            bool           `json:"locked,omitempty"`
	CreatedAt         time.Time      `json:"created_at"`
	UpdatedAt         time.Time      `json:"updated_at"`
}

type EntitySummary struct {
	ID         uuid.UUID      `json:"id"`
	Type       string         `json:"type"`
	Title      string         `json:"title"`
	ParentID   *uuid.UUID     `json:"parent_id,omitempty"`
	Properties map[string]any `json:"properties"`
	Metadata   map[string]any `json:"metadata,omitempty"`
	UpdatedAt  time.Time      `json:"updated_at"`
	Snippet    string         `json:"snippet,omitempty"`
	Locked     bool           `json:"locked,omitempty"`
	Builtin    string         `json:"builtin,omitempty"`
}

type Relation struct {
	ID        uuid.UUID `json:"id"`
	SourceID  uuid.UUID `json:"source_id"`
	TargetID  uuid.UUID `json:"target_id"`
	Type      string    `json:"type"`
	Position  *float64  `json:"position,omitempty"`
	Label     string    `json:"label,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type Activity struct {
	ID         uuid.UUID      `json:"id"`
	EntityID   *uuid.UUID     `json:"entity_id,omitempty"`
	ActorKind  ActorKind      `json:"actor_kind"`
	ActorID    string         `json:"actor_id"`
	ActorLabel string         `json:"actor_label"`
	Action     string         `json:"action"`
	Changes    map[string]any `json:"changes"`
	UndoneAt   *time.Time     `json:"undone_at,omitempty"`
	CreatedAt  time.Time      `json:"created_at"`
}

const (
	ActionCreated  = "created"
	ActionUpdated  = "updated"
	ActionDeleted  = "deleted"
	ActionLinked   = "linked"
	ActionUnlinked = "unlinked"
)

const (
	RelationReferences = "references"
	RelationAttachedTo = "attached_to"
	RelationInPlaylist = "in_playlist"
	RelationInSeries   = "in_series"
)

func NewID() uuid.UUID { return uuid.Must(uuid.NewV7()) }

var MediaTypes = []string{"movie", "show", "book", "game", "podcast", "article"}
var SeriesKinds = []string{"book", "movie", "show", "game", "podcast"}
var MusicTypes = []string{"album", "track", "artist", "playlist"}
var LedgerTypes = []string{"money_account", "transaction", "budget", "workout", "routine", "measurement", "health_day"}
var AllSearchableTypes = append(append(slices.Clone([]string{"note", "folder", "event", "task", "file", "file_folder", "episode", "series"}), MediaTypes...), append(slices.Clone(MusicTypes), LedgerTypes...)...)
