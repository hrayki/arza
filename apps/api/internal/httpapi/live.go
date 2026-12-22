package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/hrayki/arza/apps/api/internal/live"
)

const pingEvery = 25 * time.Second

func (s *Server) registerLive() {
	s.raw("GET /api/v1/events", rawOperation{
		id: "followEvents", summary: "Follow changes as they happen", description: "Every data line of the stream is one LiveEvent.",
		answer: "text/event-stream", schema: schemaOf[live.Event](s),
	}, s.handleEvents)
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	events, ended, stop, err := s.svc.Events(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	defer stop()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	stream := http.NewResponseController(w)
	send := func(text string) bool {
		_, err := fmt.Fprint(w, text)
		return err == nil && stream.Flush() == nil
	}
	ping := time.NewTicker(pingEvery)
	defer ping.Stop()
	for open := send(": connected\n\n"); open; {
		select {
		case <-r.Context().Done():
			return
		case <-ended:
			return
		case <-ping.C:
			open = send(": ping\n\n")
		case ev := <-events:
			change, err := json.Marshal(ev)
			open = err == nil && send(fmt.Sprintf("data: %s\n\n", change))
		}
	}
}
