package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/auth"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type TrayRequest struct {
	ID     string         `json:"id"`
	Method string         `json:"method"`
	Params map[string]any `json:"params"`
}

type TrayResponse struct {
	ID     string `json:"id"`
	Result any    `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
}

type TrayCloseReason int

const (
	TrayGone TrayCloseReason = iota
	TrayReplaced
	TrayRemoved
)

const (
	trayCallTimeout    = 60 * time.Second
	ComputerWriteMax   = 8 << 20
	activitySubjectMax = 500
	activityOutcomeMax = 160
)

var ErrComputerDisconnected = errors.New("the computer disconnected before it answered")

type TrayConn struct {
	device      store.Device
	connectedAt time.Time
	send        chan TrayRequest
	done        chan struct{}
	closeOnce   sync.Once
	reason      TrayCloseReason
	mu          sync.Mutex
	pending     map[string]chan TrayResponse
}

func (c *TrayConn) close(reason TrayCloseReason) {
	c.closeOnce.Do(func() {
		c.reason = reason
		close(c.done)
	})
}

func (c *TrayConn) SendCh() <-chan TrayRequest { return c.send }

func (c *TrayConn) Done() <-chan struct{} { return c.done }

func (c *TrayConn) Reason() TrayCloseReason {
	<-c.done
	return c.reason
}

func (c *TrayConn) Deliver(resp TrayResponse) {
	c.mu.Lock()
	ch := c.pending[resp.ID]
	delete(c.pending, resp.ID)
	c.mu.Unlock()
	if ch != nil {
		ch <- resp
	}
}

func (c *TrayConn) Call(ctx context.Context, method string, params map[string]any) (any, error) {
	reqID := uuid.NewString()
	ch := make(chan TrayResponse, 1)
	c.mu.Lock()
	c.pending[reqID] = ch
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.pending, reqID)
		c.mu.Unlock()
	}()

	timeout := time.NewTimer(trayCallTimeout)
	defer timeout.Stop()
	select {
	case c.send <- TrayRequest{ID: reqID, Method: method, Params: params}:
	case <-c.done:
		return nil, ErrComputerDisconnected
	case <-timeout.C:
		return nil, errors.New("computer timed out")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	select {
	case resp := <-ch:
		if resp.Error != "" {
			return nil, errors.New(resp.Error)
		}
		return resp.Result, nil
	case <-c.done:
		return nil, ErrComputerDisconnected
	case <-timeout.C:
		return nil, errors.New("computer timed out")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

type trayHub struct {
	mu    sync.RWMutex
	conns map[uuid.UUID]*TrayConn
}

func newTrayHub() *trayHub {
	return &trayHub{conns: map[uuid.UUID]*TrayConn{}}
}

func (h *trayHub) register(dev store.Device) *TrayConn {
	c := &TrayConn{
		device:      dev,
		connectedAt: time.Now(),
		send:        make(chan TrayRequest, 16),
		done:        make(chan struct{}),
		pending:     map[string]chan TrayResponse{},
	}
	h.mu.Lock()
	old := h.conns[dev.ID]
	h.conns[dev.ID] = c
	h.mu.Unlock()
	if old != nil {
		old.close(TrayReplaced)
	}
	return c
}

func (h *trayHub) unregister(c *TrayConn) bool {
	h.mu.Lock()
	current := h.conns[c.device.ID] == c
	if current {
		delete(h.conns, c.device.ID)
	}
	h.mu.Unlock()
	c.close(TrayGone)
	return current
}

func (h *trayHub) remove(id uuid.UUID) {
	h.mu.Lock()
	c := h.conns[id]
	delete(h.conns, id)
	h.mu.Unlock()
	if c != nil {
		c.close(TrayRemoved)
	}
}

func (h *trayHub) onlineIDs() map[uuid.UUID]bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make(map[uuid.UUID]bool, len(h.conns))
	for id := range h.conns {
		out[id] = true
	}
	return out
}

func (h *trayHub) pick(target string) *TrayConn {
	target = strings.TrimSpace(target)
	h.mu.RLock()
	defer h.mu.RUnlock()
	var best *TrayConn
	for _, c := range h.conns {
		if target != "" && c.device.ID.String() != target && !strings.EqualFold(c.device.Name, target) {
			continue
		}
		if best == nil || c.connectedAt.After(best.connectedAt) ||
			(c.connectedAt.Equal(best.connectedAt) && c.device.ID.String() > best.device.ID.String()) {
			best = c
		}
	}
	return best
}

type DeviceStatus struct {
	store.Device
	Online bool `json:"online"`
}

func (s *Service) RegisterDevice(ctx context.Context, name, platform, version string) (string, *store.Device, error) {
	if _, err := writer(ctx); err != nil {
		return "", nil, err
	}
	if name == "" {
		return "", nil, domain.Invalid("name", "computer name is required")
	}
	raw, hash, err := auth.RandomToken("arz_dev_")
	if err != nil {
		return "", nil, err
	}
	id, err := s.store.Q().UpsertDevice(ctx, name, platform, version, hash)
	if err != nil {
		return "", nil, err
	}
	return raw, &store.Device{ID: id, Name: name, Platform: platform, Version: version, CreatedAt: time.Now().UTC()}, nil
}

func (s *Service) AuthenticateDevice(ctx context.Context, rawToken, platform, version string) (*store.Device, error) {
	dev, err := s.store.Q().GetDeviceByHash(ctx, auth.HashToken(rawToken))
	if err != nil {
		return nil, domain.ErrUnauthorized
	}
	_ = s.store.Q().TouchDevice(ctx, dev.ID, platform, version)
	return dev, nil
}

func (s *Service) AttachTray(dev store.Device) (*TrayConn, func()) {
	c := s.trays.register(dev)
	s.publish("device", dev.ID, nil, "online")
	return c, func() {
		if s.trays.unregister(c) {
			_ = s.store.Q().TouchDevice(context.Background(), dev.ID, "", "")
			s.publish("device", dev.ID, nil, "offline")
		}
	}
}

func (s *Service) ListDevices(ctx context.Context) ([]DeviceStatus, error) {
	if _, err := principal(ctx); err != nil {
		return nil, err
	}
	devs, err := s.store.Q().ListDevices(ctx)
	if err != nil {
		return nil, err
	}
	online := s.trays.onlineIDs()
	out := make([]DeviceStatus, len(devs))
	for i, d := range devs {
		out[i] = DeviceStatus{Device: d, Online: online[d.ID]}
	}
	return out, nil
}

func (s *Service) RemoveDevice(ctx context.Context, id uuid.UUID) error {
	if _, err := writer(ctx); err != nil {
		return err
	}
	if err := s.store.Q().RemoveDevice(ctx, id); err != nil {
		return err
	}
	s.trays.remove(id)
	return nil
}

func (s *Service) CallComputer(ctx context.Context, computer, method string, params map[string]any) (map[string]any, error) {
	p, err := writer(ctx)
	if err != nil {
		return nil, err
	}
	if !s.GetSettingBool(ctx, "allow_computers") {
		return nil, errors.New("computer access is disabled: enable 'Can use my computers' in Settings")
	}
	if content, ok := params["content"].(string); ok && len(content) > ComputerWriteMax {
		return nil, domain.Invalid("content", "content is larger than %d MiB", ComputerWriteMax>>20)
	}
	c := s.trays.pick(computer)
	if c == nil {
		if computer != "" {
			return nil, fmt.Errorf("computer %q is not connected", computer)
		}
		return nil, errors.New("no computer is currently connected")
	}
	res, callErr := c.Call(ctx, method, params)
	s.recordComputerCall(context.WithoutCancel(ctx), p, c.device, method, params, res, callErr)
	if callErr != nil {
		return nil, fmt.Errorf("%s: %w", c.device.Name, callErr)
	}
	out, ok := res.(map[string]any)
	if !ok {
		out = map[string]any{"result": res}
	}
	out["computer"] = c.device.Name
	return out, nil
}

var computerVerbs = map[string]string{
	"shell":      "ran",
	"read_file":  "read",
	"write_file": "wrote",
	"list_dir":   "listed",
}

func (s *Service) recordComputerCall(ctx context.Context, p domain.Principal, dev store.Device, method string, params map[string]any, res any, callErr error) {
	key := "path"
	if method == "shell" {
		key = "command"
	}
	subject, _ := params[key].(string)
	if method == "list_dir" && subject == "" {
		subject = "~"
	}
	changes := map[string]any{
		"type":     "computer",
		"title":    clip(subject, activitySubjectMax),
		"computer": dev.Name,
		"method":   method,
		"outcome":  computerOutcome(method, res, callErr),
	}
	if cwd, _ := params["cwd"].(string); cwd != "" {
		changes["cwd"] = cwd
	}
	action := computerVerbs[method]
	if action == "" {
		action = method
	}
	err := s.store.Q().RecordActivity(ctx, domain.Activity{
		ActorKind:  p.Actor.Kind,
		ActorID:    p.Actor.ID,
		ActorLabel: p.Actor.Label,
		Action:     action,
		Changes:    changes,
	})
	if err != nil {
		s.log.Warn("record computer call", "err", err)
		return
	}
	s.publish("activity", uuid.Nil, nil, action)
}

func computerOutcome(method string, res any, callErr error) string {
	if callErr != nil {
		return clip("failed: "+callErr.Error(), activityOutcomeMax)
	}
	m, _ := res.(map[string]any)
	switch method {
	case "shell":
		if m["timed_out"] == true {
			return "timed out"
		}
		return fmt.Sprintf("exit code %v", m["exit_code"])
	case "write_file":
		return fmt.Sprintf("%v bytes written", m["bytes"])
	case "read_file":
		if m["truncated"] == true {
			return "read, truncated"
		}
		return "read"
	case "list_dir":
		if entries, ok := m["entries"].([]any); ok {
			return fmt.Sprintf("%d entries", len(entries))
		}
	}
	return "done"
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := n
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "…"
}
