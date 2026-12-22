package service

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/media"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type written struct {
	e     domain.Entity
	wrong int
}

func readWritten(raw json.RawMessage) (w written, ok bool) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return w, false
	}
	read := func(name string, into any) bool {
		given, there := fields[name]
		if !there || string(given) == "null" {
			return false
		}
		if json.Unmarshal(given, into) != nil {
			w.wrong++
			return false
		}
		return true
	}
	if !read("id", &w.e.ID) || w.e.ID == uuid.Nil || !read("type", &w.e.Type) {
		return w, false
	}
	read("title", &w.e.Title)
	read("body", &w.e.Body)
	read("version", &w.e.Version)
	read("locked", &w.e.Locked)
	read("metadata_source", &w.e.MetadataSource)
	for name, into := range map[string]*map[string]any{"properties": &w.e.Properties, "metadata": &w.e.Metadata} {
		if !read(name, into) || *into == nil {
			*into = map[string]any{}
		}
	}
	for name, into := range map[string]*time.Time{"created_at": &w.e.CreatedAt, "updated_at": &w.e.UpdatedAt} {
		if !read(name, into) {
			*into = time.Time{}
		}
	}
	for name, into := range map[string]**time.Time{"metadata_fetched_at": &w.e.MetadataFetchedAt, "deleted_at": &w.e.DeletedAt} {
		if !read(name, into) {
			*into = nil
		}
	}
	if !read("parent_id", &w.e.ParentID) {
		w.e.ParentID = nil
	}
	return w, true
}

func isScalar(v any) bool {
	switch v.(type) {
	case string, float64, bool:
		return true
	}
	return false
}

func listOf(of func(any) bool) func(any) bool {
	return func(v any) bool {
		list, ok := v.([]any)
		for _, item := range list {
			ok = ok && of(item)
		}
		return ok
	}
}

func isText(v any) bool { _, ok := v.(string); return ok }

func isFields(v any) bool {
	fields, ok := v.(map[string]any)
	for _, value := range fields {
		ok = ok && isScalar(value)
	}
	return ok
}

func isDay(v any) bool {
	s, _ := v.(string)
	if len(s) > len(time.DateOnly) {
		s = s[:len(time.DateOnly)]
	}
	_, err := time.Parse(time.DateOnly, s)
	return err == nil || v == ""
}

var metadataShapes = shapes(map[string]func(any) bool{
	"tracks": listOf(isFields), "tags": isFields, "turned": isFields, "poster": isFields, "aired": isDay, "latest_episode": isDay,
}, map[string]func(any) bool{
	"authors developers directors publishers platforms genres versions " + store.RemovedEpisodes:                                                      listOf(isText),
	"key thumb preview kind mime sha256 dhash original_name repeat_day width height duration pages size indexed index_failed index_tries index_after": isScalar,
	"provider provider_id overview year runtime released network air_status series series_id series_position poster_url url site":                     isScalar,
	"reading_minutes words isbn publisher published edition_title edition_format attribution album_type label feed_url image builtin":                 isScalar,
})

func shapes(all map[string]func(any) bool, more map[string]func(any) bool) map[string]func(any) bool {
	for names, fits := range more {
		for _, name := range strings.Fields(names) {
			all[name] = fits
		}
	}
	return all
}

func cleanMetadata(md map[string]any) (dropped int) {
	for key, value := range md {
		if fits := metadataShapes[key]; value != nil && fits != nil && !fits(value) {
			delete(md, key)
			dropped++
		}
	}
	if taken, ok := md["taken_at"]; ok {
		s, _ := taken.(string)
		if at, err := time.Parse(time.RFC3339, s); err == nil {
			md["taken_at"] = domain.Timestamp(at)
		} else {
			delete(md, "taken_at")
			dropped++
		}
	}
	return dropped
}

func coverKeys(v any) []string {
	switch v := v.(type) {
	case string:
		if media.KeyPattern.MatchString(v) {
			return []string{v}
		}
	case map[string]any:
		var keys []string
		for _, value := range v {
			keys = append(keys, coverKeys(value)...)
		}
		return keys
	}
	return nil
}
