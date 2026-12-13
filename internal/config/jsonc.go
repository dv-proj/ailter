package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"
)

// stripComments removes // line comments and /* block comments */ from a JSON
// text, outside of strings, and trailing commas before } or ]. Removed
// characters become spaces and newlines are kept, so line and column numbers
// in JSON errors still match the file.
func stripComments(b []byte) ([]byte, error) {
	out := make([]byte, len(b))
	copy(out, b)
	inStr := false
	line := 1
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch {
		case c == '\n':
			line++
		case inStr:
			switch c {
			case '\\':
				i++ // the escaped byte is part of the string (a \n escape has no raw newline)
			case '"':
				inStr = false
			}
		case c == '"':
			inStr = true
		case c == '/' && i+1 < len(b) && b[i+1] == '/':
			for i < len(b) && b[i] != '\n' {
				out[i] = ' '
				i++
			}
			i-- // the newline is handled by the loop
		case c == '/' && i+1 < len(b) && b[i+1] == '*':
			start := line
			out[i], out[i+1] = ' ', ' '
			i += 2
			closed := false
			for ; i < len(b); i++ {
				if b[i] == '*' && i+1 < len(b) && b[i+1] == '/' {
					out[i], out[i+1] = ' ', ' '
					i++
					closed = true
					break
				}
				if b[i] == '\n' {
					line++
				} else {
					out[i] = ' '
				}
			}
			if !closed {
				return nil, fmt.Errorf("unterminated /* comment started on line %d", start)
			}
		}
	}
	dropTrailingCommas(out)
	return out, nil
}

// dropTrailingCommas blanks every comma that is followed (after spaces and
// newlines; comments are already blanked) by } or ], outside of strings.
func dropTrailingCommas(b []byte) {
	inStr := false
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch {
		case inStr:
			switch c {
			case '\\':
				i++
			case '"':
				inStr = false
			}
		case c == '"':
			inStr = true
		case c == ',':
			j := i + 1
			for j < len(b) && (b[j] == ' ' || b[j] == '\t' || b[j] == '\n' || b[j] == '\r') {
				j++
			}
			if j < len(b) && (b[j] == '}' || b[j] == ']') {
				b[i] = ' '
			}
		}
	}
}

// locate adds the line and column of the offending character to a JSON syntax
// or type error of the standard library, which only knows a byte offset.
// text must be the text that was decoded; after stripComments it has the same
// offsets as the file. Other errors are returned as they are.
func locate(text []byte, err error) error {
	var off int64
	var syn *json.SyntaxError
	var typ *json.UnmarshalTypeError
	switch {
	case errors.As(err, &syn):
		off = syn.Offset
	case errors.As(err, &typ):
		off = typ.Offset
	default:
		return err
	}
	line, col := position(text, off)
	return fmt.Errorf("%w at line %d, column %d", err, line, col)
}

// position converts "off bytes were read" into the 1-based line and column
// (counted in characters) of the last byte read.
func position(text []byte, off int64) (line, col int) {
	end := int(off)
	if end > len(text) {
		end = len(text)
	}
	if end > 0 {
		end--
	}
	line, col = 1, 1
	for i := 0; i < end; {
		r, n := utf8.DecodeRune(text[i:])
		if r == '\n' {
			line, col = line+1, 1
		} else {
			col++
		}
		i += n
	}
	return line, col
}
