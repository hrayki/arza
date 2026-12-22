package e2e

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/httpapi"
	"github.com/hrayki/arza/apps/api/internal/service"
)

var record = flag.String("record", "", "write one answer of each GET operation to this folder")

func (l *library) ask(t *testing.T, o *ownerServer, method string, c call) (int, string, []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, o.ts.URL+c.at, strings.NewReader(c.body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(l.session)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, res.Header.Get("Content-Type"), body
}

func sample(typ reflect.Type) reflect.Value {
	v := reflect.New(typ).Elem()
	switch value := v.Interface().(type) {
	case domain.Date:
		return reflect.ValueOf(domain.Date("2026-03-02"))
	case domain.TimeOfDay:
		return reflect.ValueOf(domain.TimeOfDay("18:00"))
	case domain.Instant:
		return reflect.ValueOf(domain.Instant("2026-03-02T18:00:00Z"))
	case domain.Moment:
		return reflect.ValueOf(domain.Moment("2026-03-02T18:00:00.000000000Z"))
	case domain.Ref:
		return reflect.ValueOf(domain.Ref(domain.NewID().String()))
	case domain.Enum:
		if typ.Kind() == reflect.String {
			v.SetString(value.Values()[0])
			return v
		}
	}
	switch typ.Kind() {
	case reflect.String:
		v.SetString("Some text")
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int64:
		v.SetInt(3)
	case reflect.Float64:
		v.SetFloat(1.5)
	case reflect.Pointer:
		v.Set(reflect.New(typ.Elem()))
		v.Elem().Set(sample(typ.Elem()))
	case reflect.Slice:
		v.Set(reflect.Append(v, sample(typ.Elem())))
	case reflect.Map:
		v.Set(reflect.MakeMap(typ))
		v.SetMapIndex(sample(typ.Key()), sample(typ.Elem()))
	case reflect.Struct:
		for i := range typ.NumField() {
			v.Field(i).Set(sample(typ.Field(i).Type))
		}
	}
	return v
}

func fillEverything(t *testing.T, svc *service.Service) {
	t.Helper()
	filled := func(shape *domain.Shape) map[string]any {
		fields := map[string]any{}
		for _, f := range shape.Fields {
			fields[f.Key] = sample(f.Type).Interface()
		}
		return fields
	}
	for _, typ := range domain.Types() {
		e := &domain.Entity{Type: typ.Name, Title: "A full " + string(typ.Name), Properties: filled(typ.Properties), Metadata: filled(typ.Metadata)}
		if typ.Name == domain.TypeFileFolder {
			e.Metadata = nil
		}
		insert(t, svc, e)
	}
	insert(t, svc, &domain.Entity{
		Type: domain.TypeShow, Title: "A show from an older version", Properties: map[string]any{"status": "want"},
		Metadata: map[string]any{"authors": nil, "genres": nil, "isbn": "", "pages": 0, "year": 2011},
	})
}

func TestAnswersAreWhatTheDescriptionSays(t *testing.T) {
	lib := buildLibrary(t)
	o := lib.copyOf(t, lib.withSecrets)
	fillEverything(t, o.svc)
	doc := o.ts.Config.Handler.(*httpapi.Server).API().OpenAPI()
	for _, schema := range doc.Components.Schemas.Map() {
		prepare(schema)
	}
	answered := map[string]bool{}
	routes := slices.SortedFunc(maps.Keys(walkedRoutes), func(a, b string) int {
		return strings.Compare(strings.Replace(a, "GET", "", 1), strings.Replace(b, "GET", "", 1))
	})
	for _, route := range routes {
		method, path, _ := strings.Cut(route, " ")
		op := operationOf(doc, method, path)
		if op == nil || path == "/api/v1/events" || (walkedRoutes[route].ownerOnly && method != http.MethodGet) || path == "/api/v1/auth/logout" {
			continue
		}
		for _, c := range walkedRoutes[route].calls {
			for _, c := range lib.fill(t, c) {
				if strings.HasPrefix(c.body, "form:") {
					continue
				}
				status, kind, body := lib.ask(t, o, method, c)
				if !strings.Contains(kind, "json") {
					continue
				}
				if status < 300 {
					answered[op.OperationID] = true
				}
				lib.matches(t, doc, op, status, c, body)
				if *record != "" && status < 300 && method == http.MethodGet {
					recordAnswer(t, op.OperationID, body)
				}
			}
		}
	}
	for _, must := range []string{"listEntities", "getEntity", "updateEntity", "listSchedule", "listUpNext", "listSeries", "getSeries", "listActivity", "listPhotos", "getMusicStats", "searchEntities", "listFiles", "listTasks", "getMusic", "listSongs"} {
		if !answered[must] {
			t.Errorf("%s was never answered, so nothing checked it", must)
		}
	}
}

func prepare(schema *huma.Schema) {
	schema.PrecomputeMessages()
	for _, part := range schema.AllOf {
		prepare(part)
	}
}

func operationOf(doc *huma.OpenAPI, method, path string) *huma.Operation {
	item := doc.Paths[path]
	if item == nil {
		return nil
	}
	return map[string]*huma.Operation{"GET": item.Get, "POST": item.Post, "PUT": item.Put, "PATCH": item.Patch, "DELETE": item.Delete}[method]
}

func (l *library) matches(t *testing.T, doc *huma.OpenAPI, op *huma.Operation, status int, c call, body []byte) {
	t.Helper()
	described := op.Responses["default"]
	if status < 300 {
		described = op.Responses["2XX"]
		if ok := op.Responses["200"]; ok != nil {
			described = ok
		}
	}
	var schema *huma.Schema
	for _, kind := range described.Content {
		schema = kind.Schema
	}
	var answer any
	if err := json.Unmarshal(body, &answer); err != nil {
		t.Errorf("%s %s answers %d %s: %v", op.OperationID, c.at, status, short(string(body)), err)
		return
	}
	if at := nullIn(answer); at != "" {
		t.Errorf("%s %s: %s is null\n%s", op.OperationID, c.at, at, short(string(body)))
	}
	found := &huma.ValidateResult{}
	huma.Validate(doc.Components.Schemas, schema, huma.NewPathBuffer([]byte{}, 0), huma.ModeReadFromServer, answer, found)
	for _, err := range found.Errors {
		t.Errorf("%s %s: %v\n%s", op.OperationID, c.at, err, short(string(body)))
	}
}

func nullIn(value any) string {
	switch v := value.(type) {
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(v)) {
			if v[key] == nil {
				return key
			}
			if at := nullIn(v[key]); at != "" {
				return key + "." + at
			}
		}
	case []any:
		for i, item := range v {
			if at := nullIn(item); at != "" {
				return fmt.Sprintf("%d.%s", i, at)
			}
		}
	}
	return ""
}

func shapeOf(value any) string {
	switch v := value.(type) {
	case map[string]any:
		var b strings.Builder
		for _, key := range slices.Sorted(maps.Keys(v)) {
			b.WriteString(key + ":" + shapeOf(v[key]) + ",")
		}
		return "{" + b.String() + "}"
	case []any:
		if len(v) == 0 {
			return "[]"
		}
		return "[" + shapeOf(v[0]) + "]"
	}
	return fmt.Sprintf("%T", value)
}

func recordAnswer(t *testing.T, operation string, body []byte) {
	t.Helper()
	var answer any
	if err := json.Unmarshal(body, &answer); err != nil {
		t.Fatal(err)
	}
	if items, ok := answer.([]any); ok {
		seen := map[string]bool{}
		answer = slices.DeleteFunc(items, func(item any) bool {
			shape := shapeOf(item)
			known := seen[shape]
			seen[shape] = true
			return known
		})
	}
	text, err := json.MarshalIndent(answer, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(*record, operation+".json")
	if known, err := os.Stat(file); err == nil && known.Size() >= int64(len(text)) {
		return
	}
	if err := os.WriteFile(file, append(text, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
}
