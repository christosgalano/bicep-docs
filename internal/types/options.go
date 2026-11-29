package types

import (
	"errors"
	"fmt"
	"strings"
)

// ErrInvalidMode is returned when a string is not a valid output mode.
var ErrInvalidMode = errors.New("invalid mode")

// Mode controls how the generated Markdown is written to an existing output file.
type Mode string

const (
	// ModeAuto injects between markers if the output file contains them; otherwise it replaces the file.
	ModeAuto Mode = "auto"
	// ModeReplace overwrites the output file with the generated Markdown (no markers).
	ModeReplace Mode = "replace"
	// ModeInject replaces only the content between the markers, appending a marked block if none exists.
	ModeInject Mode = "inject"
)

// ParseMode converts a string to its corresponding Mode value.
func ParseMode(str string) (Mode, error) {
	switch m := Mode(strings.ToLower(str)); m {
	case ModeAuto, ModeReplace, ModeInject:
		return m, nil
	default:
		return "", fmt.Errorf("%w %q: valid values are %s, %s, %s", ErrInvalidMode, str, ModeAuto, ModeReplace, ModeInject)
	}
}

// String returns the string representation of a Mode.
func (m Mode) String() string {
	return string(m)
}

// ErrInvalidEngine is returned when a string is not a valid build engine.
var ErrInvalidEngine = errors.New("invalid engine")

// EngineKind selects how Bicep files are compiled to ARM templates.
type EngineKind string

const (
	// EngineAuto uses a long-lived 'bicep jsonrpc' process and falls back to 'bicep build' (or 'az bicep build') if it is unavailable.
	EngineAuto EngineKind = "auto"
	// EngineJSONRPC uses a long-lived 'bicep jsonrpc' process and fails if it cannot be started.
	EngineJSONRPC EngineKind = "jsonrpc"
	// EngineBuild runs one 'bicep build' (or 'az bicep build') process per file.
	EngineBuild EngineKind = "build"
)

// ParseEngine converts a string to its corresponding EngineKind value.
func ParseEngine(str string) (EngineKind, error) {
	switch e := EngineKind(strings.ToLower(str)); e {
	case EngineAuto, EngineJSONRPC, EngineBuild:
		return e, nil
	default:
		return "", fmt.Errorf("%w %q: valid values are %s, %s, %s", ErrInvalidEngine, str, EngineAuto, EngineJSONRPC, EngineBuild)
	}
}

// String returns the string representation of an EngineKind.
func (e EngineKind) String() string {
	return string(e)
}

// Options holds the settings that control documentation generation.
//
// The fields are ordered to keep the struct small (it is passed by value): booleans first, then the larger fields.
type Options struct {
	// Verbose enables informational messages on stdout.
	Verbose bool
	// ShowAllDecorators includes all decorator columns in the output tables.
	ShowAllDecorators bool
	// NoTitle omits the top-level "# <name>" heading.
	NoTitle bool
	// Check reports files that are missing or out of date instead of writing them.
	Check bool
	// PatternExplicit reports that Pattern was given explicitly by the user (e.g. via --pattern),
	// which is an error for a single-file input; a Pattern from a config file is silently ignored there.
	PatternExplicit bool
	// Sections lists the sections to include, in order.
	Sections []Section
	// Mode selects how the output file is written; the zero value behaves as ModeAuto.
	Mode Mode
	// Engine selects how Bicep files are compiled; the zero value behaves as EngineAuto.
	Engine EngineKind
	// TitleBase is the directory the file path used as the title (when the template has no name) is relative to.
	// It is the directory of the config file when one is used; empty means the path is used as given.
	TitleBase string
	// Pattern is the basename glob selecting Bicep files in directory mode; empty means "main.bicep".
	// It is only used for directory input.
	Pattern string
}
