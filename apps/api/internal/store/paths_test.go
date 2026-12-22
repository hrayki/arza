package store_test

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

func TestQueriesReadOnlyFieldsThatExist(t *testing.T) {
	known := map[string]map[string]bool{"properties": {}, "metadata": {}, "changes_json": {}}
	learn := func(column string, shape *domain.Shape) {
		for _, f := range shape.Fields {
			known[column][f.Key] = true
		}
	}
	for _, typ := range domain.Types() {
		learn("properties", typ.Properties)
		learn("metadata", typ.Metadata)
	}
	learn("changes_json", domain.ShapeOf(reflect.TypeFor[domain.Changes]()))

	sources, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	path := regexp.MustCompile(`(properties|metadata|changes_json), *'\$\.([a-z_0-9]+)`)
	found := 0
	for _, name := range append(sources, "../db/schema.sql") {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		text, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range path.FindAllStringSubmatch(string(text), -1) {
			if found++; !known[m[1]][m[2]] {
				t.Errorf("%s reads %s from %s, which no type has", name, m[2], m[1])
			}
		}
	}
	if found < 30 {
		t.Fatalf("found only %d paths: the queries are written another way now", found)
	}
}
