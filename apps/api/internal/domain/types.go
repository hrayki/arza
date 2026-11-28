package domain

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

type FieldKind string

const (
	KindText    FieldKind = "text"
	KindNumber  FieldKind = "number"
	KindInteger FieldKind = "integer"
	KindBool    FieldKind = "boolean"
	KindDate    FieldKind = "date"
	KindInstant FieldKind = "instant"
	KindEnum    FieldKind = "enum"
	KindRef     FieldKind = "ref"
	KindList    FieldKind = "list"
)

const MaxListRows = 100

type Field struct {
	Key         string    `json:"key"`
	Label       string    `json:"label"`
	Kind        FieldKind `json:"kind"`
	Description string    `json:"description"`
	Options     []string  `json:"options,omitempty"`
	Targets     []string  `json:"targets,omitempty"`
	Min         *float64  `json:"min,omitempty"`
	Max         *float64  `json:"max,omitempty"`
	Columns     []Field   `json:"columns,omitempty"`
}

type EntityType struct {
	Name        string   `json:"name"`
	Label       string   `json:"label"`
	Description string   `json:"description"`
	HasBody     bool     `json:"has_body"`
	ParentTypes []string `json:"parent_types"`
	Fields      []Field  `json:"fields"`
	Managed     bool     `json:"managed,omitempty"`
	normalize   func(props map[string]any) error
}

func (t *EntityType) Field(key string) (Field, bool) {
	for _, f := range t.Fields {
		if f.Key == key {
			return f, true
		}
	}
	return Field{}, false
}

func (t *EntityType) fieldKeys() []string {
	keys := make([]string, len(t.Fields))
	for i, f := range t.Fields {
		keys[i] = f.Key
	}
	return keys
}

var MediaStatusOptions = []string{"want", "in_progress", "done", "dropped"}

var mediaStatusField = Field{
	Key: "status", Label: "Status", Kind: KindEnum, Options: MediaStatusOptions,
	Description: "Where you are with it: want, in_progress, done, or dropped.",
}

var registry = []*EntityType{
	{
		Name:        "folder",
		Label:       "Folder",
		Description: "A folder for notes and other folders.",
		ParentTypes: []string{"folder"},
		Fields:      []Field{},
	},
	{
		Name:        "note",
		Label:       "Note",
		Description: "Free-form markdown note. Link to any item with [Title](arza:<id>). Supports KaTeX math.",
		HasBody:     true,
		ParentTypes: []string{"folder"},
		Fields: []Field{
			{Key: "pinned", Label: "Pinned", Kind: KindBool, Description: "Pin this note to the top (e.g. a context note)."},
		},
	},
	{
		Name:        "event",
		Label:       "Calendar event",
		Description: "Something on the calendar. Timed events use start/end; all-day events set all_day=true and start_date/end_date. Set cost/currency and subscription=true for recurring bills.",
		HasBody:     true,
		ParentTypes: []string{},
		Fields: []Field{
			{Key: "start", Label: "Start", Kind: KindInstant, Description: "Start time, RFC 3339 with offset."},
			{Key: "end", Label: "End", Kind: KindInstant, Description: "End time. Defaults to one hour after start."},
			{Key: "all_day", Label: "All day", Kind: KindBool, Description: "True for all-day events."},
			{Key: "start_date", Label: "Start date", Kind: KindDate, Description: "First day of an all-day event, YYYY-MM-DD."},
			{Key: "end_date", Label: "End date", Kind: KindDate, Description: "Last day (inclusive) of an all-day event."},
			{Key: "location", Label: "Location", Kind: KindText, Description: "Where it happens."},
			{Key: "repeat", Label: "Repeat", Kind: KindEnum, Options: RepeatOptions, Description: "daily, weekly, monthly, or yearly."},
			{Key: "repeat_every", Label: "Repeat every", Kind: KindInteger, Description: "Interval for repeat. Defaults to 1."},
			{Key: "repeat_until", Label: "Repeat until", Kind: KindDate, Description: "Last occurrence date (inclusive)."},
			{Key: "cost", Label: "Cost", Kind: KindNumber, Min: ptr(0), Description: "Cost per occurrence."},
			{Key: "currency", Label: "Currency", Kind: KindText, Description: "ISO 4217 currency code."},
			{Key: "subscription", Label: "Subscription", Kind: KindBool, Description: "True for a recurring bill or subscription."},
		},
		normalize: normalizeEvent,
	},
	{
		Name:        "task",
		Label:       "Task",
		Description: "A to-do or reminder, with optional due_date, due_time (triggers reminder notification), priority, repeat, and subtasks.",
		HasBody:     true,
		ParentTypes: []string{"task"},
		Fields: []Field{
			{Key: "done", Label: "Done", Kind: KindBool, Description: "True once completed."},
			{Key: "completed_at", Label: "Completed at", Kind: KindInstant, Description: "When it was completed."},
			{Key: "due_date", Label: "Due date", Kind: KindDate, Description: "Due date YYYY-MM-DD. Omit for someday."},
			{Key: "due_time", Label: "Due time", Kind: KindText, Description: "Local time HH:MM (24h) on due_date; triggers a reminder."},
			{Key: "priority", Label: "Priority", Kind: KindEnum, Options: []string{"low", "medium", "high"}, Description: "Priority level."},
			{Key: "repeat", Label: "Repeat", Kind: KindEnum, Options: RepeatOptions, Description: "daily, weekly, monthly, or yearly."},
			{Key: "repeat_every", Label: "Repeat every", Kind: KindInteger, Description: "Interval for repeat. Defaults to 1."},
			{Key: "repeat_until", Label: "Repeat until", Kind: KindDate, Description: "Last date it may recur on."},
			{Key: "time_zone", Label: "Time zone", Kind: KindText, Description: "IANA time zone for due_date and due_time."},
		},
		normalize: normalizeTask,
	},
	{
		Name:        "file",
		Label:       "File",
		Description: "An uploaded file: document, photo, audio, video, or archive. Created by uploading.",
		HasBody:     true,
		ParentTypes: []string{"file_folder"},
		Fields:      []Field{},
		Managed:     true,
	},
	{
		Name:        "file_folder",
		Label:       "Files folder",
		Description: "A folder in Files. Music and Photos are built-in folders.",
		ParentTypes: []string{"file_folder"},
		Fields:      []Field{},
	},
	{
		Name:        "movie",
		Label:       "Movie",
		Description: "A film in your library.",
		HasBody:     true,
		ParentTypes: []string{},
		Fields:      []Field{mediaStatusField},
	},
	{
		Name:        "show",
		Label:       "TV show",
		Description: "A TV series with child episodes tracking progress.",
		HasBody:     true,
		ParentTypes: []string{},
		Fields:      []Field{mediaStatusField},
	},
	{
		Name:        "book",
		Label:       "Book",
		Description: "A book in your library.",
		HasBody:     true,
		ParentTypes: []string{},
		Fields: []Field{
			mediaStatusField,
			{Key: "current_page", Label: "Current page", Kind: KindInteger, Min: ptr(0), Description: "Current reading page."},
			{Key: "edition_id", Label: "Edition", Kind: KindText, Description: "Open Library edition id."},
		},
	},
	{
		Name:        "game",
		Label:       "Game",
		Description: "A video game in your library. Link mod archives or notes to it.",
		HasBody:     true,
		ParentTypes: []string{},
		Fields: []Field{
			mediaStatusField,
			{Key: "platform", Label: "Platform", Kind: KindText, Description: "Platform you play it on (e.g. PC, Switch)."},
		},
	},
	{
		Name:        "podcast",
		Label:       "Podcast",
		Description: "A podcast show with child episodes tracking progress.",
		HasBody:     true,
		ParentTypes: []string{},
		Fields:      []Field{mediaStatusField},
	},
	{
		Name:        "article",
		Label:       "Article",
		Description: "A saved web article or essay.",
		HasBody:     true,
		ParentTypes: []string{},
		Fields:      []Field{mediaStatusField},
	},
	{
		Name:        "episode",
		Label:       "Episode",
		Description: "An episode of a TV show or podcast.",
		HasBody:     true,
		ParentTypes: []string{"show", "podcast"},
		Fields: []Field{
			{Key: "season", Label: "Season", Kind: KindInteger, Min: ptr(0), Description: "Season number; 0 for specials."},
			{Key: "number", Label: "Episode", Kind: KindInteger, Min: ptr(0), Description: "Episode number."},
			{Key: "done", Label: "Done", Kind: KindBool, Description: "True once watched or listened."},
		},
	},
	{
		Name:        "album",
		Label:       "Album",
		Description: "An album in your music library.",
		HasBody:     true,
		ParentTypes: []string{},
		Managed:     true,
		Fields: []Field{
			{Key: "artist", Label: "Artist", Kind: KindRef, Targets: []string{"artist"}, Description: "Id of the album's artist."},
		},
	},
	{
		Name:        "track",
		Label:       "Track",
		Description: "An audio track in your Music folder.",
		HasBody:     true,
		ParentTypes: []string{},
		Managed:     true,
		Fields: []Field{
			{Key: "artist", Label: "Artist", Kind: KindRef, Targets: []string{"artist"}, Description: "Track artist id."},
			{Key: "album", Label: "Album", Kind: KindRef, Targets: []string{"album"}, Description: "Track album id."},
			{Key: "track_number", Label: "Track", Kind: KindInteger, Min: ptr(0), Description: "Track number."},
			{Key: "disc_number", Label: "Disc", Kind: KindInteger, Min: ptr(0), Description: "Disc number."},
			{Key: "duration", Label: "Length", Kind: KindNumber, Min: ptr(0), Description: "Length in seconds."},
			{Key: "year", Label: "Year", Kind: KindInteger, Description: "Release year."},
			{Key: "genre", Label: "Genre", Kind: KindText, Description: "Genre."},
			{Key: "file", Label: "File", Kind: KindRef, Targets: []string{"file"}, Description: "Audio file entity id."},
		},
	},
	{
		Name:        "artist",
		Label:       "Artist",
		Description: "A musician or band in your music library.",
		HasBody:     true,
		ParentTypes: []string{},
		Fields:      []Field{},
	},
	{
		Name:        "playlist",
		Label:       "Playlist",
		Description: "An ordered playlist of tracks.",
		HasBody:     true,
		ParentTypes: []string{},
		Fields:      []Field{},
	},
	{
		Name:        "recipe",
		Label:       "Recipe",
		Description: "A recipe with ingredients, steps, and per-serving nutrients.",
		HasBody:     true,
		ParentTypes: []string{},
		Fields: append([]Field{
			{Key: "status", Label: "Status", Kind: KindEnum, Options: []string{"want_to_try", "made"}, Description: "Whether you have cooked it."},
			{Key: "servings", Label: "Servings", Kind: KindText, Description: "How much it makes."},
			{Key: "prep_minutes", Label: "Prep time", Kind: KindInteger, Min: ptr(0), Description: "Preparation time in minutes."},
			{Key: "cook_minutes", Label: "Cook time", Kind: KindInteger, Min: ptr(0), Description: "Cooking time in minutes."},
			{Key: "total_minutes", Label: "Total time", Kind: KindInteger, Min: ptr(0), Description: "Total time in minutes."},
			{Key: "cuisine", Label: "Cuisine", Kind: KindText, Description: "Cuisine."},
			{Key: "course", Label: "Course", Kind: KindText, Description: "Course."},
			{Key: "source_url", Label: "Source", Kind: KindText, Description: "Source URL."},
			{Key: "image", Label: "Photo", Kind: KindText, Description: "Photo URL."},
			{Key: "times_made", Label: "Times made", Kind: KindInteger, Min: ptr(0), Description: "Times cooked."},
			{Key: "last_made", Label: "Last made", Kind: KindDate, Description: "Last cooked date."},
			{Key: "ingredients", Label: "Ingredients", Kind: KindList, Columns: FoodItemColumns, Description: "Matched ingredients."},
			{Key: "servings_count", Label: "Makes", Kind: KindNumber, Min: ptr(0), Description: "Number of servings."},
			{Key: "cooked_grams", Label: "Cooked weight", Kind: KindNumber, Min: ptr(0), Description: "Total cooked grams."},
		}, nutrientFields("Per serving")...),
		normalize: normalizeRecipe,
	},
	{
		Name:        "meal",
		Label:       "Meal",
		Description: "A logged meal, snack, or drink with calculated nutrients.",
		HasBody:     true,
		ParentTypes: []string{},
		Fields: append([]Field{
			{Key: "date", Label: "Day", Kind: KindDate, Description: "Day eaten, YYYY-MM-DD."},
			{Key: "meal", Label: "Meal", Kind: KindEnum, Options: MealOptions, Description: "breakfast, lunch, dinner, or snack."},
			{Key: "eaten_at", Label: "Time", Kind: KindInstant, Description: "When it was eaten."},
			{Key: "items", Label: "Foods", Kind: KindList, Columns: FoodItemColumns, Description: "Foods in this meal."},
			{Key: "photo", Label: "Photo", Kind: KindRef, Targets: []string{"file"}, Description: "Meal photo file id."},
		}, nutrientFields("Total")...),
		normalize: normalizeFoodTotals,
	},
	{
		Name:        "food",
		Label:       "Food",
		Description: "A personal or scanned food item with nutrients per serving.",
		HasBody:     true,
		ParentTypes: []string{},
		Fields: append([]Field{
			{Key: "brand", Label: "Brand", Kind: KindText, Description: "Brand name."},
			{Key: "barcode", Label: "Barcode", Kind: KindText, Description: "Product barcode digits."},
			{Key: "serving", Label: "Serving", Kind: KindText, Description: "Serving description."},
			{Key: "serving_grams", Label: "Serving weight", Kind: KindNumber, Min: ptr(0), Description: "Grams per serving."},
			{Key: "items", Label: "Made of", Kind: KindList, Columns: FoodItemColumns, Description: "Component foods."},
			{Key: "times_eaten", Label: "Times eaten", Kind: KindInteger, Min: ptr(0), Description: "Times logged."},
			{Key: "last_eaten", Label: "Last eaten", Kind: KindDate, Description: "Last date logged."},
		}, nutrientFields("Per serving")...),
		normalize: normalizeFoodTotals,
	},
	workoutType,
	routineType,
	activityType,
	measurementType,
	healthDayType,
	{
		Name:        "money_account",
		Label:       "Account",
		Description: "A bank account, savings account, cash wallet, or card.",
		HasBody:     true,
		ParentTypes: []string{},
		Fields: []Field{
			{Key: "kind", Label: "Kind", Kind: KindEnum, Options: []string{"current", "savings", "cash", "card", "other"}, Description: "Account type."},
			{Key: "currency", Label: "Currency", Kind: KindText, Description: "ISO 4217 currency code."},
			{Key: "opening_balance", Label: "Opening balance", Kind: KindNumber, Description: "Balance on opening_date."},
			{Key: "opening_date", Label: "Since", Kind: KindDate, Description: "Opening balance date."},
			{Key: "closed", Label: "Closed", Kind: KindBool, Description: "True when account is closed."},
		},
		normalize: normalizeMoney,
	},
	{
		Name:        "transaction",
		Label:       "Transaction",
		Description: "Money spent, received, or transferred between accounts.",
		HasBody:     true,
		ParentTypes: []string{},
		Fields: []Field{
			{Key: "amount", Label: "Amount", Kind: KindNumber, Min: ptr(0), Description: "Positive amount."},
			{Key: "currency", Label: "Currency", Kind: KindText, Description: "ISO 4217 currency code."},
			{Key: "kind", Label: "Kind", Kind: KindEnum, Options: []string{"spending", "income", "transfer"}, Description: "spending, income, or transfer."},
			{Key: "date", Label: "Day", Kind: KindDate, Description: "Transaction date YYYY-MM-DD."},
			{Key: "category", Label: "Category", Kind: KindText, Description: "Spending category."},
			{Key: "account", Label: "Account", Kind: KindRef, Targets: []string{"money_account"}, Description: "Account id."},
			{Key: "to_account", Label: "To account", Kind: KindRef, Targets: []string{"money_account"}, Description: "Destination account id for transfers."},
			{Key: "receipt", Label: "Receipt", Kind: KindRef, Targets: []string{"file"}, Description: "Receipt file id."},
		},
		normalize: normalizeMoney,
	},
	{
		Name:        "budget",
		Label:       "Budget",
		Description: "Monthly spending target for a category.",
		HasBody:     false,
		ParentTypes: []string{},
		Fields: []Field{
			{Key: "category", Label: "Category", Kind: KindText, Description: "Category name."},
			{Key: "amount", Label: "A month", Kind: KindNumber, Min: ptr(0), Description: "Monthly limit."},
			{Key: "currency", Label: "Currency", Kind: KindText, Description: "ISO 4217 currency code."},
		},
		normalize: normalizeMoney,
	},
}

var MealOptions = []string{"breakfast", "lunch", "dinner", "snack"}

var NutrientFields = []Field{
	{Key: "kcal", Label: "Calories", Kind: KindNumber, Min: ptr(0), Description: "Calories (kcal)."},
	{Key: "protein", Label: "Protein", Kind: KindNumber, Min: ptr(0), Description: "Protein in grams."},
	{Key: "carbs", Label: "Carbs", Kind: KindNumber, Min: ptr(0), Description: "Carbohydrates in grams."},
	{Key: "fat", Label: "Fat", Kind: KindNumber, Min: ptr(0), Description: "Fat in grams."},
	{Key: "fiber", Label: "Fiber", Kind: KindNumber, Min: ptr(0), Description: "Fiber in grams."},
	{Key: "sugar", Label: "Sugar", Kind: KindNumber, Min: ptr(0), Description: "Sugars in grams."},
	{Key: "sat_fat", Label: "Saturated fat", Kind: KindNumber, Min: ptr(0), Description: "Saturated fat in grams."},
	{Key: "sodium", Label: "Sodium", Kind: KindNumber, Min: ptr(0), Description: "Sodium in milligrams."},
}

var FoodItemColumns = append([]Field{
	{Key: "name", Label: "Food", Kind: KindText, Description: "Food name."},
	{Key: "amount", Label: "Amount", Kind: KindText, Description: "Amount description."},
	{Key: "grams", Label: "Grams", Kind: KindNumber, Min: ptr(0), Description: "Weight in grams."},
	{Key: "food", Label: "Source", Kind: KindText, Description: "Food source id (usda:…, food uuid, or empty)."},
}, NutrientFields...)

func nutrientFields(prefix string) []Field {
	out := make([]Field, len(NutrientFields))
	for i, f := range NutrientFields {
		f.Description = prefix + ": " + strings.ToLower(f.Description[:1]) + f.Description[1:]
		out[i] = f
	}
	return out
}

func normalizeRecipe(p map[string]any) error {
	rows, _ := p["ingredients"].([]any)
	servings, _ := p["servings_count"].(float64)
	if servings <= 0 {
		servings = 1
	}
	for _, f := range NutrientFields {
		total, found := 0.0, false
		for _, r := range rows {
			if v, ok := r.(map[string]any)[f.Key].(float64); ok {
				total += v
				found = true
			}
		}
		if found {
			p[f.Key] = roundNutrient(total / servings)
		} else {
			delete(p, f.Key)
		}
	}
	return nil
}

func normalizeFoodTotals(p map[string]any) error {
	rows, _ := p["items"].([]any)
	if len(rows) == 0 {
		return nil
	}
	for _, f := range NutrientFields {
		total, found := 0.0, false
		for _, r := range rows {
			if v, ok := r.(map[string]any)[f.Key].(float64); ok {
				total += v
				found = true
			}
		}
		if found {
			p[f.Key] = roundNutrient(total)
		} else {
			delete(p, f.Key)
		}
	}
	return nil
}

func roundNutrient(v float64) float64 {
	if v >= 10 {
		return math.Round(v)
	}
	return math.Round(v*10) / 10
}

func ptr(f float64) *float64 { return &f }

func Types() []*EntityType { return registry }

func LookupType(name string) (*EntityType, error) {
	for _, t := range registry {
		if t.Name == name {
			return t, nil
		}
	}
	names := make([]string, len(registry))
	for i, t := range registry {
		names[i] = t.Name
	}
	return nil, Invalid("type", "unknown type %q (known types: %s)", name, strings.Join(names, ", "))
}

func (t *EntityType) ApplyProperties(current, patch map[string]any) (map[string]any, error) {
	merged := make(map[string]any, len(current)+len(patch))
	for k, v := range current {
		merged[k] = v
	}
	keys := make([]string, 0, len(patch))
	for k := range patch {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := patch[k]
		f, ok := t.Field(k)
		if !ok {
			allowed := "none"
			if len(t.Fields) > 0 {
				allowed = strings.Join(t.fieldKeys(), ", ")
			}
			return nil, Invalid("properties."+k, "unknown property for type %s (allowed: %s)", t.Name, allowed)
		}
		if v == nil {
			delete(merged, k)
			continue
		}
		nv, err := normalizeValue(f, v)
		if err != nil {
			return nil, err
		}
		merged[k] = nv
	}
	if t.normalize != nil {
		if err := t.normalize(merged); err != nil {
			return nil, err
		}
	}
	return merged, nil
}

func (t *EntityType) AllowsParent(parentType string) bool {
	return slices.Contains(t.ParentTypes, parentType)
}

const instantLayout = "2006-01-02T15:04:05Z"
const dateLayout = "2006-01-02"

func normalizeMediaStatus(s string) string {
	switch s {
	case "want_to_watch", "want_to_read", "want_to_listen", "want_to_play":
		return "want"
	case "watching", "reading", "listening", "playing":
		return "in_progress"
	case "finished":
		return "done"
	case "stopped", "paused":
		return "dropped"
	default:
		return s
	}
}

func normalizeValue(f Field, v any) (any, error) {
	field := "properties." + f.Key
	switch f.Kind {
	case KindText:
		s, ok := v.(string)
		if !ok {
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
		switch {
		case f.Min != nil && f.Max != nil && (n < *f.Min || n > *f.Max):
			return nil, Invalid(field, "must be between %v and %v", *f.Min, *f.Max)
		case f.Min != nil && n < *f.Min:
			return nil, Invalid(field, "must be at least %v", *f.Min)
		case f.Max != nil && n > *f.Max:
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
		s, ok := v.(string)
		if !ok {
			return nil, Invalid(field, "expected a date string YYYY-MM-DD")
		}
		d, err := time.Parse(dateLayout, s)
		if err != nil {
			return nil, Invalid(field, "expected a date string YYYY-MM-DD, got %q", s)
		}
		return d.Format(dateLayout), nil
	case KindInstant:
		s, ok := v.(string)
		if !ok {
			return nil, Invalid(field, "expected an RFC 3339 timestamp")
		}
		ts, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return nil, Invalid(field, "expected an RFC 3339 timestamp, got %q", s)
		}
		return ts.UTC().Truncate(time.Second).Format(instantLayout), nil
	case KindEnum:
		s, ok := v.(string)
		if ok && f.Key == "status" && slices.Contains(f.Options, "in_progress") {
			s = normalizeMediaStatus(s)
		}
		if !ok || !slices.Contains(f.Options, s) {
			return nil, Invalid(field, "expected one of: %s", strings.Join(f.Options, ", "))
		}
		return s, nil
	case KindRef:
		s, ok := v.(string)
		if !ok {
			return nil, Invalid(field, "expected the id of: %s", strings.Join(f.Targets, ", "))
		}
		id, err := uuid.Parse(BareID(s))
		if err != nil {
			return nil, Invalid(field, "expected the id of: %s, got %q", strings.Join(f.Targets, ", "), s)
		}
		return id.String(), nil
	case KindList:
		rows, ok := v.([]any)
		if !ok {
			return nil, Invalid(field, "expected a list of objects")
		}
		if len(rows) > MaxListRows {
			return nil, Invalid(field, "at most %d rows", MaxListRows)
		}
		out := make([]any, 0, len(rows))
		for i, r := range rows {
			obj, ok := r.(map[string]any)
			if !ok {
				return nil, Invalid(fmt.Sprintf("%s[%d]", field, i), "expected an object")
			}
			row := map[string]any{}
			for k, cv := range obj {
				col, ok := columnFor(f.Columns, k)
				if !ok {
					keys := make([]string, len(f.Columns))
					for j, c := range f.Columns {
						keys[j] = c.Key
					}
					return nil, Invalid(fmt.Sprintf("%s[%d].%s", field, i, k), "unknown column (allowed: %s)", strings.Join(keys, ", "))
				}
				if cv == nil {
					continue
				}
				col.Key = fmt.Sprintf("%s[%d].%s", f.Key, i, k)
				nv, err := normalizeValue(col, cv)
				if err != nil {
					return nil, err
				}
				row[k] = nv
			}
			out = append(out, row)
		}
		return out, nil
	}
	return nil, fmt.Errorf("field %s: unhandled kind %s", f.Key, f.Kind)
}

func columnFor(cols []Field, key string) (Field, bool) {
	for _, c := range cols {
		if c.Key == key {
			return c, true
		}
	}
	return Field{}, false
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

func (t *EntityType) Refs(props map[string]any) map[string]uuid.UUID {
	out := map[string]uuid.UUID{}
	for _, f := range t.Fields {
		if f.Kind != KindRef {
			continue
		}
		if s, ok := props[f.Key].(string); ok {
			if id, err := uuid.Parse(s); err == nil {
				out[f.Key] = id
			}
		}
	}
	return out
}

var RepeatOptions = []string{"daily", "weekly", "monthly", "yearly"}
var Weekdays = []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}
var currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)
var timeOfDay = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

func normalizeEvent(p map[string]any) error {
	if err := normalizeTiming(p); err != nil {
		return err
	}
	if c, ok := p["currency"].(string); ok {
		c = strings.ToUpper(strings.TrimSpace(c))
		if !currencyCode.MatchString(c) {
			return Invalid("properties.currency", "expected a three-letter ISO 4217 code like USD or EUR, got %q", c)
		}
		p["currency"] = c
	}
	if s, _ := p["subscription"].(bool); !s {
		delete(p, "subscription")
	}
	return normalizeRepeat(p)
}

func normalizeRepeat(p map[string]any) error {
	if _, ok := p["repeat"]; !ok {
		delete(p, "repeat_every")
		delete(p, "repeat_until")
		return nil
	}
	every, ok := p["repeat_every"].(float64)
	if !ok {
		every = 1
	}
	if every < 1 || every > 366 {
		return Invalid("properties.repeat_every", "must be between 1 and 366")
	}
	p["repeat_every"] = every
	if until, ok := p["repeat_until"].(string); ok {
		first, _ := p["start_date"].(string)
		if start, ok := p["start"].(string); ok {
			first = start[:10]
		}
		if first != "" && until < first {
			return Invalid("properties.repeat_until", "must not be before the first occurrence")
		}
	}
	return nil
}

func normalizeTiming(p map[string]any) error {
	allDay, _ := p["all_day"].(bool)
	if allDay {
		delete(p, "start")
		delete(p, "end")
		start, ok := p["start_date"].(string)
		if !ok {
			return Invalid("properties.start_date", "required for all-day events")
		}
		end, ok := p["end_date"].(string)
		if !ok {
			end = start
			p["end_date"] = end
		}
		if end < start {
			return Invalid("properties.end_date", "must not be before start_date")
		}
		return nil
	}
	delete(p, "all_day")
	delete(p, "start_date")
	delete(p, "end_date")
	start, ok := p["start"].(string)
	if !ok {
		return Invalid("properties.start", "required for timed events (or set all_day with start_date)")
	}
	end, ok := p["end"].(string)
	if !ok {
		st, _ := time.Parse(instantLayout, start)
		end = st.Add(time.Hour).Format(instantLayout)
		p["end"] = end
	}
	if end < start {
		return Invalid("properties.end", "must not be before start")
	}
	return nil
}

func normalizeTask(p map[string]any) error {
	if t, ok := p["due_time"].(string); ok {
		if !timeOfDay.MatchString(t) {
			return Invalid("properties.due_time", "expected HH:MM (24h), got %q", t)
		}
		if _, ok := p["due_date"]; !ok {
			return Invalid("properties.due_time", "needs a due_date")
		}
	}
	if tz, ok := p["time_zone"].(string); ok {
		tz = strings.TrimSpace(tz)
		if tz == "" {
			delete(p, "time_zone")
		} else if _, err := time.LoadLocation(tz); err != nil {
			return Invalid("properties.time_zone", "unknown time zone %q", tz)
		} else {
			p["time_zone"] = tz
		}
	}
	if done, _ := p["done"].(bool); !done {
		delete(p, "done")
		delete(p, "completed_at")
	}
	if _, repeats := p["repeat"].(string); !repeats {
		delete(p, "repeat_every")
		delete(p, "repeat_until")
		return nil
	}
	due, hasDue := p["due_date"].(string)
	if !hasDue {
		return Invalid("properties.repeat", "a repeating task needs a due_date")
	}
	every, ok := p["repeat_every"].(float64)
	if !ok {
		every = 1
	}
	if every < 1 || every > 366 {
		return Invalid("properties.repeat_every", "must be between 1 and 366")
	}
	p["repeat_every"] = every
	if until, ok := p["repeat_until"].(string); ok && until < due {
		return Invalid("properties.repeat_until", "must not be before due_date")
	}
	return nil
}

func normalizeMoney(p map[string]any) error {
	if c, ok := p["currency"].(string); ok {
		c = strings.ToUpper(strings.TrimSpace(c))
		if !currencyCode.MatchString(c) {
			return Invalid("properties.currency", "expected a 3-letter currency code like EUR or USD")
		}
		p["currency"] = c
	}
	if c, ok := p["category"].(string); ok {
		c = strings.TrimSpace(c)
		if c == "" {
			delete(p, "category")
		} else {
			p["category"] = c
		}
	}
	return nil
}
