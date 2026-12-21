package domain

import (
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
)

type HoldsHiddenError struct {
	Type string
}

func (e *HoldsHiddenError) Error() string {
	what := "item"
	if e.Type == "folder" || e.Type == "file_folder" {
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

func ParseOptionalID(field, s string) (*uuid.UUID, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	id, err := ParseID(field, s)
	return &id, err
}
