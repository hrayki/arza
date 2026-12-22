package domain

import (
	"reflect"
	"regexp"
	"testing"
)

func TestDescriptionsNameOnlyFieldsTheTypeHas(t *testing.T) {
	name := regexp.MustCompile(`\b[a-z]+(_[a-z]+)+\b`)
	for _, typ := range Types() {
		texts := []string{typ.Description}
		known := map[string]bool{}
		for _, shape := range []*Shape{typ.Properties, typ.Metadata} {
			for _, f := range shape.Fields {
				texts, known[f.Key] = append(texts, f.Description), true
			}
		}
		for _, text := range texts {
			for _, word := range name.FindAllString(text, -1) {
				if !known[word] {
					t.Errorf("%s says %q, and there is no %s", typ.Name, text, word)
				}
			}
		}
	}
}

func TestAWriteKeepsWhatThisVersionDoesNotKnow(t *testing.T) {
	stored := map[string]any{"kind": "image", "thumb": "a-thumb", "index_tries": 2.0, "faces": []any{map[string]any{"name": "Ada"}}}
	err := Edit(func(f *FileMetadata) error {
		f.Indexed, f.IndexTries, f.Turned = true, 0, &Turned{Degrees: 90, Mime: "image/png"}
		return nil
	})(stored)
	want := map[string]any{
		"kind": "image", "thumb": "a-thumb", "indexed": true, "turned": map[string]any{"degrees": 90.0, "mime": "image/png"},
		"faces": []any{map[string]any{"name": "Ada"}},
	}
	if err != nil || !reflect.DeepEqual(stored, want) {
		t.Fatalf("stored %v (%v), want %v", stored, err, want)
	}
}

func TestReadingSkipsAValueOfTheWrongKind(t *testing.T) {
	got := Read[BookMetadata](map[string]any{"pages": "many", "isbn": 12.0, "year": 1987.0, "authors": "Terry Pratchett", "poster": []any{"x"}, "publisher": "Gollancz"})
	want := BookMetadata{Publisher: "Gollancz"}
	want.Year = 1987
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("read %+v, want %+v", got, want)
	}
}
