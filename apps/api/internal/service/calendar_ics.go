package service

import (
	"cmp"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

const (
	icsInstant     = "20060102T150405Z"
	icsLocal       = "20060102T150405"
	icsDate        = "20060102"
	icsLine        = 75
	zoneYearsAhead = 10
)

type icsWriter struct {
	w   io.Writer
	err error
}

func (c *icsWriter) line(format string, args ...any) {
	text := fmt.Sprintf(format, args...)
	for limit := icsLine; c.err == nil && len(text) > limit; limit = icsLine - 1 {
		cut := limit
		for !utf8.RuneStart(text[cut]) {
			cut--
		}
		_, c.err = io.WriteString(c.w, text[:cut]+"\r\n ")
		text = text[cut:]
	}
	if c.err == nil {
		_, c.err = io.WriteString(c.w, text+"\r\n")
	}
}

func (c *icsWriter) begin(what string, lines ...string) {
	c.line("BEGIN:%s", what)
	for _, l := range lines {
		c.line("%s", l)
	}
}

func (c *icsWriter) end(what string) { c.line("END:%s", what) }

func icsOffset(seconds int) string {
	sign := '+'
	if seconds < 0 {
		sign, seconds = '-', -seconds
	}
	return fmt.Sprintf("%c%02d%02d", sign, seconds/3600, seconds/60%60)
}

func (c *icsWriter) zone(zone *time.Location, from, to time.Time) {
	if zone == time.UTC {
		return
	}
	c.begin("VTIMEZONE", "TZID:"+zone.String())
	for at := from.In(zone); ; {
		name, offset := at.Zone()
		start, end := at.ZoneBounds()
		before := offset
		if start.IsZero() {
			start = time.Date(1970, 1, 1, 0, 0, 0, 0, zone)
		} else {
			_, before = start.Add(-time.Second).In(zone).Zone()
		}
		kind := "STANDARD"
		if at.IsDST() {
			kind = "DAYLIGHT"
		}
		onset := start.UTC().Add(time.Duration(before) * time.Second)
		c.begin(kind, "DTSTART:"+onset.Format(icsLocal), "TZOFFSETFROM:"+icsOffset(before), "TZOFFSETTO:"+icsOffset(offset), "TZNAME:"+name)
		c.end(kind)
		if end.IsZero() || end.After(to) {
			break
		}
		at = end.In(zone)
	}
	c.end("VTIMEZONE")
}

func (c *icsWriter) moment(field string, at time.Time, zone *time.Location, repeats bool) {
	if repeats && zone != time.UTC {
		c.line("%s;TZID=%s:%s", field, zone, at.In(zone).Format(icsLocal))
		return
	}
	c.line("%s:%s", field, at.UTC().Format(icsInstant))
}

func (c *icsWriter) event(e domain.Entity, zone *time.Location) error {
	ev := domain.Read[domain.EventProperties](e.Properties)
	rule := icsRule(ev.Repeat, ev.RepeatEvery)
	c.begin("VEVENT")
	c.about(e)
	if ev.AllDay {
		if first, err := ev.StartDate.Time(); err == nil {
			last, err := ev.EndDate.Time()
			if err != nil || last.Before(first) {
				last = first
			}
			c.line("DTSTART;VALUE=DATE:%s", first.Format(icsDate))
			c.line("DTEND;VALUE=DATE:%s", last.AddDate(0, 0, 1).Format(icsDate))
		}
		c.rule(rule, ev.RepeatUntil, nil)
	} else {
		if at, err := ev.Start.Time(); err == nil {
			c.moment("DTSTART", at, zone, rule != "")
		}
		if at, err := ev.End.Time(); err == nil {
			c.moment("DTEND", at, zone, rule != "")
		}
		c.rule(rule, ev.RepeatUntil, zone)
	}
	if ev.Location != "" {
		c.line("LOCATION:%s", escapeICS(ev.Location))
	}
	if ev.RemindMinutesBefore != nil {
		c.alarm(e.Title, ev.AllDay, *ev.RemindMinutesBefore)
	}
	c.end("VEVENT")
	return c.err
}

func (c *icsWriter) alarm(title string, allDay bool, minutes int) {
	from := -minutes
	if allDay {
		from += allDayStartsAt * 60
	}
	c.begin("VALARM", "ACTION:DISPLAY")
	c.line("DESCRIPTION:%s", escapeICS(cmp.Or(title, "Reminder")))
	c.line("TRIGGER:%s", icsDuration(from))
	c.end("VALARM")
}

func icsDuration(minutes int) string {
	sign := ""
	if minutes < 0 {
		sign, minutes = "-", -minutes
	}
	switch hours, rest := minutes/60, minutes%60; {
	case hours == 0:
		return fmt.Sprintf("%sPT%dM", sign, rest)
	case rest == 0:
		return fmt.Sprintf("%sPT%dH", sign, hours)
	default:
		return fmt.Sprintf("%sPT%dH%dM", sign, hours, rest)
	}
}

func (c *icsWriter) task(e domain.Entity, owners *time.Location) error {
	task := domain.Read[domain.TaskProperties](e.Properties)
	rule := icsRule(task.Repeat, task.RepeatEvery)
	c.begin("VTODO")
	c.about(e)
	if task.Done {
		c.line("STATUS:COMPLETED")
		if at, err := task.CompletedAt.Time(); err == nil {
			c.line("COMPLETED:%s", at.UTC().Format(icsInstant))
		}
	} else {
		c.line("STATUS:NEEDS-ACTION")
	}
	if at, ok := dueAt(task, owners); ok {
		zone := taskZone(task, owners)
		if rule != "" {
			c.moment("DTSTART", at, zone, true)
		}
		c.moment("DUE", at, zone, rule != "")
		c.rule(rule, task.RepeatUntil, zone)
	} else if due, err := task.DueDate.Time(); err == nil {
		if rule != "" {
			c.line("DTSTART;VALUE=DATE:%s", due.Format(icsDate))
		}
		c.line("DUE;VALUE=DATE:%s", due.Format(icsDate))
		c.rule(rule, task.RepeatUntil, nil)
	}
	if rank := map[domain.Priority]int{domain.PriorityHigh: 1, domain.PriorityMedium: 5, domain.PriorityLow: 9}[task.Priority]; rank > 0 {
		c.line("PRIORITY:%d", rank)
	}
	c.end("VTODO")
	return c.err
}

func (c *icsWriter) about(e domain.Entity) {
	c.line("UID:%s@arza", e.ID)
	c.line("DTSTAMP:%s", e.UpdatedAt.UTC().Format(icsInstant))
	c.line("SUMMARY:%s", escapeICS(e.Title))
	if e.Body != nil && strings.TrimSpace(*e.Body) != "" {
		c.line("DESCRIPTION:%s", escapeICS(*e.Body))
	}
}

func icsRule(repeat domain.Repeat, every int) string {
	if repeat == "" {
		return ""
	}
	rule := "FREQ=" + strings.ToUpper(string(repeat))
	if every > 1 {
		rule += fmt.Sprintf(";INTERVAL=%d", every)
	}
	return rule
}

func (c *icsWriter) rule(rule string, until domain.Date, zone *time.Location) {
	if rule == "" {
		return
	}
	if last, err := until.Time(); err == nil {
		if zone == nil {
			rule += ";UNTIL=" + last.Format(icsDate)
		} else {
			endOfDay := time.Date(last.Year(), last.Month(), last.Day(), 23, 59, 59, 0, zone)
			rule += ";UNTIL=" + endOfDay.UTC().Format(icsInstant)
		}
	}
	c.line("RRULE:%s", rule)
}

func escapeICS(s string) string {
	return strings.NewReplacer("\\", "\\\\", ";", "\\;", ",", "\\,", "\r\n", "\\n", "\n", "\\n").Replace(s)
}
