package httpapi

import (
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"io"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"

	"encoding/json/jsontext"

	"github.com/danielgtaylor/huma/v2"

	"github.com/hrayki/arza/apps/api/internal/catalog"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/service"
	"github.com/hrayki/arza/apps/api/internal/updater"
)

var answers = huma.Format{
	Marshal: func(w io.Writer, v any) error {
		return jsonv2.MarshalWrite(w, v, json.DefaultOptionsV1(), jsontext.EscapeForHTML(false), jsonv2.FormatNilSliceAsNull(false), jsonv2.FormatNilMapAsNull(false))
	},
	Unmarshal: json.Unmarshal,
}

func described() huma.Config {
	huma.DefaultArrayNullable = false
	cfg := huma.DefaultConfig("Arza API", Version)
	cfg.DocsPath, cfg.OpenAPIPath, cfg.SchemasPath = "/api/docs", "/api/openapi", ""
	cfg.CreateHooks = nil
	cfg.Formats = map[string]huma.Format{"application/json": answers, "json": answers}
	r := huma.NewMapRegistry(components, nameOf)
	cfg.Components.Schemas = r
	r.RegisterTypeAlias(reflect.TypeFor[int](), reflect.TypeFor[int32]())
	provide[domain.Date, day](r)
	provide[domain.Instant, moment](r)
	provide[domain.Moment, moment](r)
	provide[domain.Entity, entity](r)
	provide[domain.EntitySummary, entity](r)
	provide[domain.Activity, activity](r)
	closed[domain.Type](r)
	closed[domain.Status](r)
	closed[domain.Priority](r)
	closed[domain.TaskWhen](r)
	closed[domain.Repeat](r)
	closed[domain.SeriesKind](r)
	closed[domain.FileKind](r)
	closed[domain.FileSort](r)
	closed[domain.SongSort](r)
	closed[domain.BuiltinFolder](r)
	closed[domain.RelationType](r)
	closed[domain.Action](r)
	closed[domain.Subject](r)
	closed[domain.LinkUse](r)
	closed[domain.ActorKind](r)
	closed[domain.NotificationKind](r)
	closed[domain.Scope](r)
	closed[catalog.Kind](r)
	closed[live.Topic](r)
	closed[live.Action](r)
	closed[live.Part](r)
	closed[updater.State](r)
	closed[service.Direction](r)
	closed[service.Theme](r)
	closed[service.StorageMode](r)
	return cfg
}

func provide[T any, P huma.SchemaProvider](r huma.Registry) {
	r.RegisterTypeAlias(reflect.TypeFor[T](), reflect.TypeFor[P]())
}

func closed[T domain.Enum](r huma.Registry) { provide[T, options[T]](r) }

const components = "#/components/schemas/"

func ref(name string) *huma.Schema { return &huma.Schema{Ref: components + name} }

var clearer = map[reflect.Type]string{
	reflect.TypeFor[domain.Status]():   "TitleStatus",
	reflect.TypeFor[domain.Type]():     "EntityType",
	reflect.TypeFor[catalog.Kind]():    "TitleKind",
	reflect.TypeFor[catalog.Result]():  "CatalogTitle",
	reflect.TypeFor[catalog.Series]():  "CatalogSeries",
	reflect.TypeFor[catalog.Edition](): "BookEdition",
	reflect.TypeFor[live.Event]():      "LiveEvent",
	reflect.TypeFor[live.Action]():     "LiveAction",
	reflect.TypeFor[live.Topic]():      "LiveTopic",
	reflect.TypeFor[live.Part]():       "LivePart",
	reflect.TypeFor[updater.Status]():  "UpdateStatus",
	reflect.TypeFor[updater.State]():   "UpdateState",
}

func nameOf(t reflect.Type, hint string) string {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if name := clearer[t]; name != "" {
		return name
	}
	return huma.DefaultSchemaNamer(t, hint)
}

type options[T domain.Enum] struct{}

func (options[T]) Schema(r huma.Registry) *huma.Schema { return valuesOf(r, reflect.TypeFor[T]()) }

func valuesOf(r huma.Registry, enum reflect.Type) *huma.Schema {
	name := nameOf(enum, "")
	if r.Map()[name] == nil {
		s := &huma.Schema{Type: huma.TypeString, Enum: anys(reflect.Zero(enum).Interface().(domain.Enum).Values())}
		s.PrecomputeMessages()
		r.Map()[name] = s
	}
	return ref(name)
}

func anys(values []string) []any {
	out := make([]any, len(values))
	for i, v := range values {
		out[i] = v
	}
	return out
}

type day struct{}

func (day) Schema(huma.Registry) *huma.Schema {
	return &huma.Schema{Type: huma.TypeString, Format: "date"}
}

type moment struct{}

func (moment) Schema(huma.Registry) *huma.Schema {
	return &huma.Schema{Type: huma.TypeString, Format: "date-time"}
}

func object(properties map[string]*huma.Schema, required ...string) *huma.Schema {
	return &huma.Schema{Type: huma.TypeObject, Properties: properties, Required: required}
}

func field(r huma.Registry, f domain.Field, orNull bool) *huma.Schema {
	s := r.Schema(f.Type, true, "")
	if f.Kind == domain.KindEnum {
		s = valuesOf(r, f.Type)
	}
	if s.Ref == "" {
		s.Nullable = orNull
	} else if orNull {
		s = &huma.Schema{AnyOf: []*huma.Schema{s, {Type: "null"}}}
	}
	s.Description, s.Minimum, s.Maximum = f.Description, f.Min, f.Max
	return s
}

func shape(r huma.Registry, of *domain.Shape, orNull bool) *huma.Schema {
	name := of.Name
	if orNull {
		name = strings.TrimSuffix(name, "Properties") + "Change"
	}
	if r.Map()[name] != nil {
		return ref(name)
	}
	var parts []*huma.Schema
	for _, part := range of.Parts {
		if s := shape(r, part, orNull); s != nil {
			parts = append(parts, s)
		}
	}
	own := map[string]*huma.Schema{}
	for _, f := range of.Own {
		if !f.Internal {
			own[f.Key] = field(r, f, orNull)
		}
	}
	switch {
	case len(own) == 0 && len(parts) == 0:
		return nil
	case len(parts) == 0:
		r.Map()[name] = object(own)
	default:
		r.Map()[name] = &huma.Schema{AllOf: append(parts, object(own))}
	}
	return ref(name)
}

func camel(t domain.Type) string {
	var name strings.Builder
	for word := range strings.SplitSeq(string(t), "_") {
		name.WriteString(strings.ToUpper(word[:1]) + word[1:])
	}
	return name.String()
}

func oneOf(name func(domain.Type) string, types []domain.Type) *huma.Schema {
	if len(types) == 1 {
		return ref(name(types[0]))
	}
	union := &huma.Schema{Discriminator: &huma.Discriminator{PropertyName: "type", Mapping: map[string]string{}}}
	for _, t := range types {
		union.OneOf = append(union.OneOf, ref(name(t)))
		union.Discriminator.Mapping[string(t)] = components + name(t)
	}
	return union
}

func entityName(t domain.Type) string { return camel(t) + "Entity" }

func newName(t domain.Type) string { return "New" + camel(t) }

func entitiesOf(types string) *huma.Schema {
	if types == "title" {
		return ref("TitleEntity")
	}
	var list []domain.Type
	for t := range strings.SplitSeq(types, ",") {
		list = append(list, domain.Type(t))
	}
	return oneOf(entityName, list)
}

func only(t domain.Type) *huma.Schema {
	return &huma.Schema{Type: huma.TypeString, Enum: []any{string(t)}}
}

func without(s *huma.Schema, names ...string) *huma.Schema {
	rest := object(maps.Clone(s.Properties))
	for _, name := range names {
		delete(rest.Properties, name)
	}
	rest.Required = slices.DeleteFunc(slices.Clone(s.Required), func(name string) bool { return slices.Contains(names, name) })
	return rest
}

type entity struct{}

func (entity) Schema(r huma.Registry) *huma.Schema {
	if r.Map()["Entity"] != nil {
		return ref("Entity")
	}
	r.Map()["Entity"] = &huma.Schema{}
	whole := without(huma.SchemaFromType(r, reflect.TypeFor[domain.Entity]()), "type", "properties", "metadata")
	row := huma.SchemaFromType(r, reflect.TypeFor[domain.EntitySummary]())
	whole.Properties["snippet"] = row.Properties["snippet"]
	whole.Required = slices.DeleteFunc(whole.Required, func(name string) bool { return !slices.Contains(row.Required, name) })
	r.Map()["EntityFields"] = whole
	var all, titles []domain.Type
	for _, t := range domain.Types() {
		if all = append(all, t.Name); domain.IsTitle(t.Name) {
			titles = append(titles, t.Name)
		}
		own := object(map[string]*huma.Schema{"type": only(t.Name)}, "type")
		for name, of := range map[string]*domain.Shape{"properties": t.Properties, "metadata": t.Metadata} {
			if s := shape(r, of, false); s != nil {
				own.Properties[name] = s
				own.Required = append(own.Required, name)
			}
		}
		slices.Sort(own.Required)
		r.Map()[entityName(t.Name)] = &huma.Schema{Description: t.Description, AllOf: []*huma.Schema{ref("EntityFields"), own}}
	}
	r.Map()["Entity"], r.Map()["TitleEntity"] = oneOf(entityName, all), oneOf(entityName, titles)
	return ref("Entity")
}

type activity struct{}

func (activity) Schema(r huma.Registry) *huma.Schema {
	if r.Map()["Activity"] == nil {
		s := huma.SchemaFromType(r, reflect.TypeFor[domain.Activity]())
		s.Properties["changes"] = shape(r, domain.ShapeOf(reflect.TypeFor[domain.Changes]()), false)
		r.Map()["Activity"] = s
	}
	return ref("Activity")
}

func (s *Server) describeWrites() {
	doc := s.api.OpenAPI()
	r := doc.Components.Schemas

	create := onlyChecks(r, doc.Paths["/api/v1/entities"].Post, "NewEntity")
	r.Map()["NewEntityFields"] = without(create, "type", "properties")
	var made []domain.Type
	for _, t := range domain.Types() {
		if t.Managed {
			continue
		}
		made = append(made, t.Name)
		own := object(map[string]*huma.Schema{"type": only(t.Name)}, "type")
		if s := shape(r, t.Properties, false); s != nil {
			own.Properties["properties"] = s
		}
		r.Map()[newName(t.Name)] = &huma.Schema{AllOf: []*huma.Schema{ref("NewEntityFields"), own}}
	}
	r.Map()["NewEntity"] = oneOf(newName, made)

	update := without(onlyChecks(r, doc.Paths["/api/v1/entities/{id}"].Patch, "EntityChange"))
	change := &huma.Schema{Description: "The properties to change, of the item's type. null clears one."}
	for _, t := range domain.Types() {
		if s := shape(r, t.Properties, true); s != nil && !slices.ContainsFunc(change.AnyOf, func(known *huma.Schema) bool { return known.Ref == s.Ref }) {
			change.AnyOf = append(change.AnyOf, s)
		}
	}
	update.Properties["properties"] = change
	r.Map()["EntityChange"] = update
}

func (s *Server) describeAnswers() {
	doc := s.api.OpenAPI()
	r := doc.Components.Schemas
	for name, schema := range r.Map() {
		t := r.TypeFromRef(components + name)
		if t == nil || t.Kind() != reflect.Struct {
			continue
		}
		for i := range t.NumField() {
			f := t.Field(i)
			if types := f.Tag.Get("of"); types != "" {
				key, _, _ := strings.Cut(f.Tag.Get("json"), ",")
				if f.Type.Kind() == reflect.Slice {
					schema.Properties[key].Items = entitiesOf(types)
				} else {
					schema.Properties[key] = entitiesOf(types)
				}
			}
		}
	}
	for path, answer := range map[string]domain.Type{
		"/api/v1/tasks/{id}/complete": domain.TypeTask, "/api/v1/episodes/{id}/done": domain.TypeEpisode, "/api/v1/books/{id}/edition": domain.TypeBook,
	} {
		doc.Paths[path].Post.Responses["200"].Content["application/json"].Schema = entitiesOf(string(answer))
	}
	doc.Paths["/api/v1/tasks/reschedule"].Post.Responses["200"].Content["application/json"].Schema.Items = entitiesOf(string(domain.TypeTask))
}

func onlyChecks(r huma.Registry, op *huma.Operation, documented string) *huma.Schema {
	body := op.RequestBody.Content["application/json"]
	checked := body.Schema
	name := strings.TrimPrefix(checked.Ref, components)
	*checked = *r.Map()[name]
	delete(r.Map(), name)
	body.Schema = ref(documented)
	return checked
}

type rawOperation struct {
	id, summary, description string
	query                    []*huma.Param
	form                     map[string]*huma.Schema
	body                     string
	answer                   string
	schema                   *huma.Schema
}

func (s *Server) raw(pattern string, op rawOperation, handler http.HandlerFunc) {
	s.mux.HandleFunc(pattern, handler)
	method, path, _ := strings.Cut(pattern, " ")
	doc := &huma.Operation{OperationID: op.id, Method: method, Path: path, Summary: op.summary, Description: op.description, Parameters: op.query}
	for part := range strings.SplitSeq(path, "/") {
		if name, ok := strings.CutPrefix(part, "{"); ok {
			doc.Parameters = append(doc.Parameters, &huma.Param{Name: strings.TrimSuffix(name, "}"), In: "path", Required: true, Schema: &huma.Schema{Type: huma.TypeString}})
		}
	}
	binary := &huma.Schema{Type: huma.TypeString, Format: "binary"}
	switch {
	case op.form != nil:
		op.form["file"] = binary
		doc.RequestBody = &huma.RequestBody{Required: true, Content: map[string]*huma.MediaType{"multipart/form-data": {Schema: object(op.form, "file")}}}
	case op.body != "":
		doc.RequestBody = &huma.RequestBody{Required: true, Content: map[string]*huma.MediaType{op.body: {Schema: binary}}}
	}
	good := &huma.Response{Description: "Done"}
	if op.answer != "" {
		if op.schema == nil {
			op.schema = binary
		}
		good.Description, good.Content = "The answer", map[string]*huma.MediaType{op.answer: {Schema: op.schema}}
	}
	doc.Responses = map[string]*huma.Response{
		"2XX":     good,
		"default": {Description: "Error", Content: map[string]*huma.MediaType{"application/problem+json": {Schema: schemaOf[huma.ErrorModel](s)}}},
	}
	s.api.OpenAPI().AddOperation(doc)
}

func schemaOf[T any](s *Server) *huma.Schema {
	return s.api.OpenAPI().Components.Schemas.Schema(reflect.TypeFor[T](), true, "")
}
