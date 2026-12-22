package domain

import (
	"maps"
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
	DeletedAt         *time.Time     `json:"deleted_at,omitempty"`
	withheld          map[string]any
}

func (e *Entity) Withhold(property string) {
	v, ok := e.Properties[property]
	if !ok {
		return
	}
	if e.withheld == nil {
		e.withheld = map[string]any{}
	}
	e.withheld[property] = v
	delete(e.Properties, property)
}

func (e *Entity) KeepWithheld(props map[string]any) {
	kept := maps.Clone(props)
	if kept == nil {
		return
	}
	maps.Copy(kept, e.withheld)
	e.withheld = kept
}

func (e *Entity) StoredProperties() map[string]any {
	if len(e.withheld) == 0 {
		return e.Properties
	}
	all := maps.Clone(e.withheld)
	maps.Copy(all, e.Properties)
	return all
}

type EntitySummary struct {
	ID         uuid.UUID      `json:"id"`
	Type       string         `json:"type"`
	Title      string         `json:"title"`
	ParentID   *uuid.UUID     `json:"parent_id,omitempty"`
	Properties map[string]any `json:"properties"`
	Metadata   map[string]any `json:"metadata,omitempty"`
	Version    int            `json:"version"`
	UpdatedAt  time.Time      `json:"updated_at"`
	Snippet    string         `json:"snippet,omitempty"`
	Locked     bool           `json:"locked,omitempty"`
	Builtin    string         `json:"builtin,omitempty"`
}

type ListFilter struct {
	Types    []string
	ParentID *uuid.UUID
	RootOnly bool
	Kind     string
	Newest   bool
	Limit    int
	Offset   int
}

type FolderContents struct {
	ID       uuid.UUID `json:"id"`
	Files    int       `json:"files"`
	Pictures []Picture `json:"pictures"`
}

type Picture struct {
	ID      uuid.UUID `json:"id"`
	Version int64     `json:"version"`
}

type ShowCount struct {
	ID      uuid.UUID `json:"id"`
	Aired   int       `json:"aired"`
	Watched int       `json:"watched"`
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
	withheld   map[string]any
}

type Notification struct {
	ID        uuid.UUID  `json:"id"`
	Kind      string     `json:"kind"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	EntityID  *uuid.UUID `json:"entity_id,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	ReadAt    *time.Time `json:"read_at,omitempty"`
}

func (a *Activity) Withhold(property string, value any) {
	if a.withheld == nil {
		a.withheld = map[string]any{}
	}
	a.withheld[property] = value
}

func (a *Activity) Withheld() map[string]any { return a.withheld }

const (
	ActionCreated  = "created"
	ActionUpdated  = "updated"
	ActionDeleted  = "deleted"
	ActionLinked   = "linked"
	ActionUnlinked = "unlinked"
	ActionFetched  = "fetched"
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
var AllSearchableTypes = slices.Concat([]string{"note", "folder", "event", "task", "file", "file_folder", "episode", "series"}, MediaTypes, MusicTypes)
