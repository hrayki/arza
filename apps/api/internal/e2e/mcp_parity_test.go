package e2e

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/hrayki/arza/apps/api/internal/service"
)

func TestMCPInstructionsContextAndNewTools(t *testing.T) {
	o, _ := newOwnerServer(t)
	ctx := userCtx("dev")

	ctxBody := "Prefer metric units and Lisbon time."
	pinned, err := o.svc.CreateEntity(ctx, service.CreateEntityInput{
		Type: "note", Title: "About me", Body: &ctxBody,
		Properties: map[string]any{"pinned": true},
	})
	if err != nil {
		t.Fatalf("create pinned note: %v", err)
	}
	secretBody := "Top secret pin"
	if _, err := o.svc.CreateEntity(ctx, service.CreateEntityInput{
		Type: "note", Title: "Locked pin", Body: &secretBody,
		Properties: map[string]any{"pinned": true}, Locked: true,
	}); err != nil {
		t.Fatalf("create locked pinned note: %v", err)
	}

	tok, _, err := o.svc.CreateAPIToken(ctx, "mcp-test", "write")
	if err != nil {
		t.Fatalf("create token: %v", err)
	}

	var sessionID string
	rpc := func(id int, method string, params any) map[string]any {
		t.Helper()
		payload, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0", "id": id, "method": method, "params": params,
		})
		req, _ := http.NewRequest(http.MethodPost, o.ts.URL+"/mcp", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Authorization", "Bearer "+tok)
		if sessionID != "" {
			req.Header.Set("Mcp-Session-Id", sessionID)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("mcp %s: %v", method, err)
		}
		defer res.Body.Close()
		if sid := res.Header.Get("Mcp-Session-Id"); sid != "" {
			sessionID = sid
		}
		raw, _ := io.ReadAll(res.Body)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("mcp %s status %d: %s", method, res.StatusCode, string(raw))
		}
		txt := string(raw)
		if strings.HasPrefix(txt, "event:") || strings.Contains(txt, "\ndata:") {
			for _, line := range strings.Split(txt, "\n") {
				if after, ok := strings.CutPrefix(line, "data:"); ok {
					txt = strings.TrimSpace(after)
					break
				}
			}
		}
		var out map[string]any
		if err := json.Unmarshal([]byte(txt), &out); err != nil {
			t.Fatalf("parse mcp %s (%q): %v", method, txt, err)
		}
		return out
	}

	initRes := rpc(1, "initialize", map[string]any{
		"protocolVersion": "2025-03-26",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "test", "version": "1.0"},
	})
	result, _ := initRes["result"].(map[string]any)
	inst, _ := result["instructions"].(string)
	if !strings.Contains(inst, "arza://context") || !strings.Contains(inst, "describe_types") {
		t.Fatalf("missing expected server instructions: %q", inst)
	}

	resRead := rpc(2, "resources/read", map[string]any{"uri": "arza://context"})
	rawRead, _ := json.Marshal(resRead)
	if !strings.Contains(string(rawRead), "Lisbon time") {
		t.Fatalf("arza://context did not return pinned note: %s", string(rawRead))
	}
	if strings.Contains(string(rawRead), "Top secret pin") {
		t.Fatalf("arza://context leaked locked pinned note: %s", string(rawRead))
	}

	typesRes := rpc(3, "tools/call", map[string]any{
		"name":      "describe_types",
		"arguments": map[string]any{"types": []string{"book", "task"}},
	})
	rawTypes, _ := json.Marshal(typesRes)
	if !strings.Contains(string(rawTypes), "edition_id") || !strings.Contains(string(rawTypes), "due_date") {
		t.Fatalf("describe_types missing expected fields: %s", string(rawTypes))
	}

	_ = rpc(4, "tools/call", map[string]any{
		"name": "edit_body",
		"arguments": map[string]any{
			"id":       pinned.ID.String(),
			"old_text": "Lisbon time",
			"new_text": "Lisbon time and EUR",
		},
	})
	rawEdit, _ := json.Marshal(rpc(8, "tools/call", map[string]any{
		"name":      "get_item",
		"arguments": map[string]any{"id": pinned.ID.String()},
	}))
	if !strings.Contains(string(rawEdit), "Lisbon time and EUR") {
		t.Fatalf("edit_body failed: %s", string(rawEdit))
	}

	_ = rpc(5, "tools/call", map[string]any{
		"name":      "delete_item",
		"arguments": map[string]any{"id": pinned.ID.String()},
	})
	trashRes := rpc(6, "tools/call", map[string]any{
		"name":      "list_trash",
		"arguments": map[string]any{},
	})
	rawTrash, _ := json.Marshal(trashRes)
	if !strings.Contains(string(rawTrash), pinned.ID.String()) {
		t.Fatalf("deleted note missing from list_trash: %s", string(rawTrash))
	}
	restoreRes := rpc(7, "tools/call", map[string]any{
		"name":      "restore_entity",
		"arguments": map[string]any{"id": pinned.ID.String()},
	})
	rawRestore, _ := json.Marshal(restoreRes)
	if !strings.Contains(string(rawRestore), "About me") {
		t.Fatalf("restore_entity failed: %s", string(rawRestore))
	}
}
