package domain

import (
	"errors"
	"reflect"
	"slices"
	"strings"
)

type EntityType struct {
	Name        Type    `json:"name"`
	Description string  `json:"description"`
	HasBody     bool    `json:"has_body"`
	ParentTypes []Type  `json:"parent_types,omitempty"`
	Fields      []Field `json:"fields,omitempty"`
	Managed     bool    `json:"managed,omitempty"`
	Properties  *Shape  `json:"-"`
	Metadata    *Shape  `json:"-"`
	settle      func(props map[string]any) error
}

type settles interface{ settle() error }

func describe[P, M any](t EntityType) *EntityType {
	t.Properties, t.Metadata = ShapeOf(reflect.TypeFor[P]()), ShapeOf(reflect.TypeFor[M]())
	t.Fields = t.Properties.Fields
	if _, ok := any(new(P)).(settles); ok {
		t.settle = func(props map[string]any) error {
			p := Read[P](props)
			if err := any(&p).(settles).settle(); err != nil {
				return err
			}
			Write(props, p)
			return nil
		}
	}
	return &t
}

func Types() []*EntityType { return registry }

func LookupType(name Type) (*EntityType, error) {
	for _, t := range registry {
		if t.Name == name {
			return t, nil
		}
	}
	return nil, Invalid("type", "unknown type %q (known types: %s)", name, strings.Join(name.Values(), ", "))
}

func (t *EntityType) AllowsParent(parent Type) bool { return slices.Contains(t.ParentTypes, parent) }

func (t *EntityType) ApplyProperties(current, patch map[string]any) (map[string]any, error) {
	merged := make(map[string]any, len(current)+len(patch))
	for k, v := range current {
		merged[k] = v
	}
	for _, k := range sortedKeys(patch) {
		f, ok := t.Properties.Field(k)
		if !ok {
			allowed := "none"
			if len(t.Fields) > 0 {
				allowed = strings.Join(t.Properties.keys(), ", ")
			}
			return nil, Invalid("properties."+k, "unknown property for type %s (allowed: %s)", t.Name, allowed)
		}
		if patch[k] == nil {
			delete(merged, k)
			continue
		}
		v, err := f.check(patch[k])
		if err != nil {
			return nil, err
		}
		merged[k] = v
	}
	if t.settle != nil {
		if err := t.settle(merged); err != nil {
			return nil, err
		}
	}
	return merged, nil
}

func (t *EntityType) Accept(props map[string]any) (kept map[string]any, dropped []string) {
	kept = make(map[string]any, len(props))
	for key, value := range props {
		if value == nil {
			continue
		}
		f, known := t.Properties.Field(key)
		if !known {
			dropped = append(dropped, key)
			continue
		}
		v, err := f.check(value)
		if err != nil {
			dropped = append(dropped, key)
			continue
		}
		kept[key] = v
	}
	for t.settle != nil {
		var wrong *ValidationError
		if !errors.As(t.settle(kept), &wrong) {
			break
		}
		key := strings.TrimPrefix(wrong.Field, "properties.")
		if _, ok := kept[key]; !ok {
			break
		}
		delete(kept, key)
		dropped = append(dropped, key)
	}
	slices.Sort(dropped)
	return kept, dropped
}

func (t *EntityType) CleanMetadata(md map[string]any) (dropped int) {
	for _, f := range t.Metadata.Fields {
		value := md[f.Key]
		if value == nil {
			continue
		}
		if kept, ok := f.learned(value); ok {
			md[f.Key] = kept
		} else {
			delete(md, f.Key)
			dropped++
		}
	}
	return dropped
}

func (t *EntityType) KnownProperties(props map[string]any) map[string]any {
	known := make(map[string]any, len(props))
	for k, v := range props {
		if _, ok := t.Properties.Field(k); ok {
			known[k] = v
		}
	}
	return known
}

func RefFields(typ Type) []Field {
	t, err := LookupType(typ)
	if err != nil {
		return nil
	}
	var refs []Field
	for _, f := range t.Fields {
		if f.Kind == KindRef {
			refs = append(refs, f)
		}
	}
	return refs
}
