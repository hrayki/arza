package domain

import "time"

const timestampLayout = "2006-01-02T15:04:05.000000000Z"

func SameClock(t time.Time, zone *time.Location) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), zone)
}

func Timestamp(t time.Time) string {
	return t.UTC().Format(timestampLayout)
}
