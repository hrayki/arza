package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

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

type trayConn struct {
	device  store.Device
	send    chan TrayRequest
	mu      sync.Mutex
	pending map[string]chan TrayResponse
}

type trayHub struct {
	mu    sync.RWMutex
	conns map[uuid.UUID]*trayConn
}

func newTrayHub() *trayHub {
	return &trayHub{conns: map[uuid.UUID]*trayConn{}}
}

func (h *trayHub) register(dev store.Device) *trayConn {
	c := &trayConn{
		device:  dev,
		send:    make(chan TrayRequest, 16),
		pending: map[string]chan TrayResponse{},
	}
	h.mu.Lock()
	h.conns[dev.ID] = c
	h.mu.Unlock()
	return c
}

func (h *trayHub) unregister(id uuid.UUID) {
	h.mu.Lock()
	if c, ok := h.conns[id]; ok {
		delete(h.conns, id)
		close(c.send)
	}
	h.mu.Unlock()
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

func (h *trayHub) pick(target string) *trayConn {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if target != "" {
		for _, c := range h.conns {
			if c.device.ID.String() == target || c.device.Name == target {
				return c
			}
		}
		return nil
	}
	for _, c := range h.conns {
		return c
	}
	return nil
}

func (c *trayConn) SendCh() <-chan TrayRequest { return c.send }

func (c *trayConn) Deliver(resp TrayResponse) {
	c.mu.Lock()
	ch := c.pending[resp.ID]
	delete(c.pending, resp.ID)
	c.mu.Unlock()
	if ch != nil {
		ch <- resp
	}
}

func (c *trayConn) Call(ctx context.Context, method string, params map[string]any) (any, error) {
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

	select {
	case c.send <- TrayRequest{ID: reqID, Method: method, Params: params}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	select {
	case resp := <-ch:
		if resp.Error != "" {
			return nil, errors.New(resp.Error)
		}
		return resp.Result, nil
	case <-time.After(60 * time.Second):
		return nil, errors.New("computer timed out")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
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
	now := time.Now().UTC()
	return raw, &store.Device{ID: id, Name: name, Platform: platform, Version: version, LastSeen: now, CreatedAt: now}, nil
}

func (s *Service) AuthenticateDevice(ctx context.Context, rawToken, version string) (*store.Device, error) {
	dev, err := s.store.Q().GetDeviceByHash(ctx, auth.HashToken(rawToken))
	if err != nil {
		return nil, domain.ErrUnauthorized
	}
	_ = s.store.Q().TouchDevice(ctx, dev.ID, version)
	return dev, nil
}

func (s *Service) AttachTray(dev store.Device) (*trayConn, func()) {
	c := s.trays.register(dev)
	s.publish("device", dev.ID, nil, "online")
	return c, func() {
		s.trays.unregister(dev.ID)
		s.publish("device", dev.ID, nil, "offline")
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
	s.trays.unregister(id)
	return s.store.Q().RemoveDevice(ctx, id)
}

func (s *Service) CallComputer(ctx context.Context, computer, method string, params map[string]any) (any, error) {
	if _, err := writer(ctx); err != nil {
		return nil, err
	}
	if !s.GetSettingBool(ctx, "allow_computers") {
		return nil, errors.New("computer access is disabled: enable 'Can use my computers' in Settings")
	}
	c := s.trays.pick(computer)
	if c == nil {
		if computer != "" {
			return nil, fmt.Errorf("computer %q is not connected", computer)
		}
		return nil, errors.New("no computer is currently connected")
	}
	return c.Call(ctx, method, params)
}

var _ = json.Marshal
