package live

import (
	"sync"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

type Topic string

const (
	Settings      Topic = "settings"
	Activity      Topic = "activity"
	Import        Topic = "import"
	Listens       Topic = "music_listen"
	Notifications Topic = "notification"
)

func (Topic) Values() []string {
	return append(domain.Type("").Values(), domain.Texts([]Topic{Settings, Activity, Import, Listens, Notifications})...)
}

type Action string

const (
	Created Action = "created"
	Updated Action = "updated"
	Deleted Action = "deleted"
	Undone  Action = "undone"
	Read    Action = "read"
)

func (Action) Values() []string {
	return domain.Texts([]Action{Created, Updated, Deleted, Undone, Read})
}

type Part string

const (
	Title      Part = "title"
	Body       Part = "body"
	Properties Part = "properties"
	Place      Part = "place"
	Locked     Part = "locked"
)

func (Part) Values() []string {
	return domain.Texts([]Part{Title, Body, Properties, Place, Locked})
}

type Event struct {
	Type     Topic  `json:"type" doc:"What changed: a type of item, or something that isn't an item."`
	ID       string `json:"id,omitempty" doc:"The item that changed. Missing when several did."`
	ParentID string `json:"parent_id,omitempty" doc:"The folder, show or podcast it is in."`
	Action   Action `json:"action"`
	Version  int    `json:"version,omitempty" doc:"The item's version after the change."`
	Fields   []Part `json:"fields,omitempty" doc:"What was written of an item. Missing when it could be anything."`
}

type Hub struct {
	mu   sync.RWMutex
	subs map[chan Event]struct{}
}

func NewHub() *Hub {
	return &Hub{subs: map[chan Event]struct{}{}}
}

func (h *Hub) Subscribe() (<-chan Event, func()) {
	ch := make(chan Event, 256)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.subs, ch)
		h.mu.Unlock()
	}
}

func (h *Hub) Publish(ev Event) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for ch := range h.subs {
		select {
		case ch <- ev:
		default:
		}
	}
}
