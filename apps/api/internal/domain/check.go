package domain

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	instantLayout = "2006-01-02T15:04:05Z"
	westernmost   = 12 * time.Hour
)

var timeOfDay = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

func sortedKeys(m map[string]any) []string { return slices.Sorted(maps.Keys(m)) }

func (f Field) check(v any) (any, error) {
	field := "properties." + f.Key
	s, isText := v.(string)
	switch f.Kind {
	case KindText:
		if !isText {
			return nil, Invalid(field, "expected a string")
		}
		return s, nil
	case KindNumber, KindInteger:
		n, ok := toFloat(v)
		if !ok {
			return nil, Invalid(field, "expected a number")
		}
		if f.Kind == KindInteger && n != math.Trunc(n) {
			return nil, Invalid(field, "expected a whole number")
		}
		low, high := f.Min != nil && n < *f.Min, f.Max != nil && n > *f.Max
		switch {
		case f.Min != nil && f.Max != nil && (low || high):
			return nil, Invalid(field, "must be between %v and %v", *f.Min, *f.Max)
		case low:
			return nil, Invalid(field, "must be at least %v", *f.Min)
		case high:
			return nil, Invalid(field, "must be at most %v", *f.Max)
		}
		return n, nil
	case KindBool:
		b, ok := v.(bool)
		if !ok {
			return nil, Invalid(field, "expected true or false")
		}
		return b, nil
	case KindDate:
		if !isText {
			return nil, Invalid(field, "expected a date string YYYY-MM-DD")
		}
		d, err := time.Parse(time.DateOnly, s)
		if err != nil {
			return nil, Invalid(field, "expected a date string YYYY-MM-DD, got %q", s)
		}
		return d.Format(time.DateOnly), nil
	case KindTime:
		if !timeOfDay.MatchString(s) {
			return nil, Invalid(field, "expected HH:MM (24h), got %q", fmt.Sprint(v))
		}
		return s, nil
	case KindInstant:
		if !isText {
			return nil, Invalid(field, "expected an RFC 3339 timestamp")
		}
		ts, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return nil, Invalid(field, "expected an RFC 3339 timestamp, got %q", s)
		}
		return ts.UTC().Truncate(time.Second).Format(instantLayout), nil
	case KindEnum:
		if f.Type == reflect.TypeFor[Status]() {
			s = string(Status(s).canonical())
		}
		if !slices.Contains(f.Options, s) {
			return nil, Invalid(field, "expected one of: %s", strings.Join(f.Options, ", "))
		}
		return s, nil
	case KindRef:
		if !isText {
			return nil, Invalid(field, "expected the id of: %s", strings.Join(Texts(f.Targets), ", "))
		}
		id, err := uuid.Parse(BareID(s))
		if err != nil {
			return nil, Invalid(field, "expected the id of: %s, got %q", strings.Join(Texts(f.Targets), ", "), s)
		}
		return id.String(), nil
	}
	return nil, fmt.Errorf("field %s: unhandled kind %s", f.Key, f.Kind)
}

func (f Field) learned(v any) (any, bool) {
	s, isText := v.(string)
	switch f.Kind {
	case KindText, KindEnum:
		return v, isText
	case KindBool:
		_, ok := v.(bool)
		return v, ok
	case KindNumber, KindInteger:
		_, ok := toFloat(v)
		return v, ok
	case KindDate:
		_, err := time.Parse(time.DateOnly, s[:min(len(s), len(time.DateOnly))])
		return v, isText && (s == "" || err == nil)
	case KindMoment:
		at, err := time.Parse(time.RFC3339, s)
		return Timestamp(at), err == nil
	}
	text, err := json.Marshal(v)
	return v, err == nil && json.Unmarshal(text, reflect.New(f.Type).Interface()) == nil
}

func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	}
	return 0, false
}

func (d Date) Time() (time.Time, error) { return time.Parse(time.DateOnly, string(d)) }

func (i Instant) Time() (time.Time, error) { return time.Parse(time.RFC3339, string(i)) }

func (m Moment) Time() (time.Time, error) { return time.Parse(time.RFC3339, string(m)) }

func (e *EventProperties) settle() error {
	if e.AllDay {
		e.Start, e.End = "", ""
		if e.StartDate == "" {
			return Invalid("properties.start_date", "required for all-day events")
		}
		if e.EndDate == "" {
			e.EndDate = e.StartDate
		}
		if e.EndDate < e.StartDate {
			return Invalid("properties.end_date", "must not be before start_date")
		}
	} else {
		e.StartDate, e.EndDate = "", ""
		if e.Start == "" {
			return Invalid("properties.start", "required for timed events (or set all_day with start_date)")
		}
		start, err := e.Start.Time()
		if err != nil {
			return Invalid("properties.start", "expected an RFC 3339 timestamp, got %q", e.Start)
		}
		if e.End == "" {
			e.End = Instant(start.Add(time.Hour).Format(instantLayout))
		}
		if e.End < e.Start {
			return Invalid("properties.end", "must not be before start")
		}
	}
	first := e.StartDate
	if start, err := e.Start.Time(); err == nil {
		first = Date(start.Add(-westernmost).Format(time.DateOnly))
	}
	return settleRepeat(e.Repeat, &e.RepeatEvery, &e.RepeatUntil, first, "the first occurrence")
}

func (t *TaskProperties) settle() error {
	if t.DueTime != "" && t.DueDate == "" {
		return Invalid("properties.due_time", "needs a due_date")
	}
	t.TimeZone = strings.TrimSpace(t.TimeZone)
	if _, err := time.LoadLocation(t.TimeZone); err != nil {
		return Invalid("properties.time_zone", "unknown time zone %q", t.TimeZone)
	}
	if !t.Done {
		t.CompletedAt = ""
	}
	if t.Repeat != "" && t.DueDate == "" {
		return Invalid("properties.repeat", "a repeating task needs a due_date")
	}
	return settleRepeat(t.Repeat, &t.RepeatEvery, &t.RepeatUntil, t.DueDate, "due_date")
}

func settleRepeat(repeat Repeat, every *int, until *Date, first Date, called string) error {
	if repeat == "" {
		*every, *until = 0, ""
		return nil
	}
	*every = max(1, *every)
	if *until != "" && *until < first {
		return Invalid("properties.repeat_until", "must not be before %s", called)
	}
	return nil
}

func (s *SeriesProperties) settle() error {
	if s.Kind == "" {
		return Invalid("properties.kind", "series kind is required (%s)", strings.Join(s.Kind.Values(), ", "))
	}
	return nil
}
