package markdown

import (
	"errors"
	"fmt"
	"strings"

	"github.com/christosgalano/bicep-docs/internal/types"
)

// Markers delimiting the generated region of an output file in inject mode.
const (
	BeginMarker = "<!-- BEGIN_BICEP_DOCS -->"
	EndMarker   = "<!-- END_BICEP_DOCS -->"
)

// ErrMalformedMarkers is returned when the BEGIN/END markers of an existing file are not a single, ordered pair.
var ErrMalformedMarkers = errors.New("malformed markers")

// Line endings. The generated Markdown always uses LF; it is converted to the line ending of an existing file.
const (
	eolLF   = "\n"
	eolCRLF = "\r\n"
)

// renderOutput computes the final content of the output file.
//
// The existing argument is the current file content (only meaningful if exists is true) and generated is the
// freshly generated Markdown (LF line endings). The result depends on mode:
//
// In replace mode, generated is returned as is.
// In inject mode, the region between the markers is replaced; if there are no markers the marked block is
// appended (or becomes the whole file when it does not exist).
// In auto mode (or when empty), it behaves as inject if a valid marker pair is present and as replace otherwise.
//
// If the existing file uses CRLF line endings (see usesCRLF), the generated content and the marker block are
// converted to CRLF in every mode, so that the result is consistent and an up-to-date file compares equal.
// A new file, or one that uses LF, is written with LF.
func renderOutput(existing string, exists bool, generated string, mode types.Mode) (string, error) {
	switch mode {
	case types.ModeReplace, types.ModeInject, types.ModeAuto, "":
	default:
		return "", fmt.Errorf("%w %q", types.ErrInvalidMode, mode)
	}

	eol := eolLF
	if exists && usesCRLF(existing) {
		eol = eolCRLF
		generated = strings.ReplaceAll(strings.ReplaceAll(generated, eolCRLF, eolLF), eolLF, eolCRLF)
	}
	if mode == types.ModeReplace {
		return generated, nil
	}

	begin, end, found, err := findMarkers(existing, exists)
	if err != nil {
		return "", err
	}

	block := BeginMarker + eol + generated + EndMarker
	switch {
	case found:
		return existing[:begin] + block + existing[end+len(EndMarker):], nil
	case mode == types.ModeInject:
		return appendBlock(existing, exists, block+eol, eol), nil
	default:
		return generated, nil
	}
}

// usesCRLF reports whether the first line break of content is a CRLF (the file was most likely checked out with autocrlf).
func usesCRLF(content string) bool {
	i := strings.Index(content, eolLF)
	return i > 0 && content[i-1] == '\r'
}

// findMarkers locates the marker pair in existing.
// It returns the index of BEGIN, the index of END, whether a valid pair was found,
// and an error wrapping ErrMalformedMarkers when the markers are present but inconsistent.
//
// A marker only counts when it is alone on its line (ignoring surrounding whitespace and a trailing '\r').
// If a marker text appears anywhere but no marker is alone on its line (both markers on one line, or a mention
// in prose or inline code), the markers are malformed: silently treating the file as marker-less would replace
// or extend the user's content. A marker alone on a line inside a fenced code block is still recognised:
// telling code fences apart is not worth a Markdown parser here.
func findMarkers(existing string, exists bool) (begin, end int, found bool, err error) {
	if !exists {
		return 0, 0, false, nil
	}
	begins, ends := scanMarkers(existing)

	var problem string
	switch {
	case len(begins) == 0 && len(ends) == 0:
		if strings.Contains(existing, BeginMarker) || strings.Contains(existing, EndMarker) {
			return 0, 0, false, fmt.Errorf("%w: markers must be alone on their own line", ErrMalformedMarkers)
		}
		return 0, 0, false, nil
	case len(begins) > 1:
		problem = "more than one BEGIN marker"
	case len(ends) > 1:
		problem = "more than one END marker"
	case len(ends) == 0:
		problem = "BEGIN marker without END marker"
	case len(begins) == 0:
		problem = "END marker without BEGIN marker"
	case ends[0] < begins[0]:
		problem = "END marker before BEGIN marker"
	}
	if problem != "" {
		return 0, 0, false, fmt.Errorf("%w: %s", ErrMalformedMarkers, problem)
	}
	return begins[0], ends[0], true, nil
}

// scanMarkers returns the indices of the BEGIN and END markers that stand alone on their line.
func scanMarkers(content string) (begins, ends []int) {
	for offset := 0; offset < len(content); {
		line := content[offset:]
		next := len(content)
		if i := strings.Index(line, eolLF); i >= 0 {
			line = line[:i]
			next = offset + i + len(eolLF)
		}
		switch strings.TrimSpace(line) {
		case BeginMarker:
			begins = append(begins, offset+strings.Index(line, BeginMarker))
		case EndMarker:
			ends = append(ends, offset+strings.Index(line, EndMarker))
		}
		offset = next
	}
	return begins, ends
}

// appendBlock appends block to existing, separated by exactly one blank line (using the line ending eol).
func appendBlock(existing string, exists bool, block, eol string) string {
	if !exists {
		return block
	}
	trimmed := strings.TrimRight(existing, "\r\n")
	if trimmed == "" {
		return block
	}
	return trimmed + eol + eol + block
}
