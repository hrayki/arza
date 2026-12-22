package domain

import (
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

type Reason int

const (
	Unexpected Reason = iota
	BadInput
	SignedOut
	NotAllowed
	Missing
	Gone
	Changed
	CutShort
	OutsideFailed
)

type Refusal struct {
	Reason  Reason
	Message string
}

func (e *Refusal) Error() string { return e.Message }

func Refuse(why Reason, format string, args ...any) error {
	return &Refusal{Reason: why, Message: fmt.Sprintf(format, args...)}
}

var (
	ErrNotFound     = Refuse(Missing, "not found")
	ErrUnauthorized = Refuse(SignedOut, "unauthorized")
	ErrForbidden    = Refuse(NotAllowed, "forbidden")
)

func ReasonOf(err error) Reason {
	var refused *Refusal
	var invalid *ValidationError
	var conflict *ConflictError
	switch {
	case errors.As(err, &refused):
		return refused.Reason
	case errors.As(err, &invalid):
		return BadInput
	case errors.As(err, &conflict):
		return Changed
	case errors.Is(err, ErrForbidden):
		return NotAllowed
	}
	return Unexpected
}

type HoldsHiddenError struct {
	Type Type
}

func (e *HoldsHiddenError) Error() string {
	what := "item"
	if e.Type == TypeFolder || e.Type == TypeFileFolder {
		what = "folder"
	}
	return "this can't be done, because the " + what + " holds something you have no access to"
}

func (e *HoldsHiddenError) Is(target error) bool { return target == ErrForbidden }

type ConflictError struct {
	Current int
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf("version conflict: entity is at version %d", e.Current)
}

type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	if e.Field == "" {
		return e.Message
	}
	return e.Field + ": " + e.Message
}

func Invalid(field, format string, args ...any) error {
	return &ValidationError{Field: field, Message: fmt.Sprintf(format, args...)}
}

// BareID takes an id given either way, bare or as an arza: link target, and returns it bare.
func BareID(s string) string {
	return strings.TrimPrefix(strings.TrimSpace(s), "arza:")
}

func ParseID(field, s string) (uuid.UUID, error) {
	id, err := uuid.Parse(BareID(s))
	if err != nil {
		return uuid.Nil, Invalid(field, "must be an id (UUID)")
	}
	return id, nil
}

func ParseIDs(field string, raw []string) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, 0, len(raw))
	for _, r := range raw {
		id, err := ParseID(field, r)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func ParseOptionalID(field, s string) (*uuid.UUID, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	id, err := ParseID(field, s)
	return &id, err
}
