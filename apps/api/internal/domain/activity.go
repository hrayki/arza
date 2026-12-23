package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type Action string

const (
	ActionCreated    Action = "created"
	ActionUpdated    Action = "updated"
	ActionDeleted    Action = "deleted"
	ActionLinked     Action = "linked"
	ActionUnlinked   Action = "unlinked"
	ActionFetched    Action = "fetched"
	ActionShared     Action = "shared"
	ActionRequested  Action = "requested"
	ActionDownloaded Action = "downloaded"
	ActionStarted    Action = "started"
)

func (Action) Values() []string {
	return texts(ActionCreated, ActionUpdated, ActionDeleted, ActionLinked, ActionUnlinked,
		ActionFetched, ActionShared, ActionRequested, ActionDownloaded, ActionStarted)
}

type Subject string

const (
	SubjectSettings Subject = "settings"
	SubjectAddress  Subject = "address"
	SubjectUpdate   Subject = "update"
)

func (Subject) Values() []string {
	return append(Type("").Values(), texts(SubjectSettings, SubjectAddress, SubjectUpdate)...)
}

type Activity struct {
	ID         uuid.UUID      `json:"id"`
	EntityID   *uuid.UUID     `json:"entity_id,omitempty"`
	ActorKind  ActorKind      `json:"actor_kind"`
	ActorID    string         `json:"actor_id"`
	ActorLabel string         `json:"actor_label"`
	Action     Action         `json:"action"`
	Changes    map[string]any `json:"changes"`
	Changed    []ChangedPart  `json:"changed,omitempty" doc:"What an edit changed, in the order to say it."`
	UndoneAt   *time.Time     `json:"undone_at,omitempty"`
	CreatedAt  time.Time      `json:"created_at"`
	withheld   map[string]any
}

type ActivityFilter struct {
	EntityID *uuid.UUID
	Action   Action
	By       ActorKind
}

type ChangedPart struct {
	What string `json:"what" doc:"title, words, folder, locked, turned, content, tracks, titles, details, restored, or the property or setting that changed."`
	From string `json:"from,omitempty" doc:"What it was. For words, how many there were; for a folder or another item, its title."`
	To   string `json:"to,omitempty" doc:"What it became."`
}

type Changes struct {
	Type           Subject        `json:"type,omitempty" doc:"What was changed: an item's type, or settings, address or update."`
	Title          string         `json:"title,omitempty" doc:"Its name then."`
	Before         any            `json:"before,omitempty" doc:"What was there: an item's title, body, properties and folder, a link's label and position, or a setting's value."`
	After          any            `json:"after,omitempty" doc:"A setting's new value."`
	MetadataBefore map[string]any `json:"metadata_before,omitempty" doc:"The details that were there."`
	Restored       bool           `json:"restored,omitempty" doc:"True when it came back from the trash."`
	Undo           bool           `json:"undo,omitempty" doc:"True when it is the undo of an earlier edit."`
	Cascade        []uuid.UUID    `json:"cascade,omitempty" doc:"What was deleted along with it."`
	Rotated        int            `json:"rotated,omitempty" doc:"Degrees a photo was turned."`
	ContentBefore  *FileContent   `json:"content_before,omitempty" doc:"The file's content that was there."`
	ContentAfter   *FileContent   `json:"content_after,omitempty" doc:"The file's new content."`
	TracksBefore   []MemberBefore `json:"tracks_before,omitempty" doc:"The playlist's tracks that were there."`
	SeriesBefore   []MemberBefore `json:"series_before,omitempty" doc:"The series' titles that were there."`
	Target         string         `json:"target,omitempty" doc:"Id of the item at the other end of a link, or of the file or folder a one-time link is for."`
	TargetTitle    string         `json:"target_title,omitempty" doc:"Its title then."`
	Relation       RelationType   `json:"relation,omitempty" doc:"The kind of link."`
	Label          string         `json:"label,omitempty" doc:"The link's label."`
	Position       *float64       `json:"position,omitempty" doc:"The link's place in its list."`
	Setting        string         `json:"setting,omitempty" doc:"The setting that was changed."`
	Link           LinkUse        `json:"link,omitempty" doc:"What the one-time link does."`
	ExpiresAt      Moment         `json:"expires_at,omitempty" doc:"When the one-time link stops working."`
	From           string         `json:"from,omitempty" doc:"The version an update started from."`
	To             string         `json:"to,omitempty" doc:"The version an update goes to."`
	Locked         bool           `json:"locked,omitempty" doc:"True when the item was locked then."`
}

type LinkUse string

const (
	LinkDownload LinkUse = "download"
	LinkUpload   LinkUse = "upload"
)

func (LinkUse) Values() []string { return texts(LinkDownload, LinkUpload) }

type FileContent struct {
	Key  string `json:"key"`
	Size int64  `json:"size"`
	Hash string `json:"sha256"`
}

type MemberBefore struct {
	ID       uuid.UUID `json:"id"`
	Position *float64  `json:"position,omitempty"`
	Label    string    `json:"label,omitempty"`
}

func (m *MemberBefore) UnmarshalJSON(raw []byte) error {
	if err := json.Unmarshal(raw, &m.ID); err == nil {
		return nil
	}
	type written MemberBefore
	return json.Unmarshal(raw, (*written)(m))
}

func (a *Activity) Withhold(property string, value any) {
	if a.withheld == nil {
		a.withheld = map[string]any{}
	}
	a.withheld[property] = value
}

func (a *Activity) Withheld() map[string]any { return a.withheld }
