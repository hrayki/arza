package domain

import (
	"math"
	"strings"
	"time"

	"github.com/hrayki/arza/apps/api/internal/exercise"
)

var workoutType = &EntityType{
	Name:  "workout",
	Label: "Workout",
	Description: "A training session: the sets the user did, at the gym or anywhere. Log one with log_workout. " +
		"sets lists every set in order, with its exercise, weight in kilograms and reps (or seconds and distance for holds and cardio); " +
		"set_count and volume (kilograms lifted, warm-ups left out) are added up from them. A workout with started_at and no ended_at is still going. " +
		"The body holds the user's notes.",
	HasBody:     true,
	ParentTypes: []string{},
	Fields: []Field{
		{Key: "date", Label: "Day", Kind: KindDate, Description: "The day of the workout, YYYY-MM-DD, in the user's time zone."},
		{Key: "started_at", Label: "Started", Kind: KindInstant, Description: "When it started, when known."},
		{Key: "ended_at", Label: "Ended", Kind: KindInstant, Description: "When it ended; empty while it is still going."},
		{Key: "duration_minutes", Label: "Duration", Kind: KindInteger, Min: ptr(0), Description: "How long it took in minutes (from started_at and ended_at when both are set)."},
		{Key: "routine", Label: "Routine", Kind: KindRef, Targets: []string{"routine"}, Description: "Id of the routine it followed, if any."},
		{Key: "sets", Label: "Sets", Kind: KindList, Columns: SetColumns, Description: "Every set, in the order done."},
		{Key: "set_count", Label: "Sets done", Kind: KindInteger, Min: ptr(0), Description: "How many sets were done, warm-ups left out."},
		{Key: "volume", Label: "Volume", Kind: KindNumber, Min: ptr(0), Description: "Kilograms lifted in all (weight × reps), warm-ups left out."},
	},
	normalize: normalizeWorkout,
}

var routineType = &EntityType{
	Name:  "routine",
	Label: "Routine",
	Description: "A workout plan the user repeats, e.g. 'Push day' or 'Full body A': its exercises in order, with how many sets, the reps aimed for, " +
		"a weight and the rest between sets. Starting it in gym mode fills a workout with its sets. The body holds notes on it.",
	HasBody:     true,
	ParentTypes: []string{},
	Fields: []Field{
		{Key: "exercises", Label: "Exercises", Kind: KindList, Columns: RoutineColumns, Description: "Each exercise, in order."},
		{Key: "times_done", Label: "Times done", Kind: KindInteger, Min: ptr(0), Description: "How often the user has done it."},
		{Key: "last_done", Label: "Last done", Kind: KindDate, Description: "When the user last did it, YYYY-MM-DD."},
		{Key: "days", Label: "Days", Kind: KindText, Description: "The weekdays the user does it on, e.g. 'mon,thu'; empty when it has no set days."},
	},
	normalize: normalizeRoutine,
}

var SetColumns = []Field{
	{Key: "exercise", Label: "Exercise", Kind: KindText, Description: "The exercise's name, e.g. 'Bench press'."},
	{Key: "exercise_id", Label: "Exercise id", Kind: KindText, Description: "Its id in Arza's exercise list (ex:…); set from the name when it matches one."},
	{Key: "weight", Label: "Weight", Kind: KindNumber, Min: ptr(0), Description: "Kilograms: the load, or the weight added to a bodyweight exercise."},
	{Key: "reps", Label: "Reps", Kind: KindInteger, Min: ptr(0), Description: "Repetitions."},
	{Key: "seconds", Label: "Time", Kind: KindInteger, Min: ptr(0), Description: "Seconds, for a hold or cardio."},
	{Key: "distance", Label: "Distance", Kind: KindNumber, Min: ptr(0), Description: "Kilometers, for cardio."},
	{Key: "rpe", Label: "RPE", Kind: KindNumber, Min: ptr(1), Max: ptr(10), Description: "How hard it was, 1 to 10 (10: nothing left)."},
	{Key: "warmup", Label: "Warm-up", Kind: KindBool, Description: "Whether it was a warm-up set."},
	{Key: "done", Label: "Done", Kind: KindBool, Description: "False for a set planned but not done yet (gym mode); done when left out."},
}

var RoutineColumns = []Field{
	{Key: "exercise", Label: "Exercise", Kind: KindText, Description: "The exercise's name, e.g. 'Squat'."},
	{Key: "exercise_id", Label: "Exercise id", Kind: KindText, Description: "Its id in Arza's exercise list (ex:…); set from the name when it matches one."},
	{Key: "sets", Label: "Sets", Kind: KindInteger, Min: ptr(1), Description: "How many working sets."},
	{Key: "reps", Label: "Reps", Kind: KindText, Description: "Reps aimed for, e.g. '5' or '8-12'."},
	{Key: "weight", Label: "Weight", Kind: KindNumber, Min: ptr(0), Description: "Kilograms to start with, when set."},
	{Key: "seconds", Label: "Time", Kind: KindInteger, Min: ptr(0), Description: "Seconds, for a hold or cardio."},
	{Key: "rest_seconds", Label: "Rest", Kind: KindInteger, Min: ptr(0), Description: "Rest between sets in seconds."},
	{Key: "notes", Label: "Notes", Kind: KindText, Description: "e.g. 'pause at the bottom'."},
}

// matchExercises fills each row's exercise_id from its name when the name matches Arza's list, and keeps the
// list's name for it.
func matchExercises(rows []any) {
	for _, r := range rows {
		row := r.(map[string]any)
		id, _ := row["exercise_id"].(string)
		name, _ := row["exercise"].(string)
		if id != "" {
			if e, ok := exercise.Get(id); ok && strings.TrimSpace(name) == "" {
				row["exercise"] = e.Name
			}
			continue
		}
		if e, ok := exercise.Match(name); ok {
			row["exercise_id"] = e.ID
			row["exercise"] = e.Name
		}
	}
}

func normalizeWorkout(p map[string]any) error {
	rows, _ := p["sets"].([]any)
	matchExercises(rows)
	count, volume := 0, 0.0
	for _, r := range rows {
		row := r.(map[string]any)
		if row["warmup"] == true || row["done"] == false {
			continue
		}
		count++
		w, _ := row["weight"].(float64)
		reps, _ := row["reps"].(int64)
		if f, ok := row["reps"].(float64); ok {
			reps = int64(f)
		}
		volume += w * float64(reps)
	}
	if len(rows) > 0 {
		p["set_count"] = float64(count)
		p["volume"] = math.Round(volume)
	}
	start, _ := p["started_at"].(string)
	end, _ := p["ended_at"].(string)
	if start != "" && end != "" {
		s, err1 := time.Parse(instantLayout, start)
		e, err2 := time.Parse(instantLayout, end)
		if err1 == nil && err2 == nil && e.After(s) {
			p["duration_minutes"] = math.Round(e.Sub(s).Minutes())
		}
	}
	return nil
}

func normalizeRoutine(p map[string]any) error {
	rows, _ := p["exercises"].([]any)
	matchExercises(rows)
	if v, ok := p["days"].(string); ok {
		days, err := RoutineDays(v)
		if err != nil {
			return err
		}
		p["days"] = strings.Join(days, ",")
	}
	return nil
}

// RoutineDays reads weekdays written as 'mon,thu' or 'Monday and Thursday', in week order.
func RoutineDays(v string) ([]string, error) {
	have := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(v), func(r rune) bool { return r == ',' || r == ' ' || r == '/' || r == ';' }) {
		if w == "and" || w == "" {
			continue
		}
		ok := false
		for _, d := range Weekdays {
			if strings.HasPrefix(w, d) {
				have[d], ok = true, true
			}
		}
		if !ok {
			return nil, Invalid("properties.days", "%q isn't a weekday (use mon, tue, wed, thu, fri, sat, sun)", w)
		}
	}
	out := []string{}
	for _, d := range Weekdays {
		if have[d] {
			out = append(out, d)
		}
	}
	return out, nil
}

var activityType = &EntityType{
	Name:  "activity",
	Label: "Activity",
	Description: "Exercise that isn't sets at the gym: a run, a ride, a swim, a hike, a match, a class. Log one with log_activity. " +
		"kind says what it was; kcal is the energy it burned, worked out from the user's weight when not given. The body holds the user's notes.",
	HasBody:     true,
	ParentTypes: []string{},
	Fields: []Field{
		{Key: "kind", Label: "Activity", Kind: KindText, Description: "What it was, e.g. 'running', 'cycling', 'football', 'yoga'."},
		{Key: "date", Label: "Day", Kind: KindDate, Description: "The day, YYYY-MM-DD, in the user's time zone."},
		{Key: "started_at", Label: "Started", Kind: KindInstant, Description: "When it started, when known."},
		{Key: "duration_minutes", Label: "Duration", Kind: KindInteger, Min: ptr(0), Description: "How long it took in minutes."},
		{Key: "distance", Label: "Distance", Kind: KindNumber, Min: ptr(0), Description: "Kilometers, when it covered a distance."},
		{Key: "kcal", Label: "Calories burned", Kind: KindNumber, Min: ptr(0), Description: "Energy burned in kcal."},
		{Key: "intensity", Label: "Intensity", Kind: KindEnum, Options: []string{"light", "moderate", "hard"}, Description: "How hard it was."},
		{Key: "avg_heart_rate", Label: "Average heart rate", Kind: KindInteger, Min: ptr(0), Description: "Beats per minute, when known."},
		{Key: "source", Label: "Source", Kind: KindText, Description: "Where it came from when not logged by hand, e.g. 'Health Connect'."},
		{Key: "external_id", Label: "Source id", Kind: KindText, Description: "Its id where it came from, so it isn't imported twice."},
	},
}

var healthDayType = &EntityType{
	Name:  "health_day",
	Label: "Daily health",
	Description: "A day's numbers from the user's phone or watch (through Health Connect): steps, sleep the night before, resting heart rate and active calories. " +
		"Kept up to date by the app; one entry a day.",
	HasBody:     false,
	ParentTypes: []string{},
	Fields: []Field{
		{Key: "date", Label: "Day", Kind: KindDate, Description: "The day, YYYY-MM-DD; sleep is the night that ended that morning."},
		{Key: "steps", Label: "Steps", Kind: KindInteger, Min: ptr(0), Description: "Steps that day."},
		{Key: "sleep_minutes", Label: "Sleep", Kind: KindInteger, Min: ptr(0), Description: "Minutes asleep the night before."},
		{Key: "sleep_start", Label: "Fell asleep", Kind: KindInstant, Description: "When that sleep started."},
		{Key: "sleep_end", Label: "Woke up", Kind: KindInstant, Description: "When it ended."},
		{Key: "resting_heart_rate", Label: "Resting heart rate", Kind: KindInteger, Min: ptr(0), Description: "Beats per minute at rest."},
		{Key: "active_kcal", Label: "Active calories", Kind: KindNumber, Min: ptr(0), Description: "Calories burned moving, as the phone or watch counted them."},
		{Key: "source", Label: "Source", Kind: KindText, Description: "Where the numbers came from, e.g. 'Health Connect'."},
	},
}

var measurementType = &EntityType{
	Name:  "measurement",
	Label: "Measurement",
	Description: "A body measurement on a day: weight, body fat, waist, resting heart rate. Log one with log_measurement. " +
		"Weight feeds the calorie estimates and the suggested calorie target.",
	HasBody:     true,
	ParentTypes: []string{},
	Fields: []Field{
		{Key: "date", Label: "Day", Kind: KindDate, Description: "The day it was measured, YYYY-MM-DD, in the user's time zone."},
		{Key: "measured_at", Label: "Time", Kind: KindInstant, Description: "When it was measured, when known."},
		{Key: "weight", Label: "Weight", Kind: KindNumber, Min: ptr(0), Description: "Body weight in kilograms."},
		{Key: "body_fat", Label: "Body fat", Kind: KindNumber, Min: ptr(0), Max: ptr(100), Description: "Body fat in percent."},
		{Key: "waist", Label: "Waist", Kind: KindNumber, Min: ptr(0), Description: "Waist in centimeters."},
		{Key: "resting_heart_rate", Label: "Resting heart rate", Kind: KindInteger, Min: ptr(0), Description: "Beats per minute at rest."},
		{Key: "source", Label: "Source", Kind: KindText, Description: "Where it came from when not logged by hand, e.g. 'Health Connect'."},
	},
}
