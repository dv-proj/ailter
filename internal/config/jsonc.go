package config

import (
	"fmt"
)

// stripComments removes // line comments and /* block comments */ from a JSON
// text, outside of strings. Comment characters become spaces and newlines are
// kept, so line and column numbers in JSON errors still match the file.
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
	return out, nil
}
