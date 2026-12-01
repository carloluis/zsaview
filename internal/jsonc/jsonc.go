// Package jsonc converts "JSON with comments" (// and /* */ comments,
// trailing commas) to standard JSON. Removed bytes become spaces, so
// offsets in JSON errors still match the original text.
package jsonc

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

// Standardize returns b as standard JSON.
func Standardize(b []byte) ([]byte, error) {
	out := bytes.Clone(b)
	n := len(out)

	// Pass 1: blank out comments, skipping string contents.
	for i := 0; i < n; i++ {
		switch {
		case out[i] == '"':
			i = skipString(out, i)
		case out[i] == '/' && i+1 < n && out[i+1] == '/':
			for ; i < n && out[i] != '\n'; i++ {
				out[i] = ' '
			}
		case out[i] == '/' && i+1 < n && out[i+1] == '*':
			j := bytes.Index(out[i+2:], []byte("*/"))
			if j < 0 {
				line, col := Position(b, int64(i))
				return nil, fmt.Errorf("%d:%d: unterminated /* comment", line, col)
			}
			end := i + 2 + j + 2
			for k := i; k < end; k++ {
				if out[k] != '\n' {
					out[k] = ' '
				}
			}
			i = end - 1
		}
	}

	// Pass 2: drop commas that are followed only by whitespace and a closing bracket.
	comma := -1
	for i := 0; i < n; i++ {
		switch c := out[i]; {
		case c == '"':
			i = skipString(out, i)
			comma = -1
		case c == ',':
			comma = i
		case c == '}' || c == ']':
			if comma >= 0 {
				out[comma] = ' '
			}
			comma = -1
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
		default:
			comma = -1
		}
	}
	return out, nil
}

// skipString returns the index of the closing quote of the string starting at i.
func skipString(b []byte, i int) int {
	for i++; i < len(b); i++ {
		switch b[i] {
		case '\\':
			i++
		case '"':
			return i
		}
	}
	return len(b)
}

// Position converts a byte offset to a 1-based line and column.
func Position(b []byte, offset int64) (line, col int) {
	offset = min(max(offset, 0), int64(len(b)))
	before := b[:offset]
	line = bytes.Count(before, []byte("\n")) + 1
	col = int(offset) - (bytes.LastIndexByte(before, '\n') + 1) + 1
	return line, col
}

// Unmarshal decodes JSONC into v, reporting syntax and type errors with
// line:column positions.
func Unmarshal(b []byte, v any) error {
	std, err := Standardize(b)
	if err != nil {
		return err
	}
	return Locate(b, json.Unmarshal(std, v))
}

// Locate prefixes JSON syntax/type errors with the line:column in b.
func Locate(b []byte, err error) error {
	var syn *json.SyntaxError
	var typ *json.UnmarshalTypeError
	switch {
	case errors.As(err, &syn):
		// Offset counts the offending byte as already read.
		line, col := Position(b, syn.Offset-1)
		return fmt.Errorf("%d:%d: %w", line, col, err)
	case errors.As(err, &typ):
		line, col := Position(b, typ.Offset)
		return fmt.Errorf("%d:%d: %w", line, col, err)
	}
	return err
}
