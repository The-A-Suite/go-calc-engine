package formula

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// ParseError describes a formula lexing/parsing failure with source location
// and context. Pos is a byte offset into the original formula text (including
// any leading '='); Line and Col are 1-based.
type ParseError struct {
	Message string
	Source  string
	Pos     int
	Line    int
	Col     int
	Context string // the source line containing the error
}

func newParseError(src string, pos int, format string, args ...any) *ParseError {
	if pos < 0 {
		pos = 0
	}
	if pos > len(src) {
		pos = len(src)
	}
	line := 1
	lineStart := 0
	for i := 0; i < pos; i++ {
		if src[i] == '\n' {
			line++
			lineStart = i + 1
		}
	}
	lineEnd := strings.IndexByte(src[lineStart:], '\n')
	if lineEnd < 0 {
		lineEnd = len(src)
	} else {
		lineEnd += lineStart
	}
	context := strings.TrimSuffix(src[lineStart:lineEnd], "\r")
	col := utf8.RuneCountInString(src[lineStart:pos]) + 1
	return &ParseError{
		Message: fmt.Sprintf(format, args...),
		Source:  src,
		Pos:     pos,
		Line:    line,
		Col:     col,
		Context: context,
	}
}

// Error implements error with line/column and source context.
func (e *ParseError) Error() string {
	if e.Context != "" {
		return fmt.Sprintf("formula: %s at line %d, col %d (near %q)", e.Message, e.Line, e.Col, e.Context)
	}
	return fmt.Sprintf("formula: %s at line %d, col %d", e.Message, e.Line, e.Col)
}
