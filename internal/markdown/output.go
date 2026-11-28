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

// renderOutput computes the final content of the output file.
//
// The existing argument is the current file content (only meaningful if exists is true) and generated is the
// freshly generated Markdown. The result depends on mode:
//
// In replace mode, generated is returned as is.
// In inject mode, the region between the markers is replaced; if there are no markers the marked block is
// appended (or becomes the whole file when it does not exist).
// In auto mode (or when empty), it behaves as inject if a valid marker pair is present and as replace otherwise.
func renderOutput(existing string, exists bool, generated string, mode types.Mode) (string, error) {
	switch mode {
	case types.ModeReplace:
		return generated, nil
	case types.ModeInject, types.ModeAuto, "":
	default:
		return "", fmt.Errorf("%w %q", types.ErrInvalidMode, mode)
	}

	begin, end, found, err := findMarkers(existing, exists)
	if err != nil {
		return "", err
	}

	block := BeginMarker + "\n" + generated + EndMarker
	switch {
	case found:
		return existing[:begin] + block + existing[end+len(EndMarker):], nil
	case mode == types.ModeInject:
		return appendBlock(existing, exists, block+"\n"), nil
	default:
		return generated, nil
	}
}

// findMarkers locates the marker pair in existing.
// It returns the index of BEGIN, the index of END, whether a valid pair was found,
// and an error wrapping ErrMalformedMarkers when the markers are present but inconsistent.
func findMarkers(existing string, exists bool) (begin, end int, found bool, err error) {
	if !exists {
		return 0, 0, false, nil
	}
	beginCount := strings.Count(existing, BeginMarker)
	endCount := strings.Count(existing, EndMarker)

	var problem string
	switch {
	case beginCount == 0 && endCount == 0:
		return 0, 0, false, nil
	case beginCount > 1:
		problem = "more than one BEGIN marker"
	case endCount > 1:
		problem = "more than one END marker"
	case endCount == 0:
		problem = "BEGIN marker without END marker"
	case beginCount == 0:
		problem = "END marker without BEGIN marker"
	}
	if problem != "" {
		return 0, 0, false, fmt.Errorf("%w: %s", ErrMalformedMarkers, problem)
	}

	begin = strings.Index(existing, BeginMarker)
	end = strings.Index(existing, EndMarker)
	if end < begin {
		return 0, 0, false, fmt.Errorf("%w: END marker before BEGIN marker", ErrMalformedMarkers)
	}
	return begin, end, true, nil
}

// appendBlock appends block to existing, separated by exactly one blank line.
func appendBlock(existing string, exists bool, block string) string {
	if !exists {
		return block
	}
	trimmed := strings.TrimRight(existing, "\r\n")
	if trimmed == "" {
		return block
	}
	return trimmed + "\n\n" + block
}
