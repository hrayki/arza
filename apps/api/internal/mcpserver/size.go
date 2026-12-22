package mcpserver

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

const (
	maxAnswer  = 30_000
	maxForView = 200_000
	envelope   = 1_000
	maxRow     = 4_000
)

func compact(v any) (json.RawMessage, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}

type listing struct {
	Items      []json.RawMessage `json:"items"`
	NextOffset int               `json:"next_offset,omitempty"`
	Note       string            `json:"note,omitempty"`
}

func listed[T any](rows []T, offset int, more bool, narrower string) (*listing, error) {
	kept, err := fitting(rows, maxAnswer-envelope)
	if err != nil {
		return nil, err
	}
	out := &listing{Items: kept}
	if more || len(kept) < len(rows) {
		out.NextOffset = offset + len(kept)
		out.Note = fmt.Sprintf("There is more: call again with offset %d%s.", out.NextOffset, narrower)
	}
	return out, nil
}

func fitting[T any](rows []T, room int) ([]json.RawMessage, error) {
	kept, used := make([]json.RawMessage, 0, len(rows)), 0
	for _, row := range rows {
		raw, err := shortened(row, min(maxRow, room))
		if err != nil {
			return nil, err
		}
		if used += len(raw) + 1; used > room {
			break
		}
		kept = append(kept, raw)
	}
	return kept, nil
}

func after[T any](rows []T, offset int) []T { return rows[min(offset, len(rows)):] }

func window(offset, limit, usual, most int) (int, int, error) {
	switch {
	case offset < 0:
		return 0, 0, domain.Invalid("offset", "must be 0 or more")
	case limit < 0:
		return 0, 0, domain.Invalid("limit", "must be 1 or more")
	case limit == 0:
		limit = usual
	}
	return offset, min(limit, most), nil
}

func upTo[T any](rows []T, limit int) ([]T, bool) {
	return rows[:min(limit, len(rows))], len(rows) > limit
}

func shortened(v any, most int) (json.RawMessage, error) {
	raw, err := compact(v)
	if err != nil || len(raw) <= most {
		return raw, err
	}
	for _, longest := range []int{1000, 300, 100, 30, 10} {
		if raw, err = compact(clipped(v, longest, longest/10)); err != nil || len(raw) <= most {
			return raw, err
		}
	}
	short := map[string]any{"note": "the rest of this is too long to show here"}
	if row, ok := clipped(v, 30, 1).(map[string]any); ok {
		for _, key := range []string{"id", "type", "title"} {
			if v, ok := row[key]; ok {
				short[key] = v
			}
		}
	}
	return compact(short)
}

func clipped(v any, chars, entries int) any {
	switch v := v.(type) {
	case string:
		return clip(v, chars)
	case []any:
		shown, more := upTo(v, entries)
		out := make([]any, 0, len(shown)+1)
		for _, it := range shown {
			out = append(out, clipped(it, chars, entries))
		}
		if more {
			out = append(out, fmt.Sprintf("… and %d more", len(v)-len(shown)))
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, it := range v {
			out[key] = clipped(it, chars, entries)
		}
		return out
	case nil, bool, json.Number:
		return v
	}
	raw, err := compact(v)
	if err != nil {
		return nil
	}
	var plain any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if dec.Decode(&plain) != nil {
		return nil
	}
	return clipped(plain, chars, entries)
}

func clip(s string, chars int) string {
	total := utf8.RuneCountInString(s)
	if total <= chars+30 {
		return s
	}
	return string([]rune(s)[:chars]) + fmt.Sprintf("… (cut, %d characters in all)", total)
}

func textFrom(text string, offset, room int) (part string, end int) {
	for offset > 0 && offset < len(text) && !utf8.RuneStart(text[offset]) {
		offset--
	}
	rest := text[offset:]
	used := 0
	for i, r := range rest {
		if used += sizeInJSON(r); used > room {
			return rest[:i], offset + i
		}
	}
	return rest, len(text)
}

func sizeInJSON(r rune) int {
	switch {
	case strings.ContainsRune("\"\\\n\r\t\b\f", r):
		return 2
	case r < 0x20, r == '\u2028', r == '\u2029', r == utf8.RuneError:
		return 6
	}
	return utf8.RuneLen(r)
}

func lengthInJSON(text string) int {
	n := 0
	for _, r := range text {
		n += sizeInJSON(r)
	}
	return n
}
