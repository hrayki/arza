package mcpserver

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

func TestToolsNameOnlyWhatExists(t *testing.T) {
	svc, _ := testService(t)
	session := connect(t, svc, true, true)
	listed, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	texts := map[string]string{"the instructions": session.InitializeResult().Instructions}
	known := map[string]bool{}
	var learn func(tool string, schema any)
	learn = func(tool string, schema any) {
		switch s := schema.(type) {
		case []any:
			for _, part := range s {
				learn(tool, part)
			}
		case map[string]any:
			if text, ok := s["description"].(string); ok {
				texts[tool] += "\n" + text
			}
			if fields, ok := s["properties"].(map[string]any); ok {
				for name, field := range fields {
					known[name] = true
					learn(tool, field)
				}
			}
			learn(tool, s["items"])
		}
	}
	for _, tool := range listed.Tools {
		known[tool.Name] = true
		texts[tool.Name] += tool.Description
		learn(tool.Name, tool.InputSchema)
	}
	for _, typ := range domain.Types() {
		for _, shape := range []*domain.Shape{typ.Properties, typ.Metadata} {
			for _, f := range shape.Fields {
				known[f.Key] = true
			}
		}
	}
	for _, word := range answerFields(t) {
		known[word] = true
	}
	name := regexp.MustCompile(`\b[a-z]+(_[a-z]+)+\b`)
	for tool, text := range texts {
		for _, word := range name.FindAllString(text, -1) {
			if !known[word] {
				t.Errorf("%s says %q, which is no tool, parameter, property or answer field", tool, word)
			}
		}
	}
}

func answerFields(t *testing.T) []string {
	t.Helper()
	sources, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	field := regexp.MustCompile("`json:\"([a-z_]+)|\"([a-z_]+)\": ")
	var out []string
	for _, name := range sources {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		text, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range field.FindAllStringSubmatch(string(text), -1) {
			out = append(out, m[1]+m[2])
		}
	}
	return out
}
