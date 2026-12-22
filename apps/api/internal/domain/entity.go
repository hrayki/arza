package domain

import (
	"maps"
	"time"

	"github.com/google/uuid"
)

type Entity struct {
	ID                uuid.UUID      `json:"id"`
	Type              Type           `json:"type"`
	Title             string         `json:"title"`
	Body              *string        `json:"body,omitempty" doc:"Markdown. Only in an answer about one item, not in lists."`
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
	Type       Type           `json:"type"`
	Title      string         `json:"title"`
	ParentID   *uuid.UUID     `json:"parent_id,omitempty"`
	Properties map[string]any `json:"properties"`
	Metadata   map[string]any `json:"metadata"`
	Version    int            `json:"version"`
	CreatedAt  time.Time      `json:"created_at"`
	UpdatedAt  time.Time      `json:"updated_at"`
	Snippet    string         `json:"snippet,omitempty" doc:"The words around a match, with each match between ⟦ and ⟧. Only in search answers."`
	Locked     bool           `json:"locked,omitempty"`
}

type ListFilter struct {
	Types    []Type
	ParentID *uuid.UUID
	RootOnly bool
	Kind     FileKind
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
	ID        uuid.UUID    `json:"id"`
	SourceID  uuid.UUID    `json:"source_id"`
	TargetID  uuid.UUID    `json:"target_id"`
	Type      RelationType `json:"type"`
	Position  *float64     `json:"position,omitempty"`
	Label     string       `json:"label,omitempty"`
	CreatedAt time.Time    `json:"created_at"`
}

type NotificationKind string

const NotifyReminder NotificationKind = "reminder"

func (NotificationKind) Values() []string { return texts(NotifyReminder) }

type Notification struct {
	ID        uuid.UUID        `json:"id"`
	Kind      NotificationKind `json:"kind"`
	Title     string           `json:"title"`
	Body      string           `json:"body"`
	EntityID  *uuid.UUID       `json:"entity_id,omitempty"`
	CreatedAt time.Time        `json:"created_at"`
	ReadAt    *time.Time       `json:"read_at,omitempty"`
}

func NewID() uuid.UUID { return uuid.Must(uuid.NewV7()) }
