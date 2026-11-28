package plan

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// ErrSchema is the sentinel for plan schema errors (code E-SCHEMA).
var ErrSchema = errors.New("plan: E-SCHEMA")

// ParseError is a schema error found while parsing.
type ParseError struct {
	Field string
	Msg   string
}

func (e *ParseError) Error() string {
	if e.Field != "" {
		return fmt.Sprintf("E-SCHEMA: %s: %s", e.Field, e.Msg)
	}
	return "E-SCHEMA: " + e.Msg
}

// Unwrap lets errors.Is(err, ErrSchema) match.
func (e *ParseError) Unwrap() error { return ErrSchema }

// Parse decodes a schema v2 plan. Unknown fields, a different
// schema_version and trailing data after the JSON value are errors.
func Parse(data []byte) (*Plan, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var p Plan
	if err := dec.Decode(&p); err != nil {
		msg := err.Error()
		if f, ok := strings.CutPrefix(msg, "json: unknown field "); ok {
			return nil, &ParseError{Field: strings.Trim(f, `"`), Msg: "unknown field"}
		}
		return nil, &ParseError{Msg: msg}
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, &ParseError{Msg: "trailing data after the plan object"}
	}
	if p.SchemaVersion != SchemaVersion {
		return nil, &ParseError{Field: "schema_version", Msg: fmt.Sprintf("got %q, want %q", p.SchemaVersion, SchemaVersion)}
	}
	return &p, nil
}
