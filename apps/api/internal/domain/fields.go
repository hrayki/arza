package domain

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"sync"
)

type FieldKind string

const (
	KindText    FieldKind = "text"
	KindNumber  FieldKind = "number"
	KindInteger FieldKind = "integer"
	KindBool    FieldKind = "boolean"
	KindDate    FieldKind = "date"
	KindTime    FieldKind = "time"
	KindInstant FieldKind = "instant"
	KindMoment  FieldKind = "moment"
	KindEnum    FieldKind = "enum"
	KindRef     FieldKind = "ref"
	KindOther   FieldKind = "other"
)

type Field struct {
	Key         string       `json:"key"`
	Kind        FieldKind    `json:"kind"`
	Description string       `json:"description"`
	Options     []string     `json:"options,omitempty"`
	Targets     []Type       `json:"targets,omitempty"`
	Min         *float64     `json:"min,omitempty"`
	Max         *float64     `json:"max,omitempty"`
	Internal    bool         `json:"-"`
	Type        reflect.Type `json:"-"`
	omitted     bool
	index       []int
}

type Shape struct {
	Name   string
	Parts  []*Shape
	Own    []Field
	Fields []Field
}

func (s *Shape) Field(key string) (Field, bool) {
	for _, f := range s.Fields {
		if f.Key == key {
			return f, true
		}
	}
	return Field{}, false
}

func (s *Shape) keys() []string {
	keys := make([]string, len(s.Fields))
	for i, f := range s.Fields {
		keys[i] = f.Key
	}
	return keys
}

var shapes sync.Map

func ShapeOf(t reflect.Type) *Shape {
	if known, ok := shapes.Load(t); ok {
		return known.(*Shape)
	}
	s := &Shape{Name: t.Name()}
	for i := range t.NumField() {
		sf := t.Field(i)
		if sf.Anonymous {
			part := ShapeOf(sf.Type)
			s.Parts = append(s.Parts, part)
			for _, f := range part.Fields {
				f.index = append([]int{i}, f.index...)
				s.Fields = append(s.Fields, f)
			}
			continue
		}
		f := fieldOf(sf)
		f.index = []int{i}
		s.Own, s.Fields = append(s.Own, f), append(s.Fields, f)
	}
	shapes.Store(t, s)
	return s
}

func fieldOf(sf reflect.StructField) Field {
	key, options, _ := strings.Cut(sf.Tag.Get("json"), ",")
	f := Field{
		Key: key, Kind: kindOf(sf.Type), Description: sf.Tag.Get("doc"), Type: sf.Type,
		Min: limit(sf, "min"), Max: limit(sf, "max"),
		Internal: sf.Tag.Get("internal") == "true", omitted: options == "omitempty",
	}
	if f.Kind == KindEnum {
		f.Options = reflect.Zero(sf.Type).Interface().(Enum).Values()
	}
	if to := sf.Tag.Get("to"); to != "" {
		f.Targets = []Type{Type(to)}
	}
	return f
}

func limit(sf reflect.StructField, tag string) *float64 {
	raw, ok := sf.Tag.Lookup(tag)
	if !ok {
		return nil
	}
	n, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		panic(fmt.Sprintf("%s of %s: %v", tag, sf.Name, err))
	}
	return &n
}

var kindOfType = map[reflect.Type]FieldKind{
	reflect.TypeFor[Date]():      KindDate,
	reflect.TypeFor[TimeOfDay](): KindTime,
	reflect.TypeFor[Instant]():   KindInstant,
	reflect.TypeFor[Moment]():    KindMoment,
	reflect.TypeFor[Ref]():       KindRef,
}

func kindOf(t reflect.Type) FieldKind {
	if kind, ok := kindOfType[t]; ok {
		return kind
	}
	if t.Kind() == reflect.String && t.Implements(reflect.TypeFor[Enum]()) {
		return KindEnum
	}
	switch t.Kind() {
	case reflect.Pointer:
		if kind := kindOf(t.Elem()); kind == KindInteger || kind == KindNumber {
			return kind
		}
	case reflect.String:
		return KindText
	case reflect.Bool:
		return KindBool
	case reflect.Int, reflect.Int64:
		return KindInteger
	case reflect.Float64:
		return KindNumber
	}
	return KindOther
}

func Read[T any](stored map[string]any) (v T) {
	into := reflect.ValueOf(&v).Elem()
	for _, f := range ShapeOf(into.Type()).Fields {
		if raw := stored[f.Key]; raw != nil {
			decode(raw, into.FieldByIndex(f.index))
		}
	}
	return v
}

func Write(stored map[string]any, v any) {
	from := reflect.Indirect(reflect.ValueOf(v))
	for _, f := range ShapeOf(from.Type()).Fields {
		value := from.FieldByIndex(f.index)
		if f.omitted && value.IsZero() {
			delete(stored, f.Key)
		} else {
			stored[f.Key] = encode(value)
		}
	}
}

func Edit[T any](change func(*T) error) func(stored map[string]any) error {
	return func(stored map[string]any) error {
		v := Read[T](stored)
		if err := change(&v); err != nil {
			return err
		}
		Write(stored, v)
		return nil
	}
}

func Fields(v any) map[string]any {
	stored := map[string]any{}
	Write(stored, v)
	return stored
}

func Patch[T any](stored map[string]any, change func(*T)) map[string]any {
	v := Read[T](stored)
	was := Fields(v)
	change(&v)
	patch := Fields(v)
	for key, before := range was {
		if after, kept := patch[key]; !kept {
			patch[key] = nil
		} else if reflect.DeepEqual(before, after) {
			delete(patch, key)
		}
	}
	return patch
}

func decode(raw any, into reflect.Value) {
	switch into.Kind() {
	case reflect.String:
		if s, ok := raw.(string); ok {
			into.SetString(s)
		}
	case reflect.Bool:
		if b, ok := raw.(bool); ok {
			into.SetBool(b)
		}
	case reflect.Int, reflect.Int64:
		if n, ok := toFloat(raw); ok {
			into.SetInt(int64(n))
		}
	case reflect.Float64:
		if n, ok := toFloat(raw); ok {
			into.SetFloat(n)
		}
	case reflect.Interface:
		into.Set(reflect.ValueOf(raw))
	default:
		text, err := json.Marshal(raw)
		if err != nil || json.Unmarshal(text, into.Addr().Interface()) != nil {
			into.SetZero()
		}
	}
}

func encode(v reflect.Value) any {
	switch v.Kind() {
	case reflect.String:
		return v.String()
	case reflect.Bool:
		return v.Bool()
	case reflect.Int, reflect.Int64:
		return float64(v.Int())
	case reflect.Float64:
		return v.Float()
	}
	var out any
	text, err := json.Marshal(v.Interface())
	if err == nil {
		err = json.Unmarshal(text, &out)
	}
	if err != nil {
		panic(fmt.Sprintf("store a %s: %v", v.Type(), err))
	}
	return out
}
