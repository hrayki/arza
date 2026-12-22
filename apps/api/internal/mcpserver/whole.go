package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

type itemAnswer struct {
	Item            json.RawMessage   `json:"item"`
	Body            *string           `json:"body,omitempty"`
	NextBodyOffset  int               `json:"next_body_offset,omitempty"`
	Links           []json.RawMessage `json:"links,omitempty"`
	NextLinksOffset int               `json:"next_links_offset,omitempty"`
	Note            string            `json:"note,omitempty"`
}

func wholeItem(ctx context.Context, svc *service.Service, id uuid.UUID, bodyOffset, linksOffset int) (any, error) {
	if bodyOffset < 0 || linksOffset < 0 || (bodyOffset > 0 && linksOffset > 0) {
		return nil, domain.Invalid("body_offset", "give body_offset or links_offset, 0 or more, one at a time")
	}
	e, err := svc.GetEntity(ctx, id)
	if err != nil {
		return nil, err
	}
	var body string
	if e.Body != nil {
		body, e.Body = *e.Body, nil
	}
	if bodyOffset > len(body) {
		return nil, domain.Invalid("body_offset", "the body is %d bytes long", len(body))
	}
	var out itemAnswer
	if bodyOffset > 0 || linksOffset > 0 {
		out.Item, err = compact(map[string]any{"id": e.ID, "title": clip(e.Title, 200), "version": e.Version})
	} else {
		out.Item, err = shortened(e, maxAnswer/2)
	}
	if err != nil {
		return nil, err
	}
	var links []service.Connection
	if bodyOffset == 0 {
		if links, err = svc.Connections(ctx, id); err != nil {
			return nil, err
		}
		links = after(links, linksOffset)
	}
	room := maxAnswer - envelope - len(out.Item)
	forBody := 0
	if linksOffset == 0 {
		forBody = min(lengthInJSON(body[bodyOffset:]), room)
	}
	if out.Links, err = fitting(links, max(room-forBody, room/3)); err != nil {
		return nil, err
	}
	var notes []string
	if len(out.Links) < len(links) {
		out.NextLinksOffset = linksOffset + len(out.Links)
		notes = append(notes, fmt.Sprintf("There are %d links: call again with links_offset %d for the next ones.", linksOffset+len(links), out.NextLinksOffset))
	}
	if linksOffset == 0 && body != "" {
		for _, l := range out.Links {
			room -= len(l) + 1
		}
		part, end := textFrom(body, bodyOffset, room)
		out.Body = &part
		if end < len(body) {
			out.NextBodyOffset = end
			notes = append(notes, fmt.Sprintf("The body is cut here, at %d of %d bytes: call again with body_offset %d for the rest.", end, len(body), end))
		}
	}
	out.Note = strings.Join(notes, " ")
	return out, nil
}
