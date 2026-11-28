package markdown

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/christosgalano/bicep-docs/internal/types"
)

// crlf converts LF line breaks to CRLF.
func crlf(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }

func Test_renderOutput(t *testing.T) {
	const generated = "# title\n\nbody\n"
	const block = BeginMarker + "\n" + generated + EndMarker + "\n"

	tests := []struct {
		name           string
		existing       string
		exists         bool
		mode           types.Mode
		expectedResult string
		expectedError  error
	}{
		// AC2.1
		{name: "replace_ignores_existing_content", existing: "old\n", exists: true, mode: types.ModeReplace, expectedResult: generated},
		{name: "replace_ignores_markers", existing: "a\n" + block + "b\n", exists: true, mode: types.ModeReplace, expectedResult: generated},
		{name: "replace_missing_file", exists: false, mode: types.ModeReplace, expectedResult: generated},
		{name: "replace_ignores_malformed_markers", existing: BeginMarker + "\n", exists: true, mode: types.ModeReplace, expectedResult: generated},
		// AC2.2
		{name: "auto_with_markers_injects", existing: "intro\n" + BeginMarker + "\nold\n" + EndMarker + "\noutro\n", exists: true, mode: types.ModeAuto, expectedResult: "intro\n" + block + "outro\n"},
		{name: "auto_without_markers_replaces", existing: "old\n", exists: true, mode: types.ModeAuto, expectedResult: generated},
		{name: "auto_missing_file_replaces", exists: false, mode: types.ModeAuto, expectedResult: generated},
		{name: "auto_malformed_markers_errors", existing: BeginMarker + "\nold\n", exists: true, mode: types.ModeAuto, expectedError: ErrMalformedMarkers},
		{name: "empty_mode_behaves_as_auto", existing: "x\n" + block, exists: true, mode: "", expectedResult: "x\n" + block},
		// AC2.3
		{
			name:           "inject_replaces_only_between_markers",
			existing:       "intro\n" + BeginMarker + "\nold\nstuff\n" + EndMarker + "\noutro\n",
			exists:         true,
			mode:           types.ModeInject,
			expectedResult: "intro\n" + block + "outro\n",
		},
		{
			name:           "inject_preserves_crlf_outside_markers",
			existing:       "intro\r\n\r\n" + BeginMarker + "\r\nold\r\n" + EndMarker + "\r\n\r\noutro\r\n",
			exists:         true,
			mode:           types.ModeInject,
			expectedResult: "intro\r\n\r\n" + crlf(strings.TrimSuffix(block, "\n")) + "\r\n\r\noutro\r\n",
		},
		{
			name:           "inject_crlf_file_block_uses_crlf",
			existing:       "intro\r\n\r\n" + BeginMarker + "\r\nold\r\n" + EndMarker + "\r\n",
			exists:         true,
			mode:           types.ModeInject,
			expectedResult: "intro\r\n\r\n" + crlf(block),
		},
		{name: "inject_crlf_file_up_to_date", existing: "intro\r\n" + crlf(block), exists: true, mode: types.ModeInject, expectedResult: "intro\r\n" + crlf(block)},
		{name: "inject_crlf_file_append_uses_crlf", existing: "# Hand written\r\n", exists: true, mode: types.ModeInject, expectedResult: "# Hand written\r\n\r\n" + crlf(block)},
		{name: "auto_crlf_file_without_markers_replaces_with_crlf", existing: "old\r\n", exists: true, mode: types.ModeAuto, expectedResult: crlf(generated)},
		{name: "replace_crlf_file_up_to_date", existing: crlf(generated), exists: true, mode: types.ModeReplace, expectedResult: crlf(generated)},
		{name: "replace_crlf_file_stale", existing: "old\r\n", exists: true, mode: types.ModeReplace, expectedResult: crlf(generated)},
		{name: "replace_lf_file_stays_lf", existing: "old\nmore\r\n", exists: true, mode: types.ModeReplace, expectedResult: generated},
		{name: "replace_file_without_line_break_stays_lf", existing: "old", exists: true, mode: types.ModeReplace, expectedResult: generated},
		{name: "inject_empty_region", existing: BeginMarker + "\n" + EndMarker + "\n", exists: true, mode: types.ModeInject, expectedResult: block},
		// L4: markers only count when they are alone on their line; mentions without a valid pair are an error
		{name: "auto_marker_in_prose_errors", existing: "Use " + BeginMarker + " and " + EndMarker + " to mark the block.\n", exists: true, mode: types.ModeAuto, expectedError: ErrMalformedMarkers},
		{name: "inject_marker_in_inline_code_errors", existing: "Put `" + BeginMarker + "` before the docs.\n", exists: true, mode: types.ModeInject, expectedError: ErrMalformedMarkers},
		{
			name:           "marker_in_prose_ignored_next_to_real_pair",
			existing:       "Mention " + BeginMarker + " here.\n" + BeginMarker + "\nold\n" + EndMarker + "\n",
			exists:         true,
			mode:           types.ModeAuto,
			expectedResult: "Mention " + BeginMarker + " here.\n" + block,
		},
		{
			name:           "marker_with_leading_spaces_matches",
			existing:       "intro\n  " + BeginMarker + "\nold\n\t" + EndMarker + "  \noutro\n",
			exists:         true,
			mode:           types.ModeInject,
			expectedResult: "intro\n  " + strings.TrimSuffix(block, "\n") + "  \noutro\n",
		},
		{name: "marker_text_after_end_marker_is_not_a_marker", existing: BeginMarker + "\nold\n" + EndMarker + " trailing\n", exists: true, mode: types.ModeInject, expectedError: ErrMalformedMarkers},
		{name: "auto_same_line_markers_errors", existing: "intro\n" + BeginMarker + EndMarker + "\n", exists: true, mode: types.ModeAuto, expectedError: ErrMalformedMarkers},
		{name: "auto_inline_mention_errors", existing: "Use " + BeginMarker + " to start the block.\n", exists: true, mode: types.ModeAuto, expectedError: ErrMalformedMarkers},
		{name: "auto_inline_end_mention_errors", existing: "Close with `" + EndMarker + "`.\n", exists: true, mode: types.ModeAuto, expectedError: ErrMalformedMarkers},
		{name: "inject_same_line_markers_errors", existing: BeginMarker + EndMarker + "\n", exists: true, mode: types.ModeInject, expectedError: ErrMalformedMarkers},
		{name: "inject_inline_mention_errors", existing: "Use " + BeginMarker + " here\n", exists: true, mode: types.ModeInject, expectedError: ErrMalformedMarkers},
		{name: "replace_ignores_same_line_markers", existing: BeginMarker + EndMarker + "\n", exists: true, mode: types.ModeReplace, expectedResult: generated},
		{
			name:           "crlf_markers_match",
			existing:       BeginMarker + "\r\nold\r\n" + EndMarker + "\r\n",
			exists:         true,
			mode:           types.ModeAuto,
			expectedResult: crlf(block),
		},
		{
			name:           "crlf_markers_match_at_end_without_line_break",
			existing:       "x\r\n" + BeginMarker + "\r\nold\r\n" + EndMarker,
			exists:         true,
			mode:           types.ModeInject,
			expectedResult: "x\r\n" + crlf(strings.TrimSuffix(block, "\n")),
		},
		// AC2.4
		{name: "inject_appends_when_no_markers", existing: "# Hand written\n", exists: true, mode: types.ModeInject, expectedResult: "# Hand written\n\n" + block},
		{name: "inject_append_normalizes_trailing_newlines", existing: "# Hand written\n\n\n\n", exists: true, mode: types.ModeInject, expectedResult: "# Hand written\n\n" + block},
		{name: "inject_append_adds_missing_trailing_newline", existing: "# Hand written", exists: true, mode: types.ModeInject, expectedResult: "# Hand written\n\n" + block},
		{name: "inject_append_to_empty_file", existing: "", exists: true, mode: types.ModeInject, expectedResult: block},
		// AC2.5
		{name: "inject_creates_block_when_file_missing", exists: false, mode: types.ModeInject, expectedResult: block},
		// AC2.6
		{name: "inject_begin_without_end", existing: BeginMarker + "\nold\n", exists: true, mode: types.ModeInject, expectedError: ErrMalformedMarkers},
		{name: "inject_end_without_begin", existing: "old\n" + EndMarker + "\n", exists: true, mode: types.ModeInject, expectedError: ErrMalformedMarkers},
		{name: "inject_end_before_begin", existing: EndMarker + "\n" + BeginMarker + "\n", exists: true, mode: types.ModeInject, expectedError: ErrMalformedMarkers},
		{name: "inject_multiple_begin", existing: BeginMarker + "\n" + BeginMarker + "\n" + EndMarker + "\n", exists: true, mode: types.ModeInject, expectedError: ErrMalformedMarkers},
		{name: "inject_multiple_end", existing: BeginMarker + "\n" + EndMarker + "\n" + EndMarker + "\n", exists: true, mode: types.ModeInject, expectedError: ErrMalformedMarkers},
		{name: "inject_multiple_pairs", existing: block + block, exists: true, mode: types.ModeInject, expectedError: ErrMalformedMarkers},
		// invalid mode
		{name: "unknown_mode_errors", existing: "x", exists: true, mode: "bogus", expectedError: types.ErrInvalidMode},
		// AC2.9
		{name: "auto_idempotent_on_replace_output", existing: generated, exists: true, mode: types.ModeAuto, expectedResult: generated},
		{name: "inject_idempotent_on_append_output", existing: "# Hand written\n\n" + block, exists: true, mode: types.ModeInject, expectedResult: "# Hand written\n\n" + block},
		{name: "inject_idempotent_on_created_block", existing: block, exists: true, mode: types.ModeInject, expectedResult: block},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := renderOutput(tt.existing, tt.exists, generated, tt.mode)
			if !errors.Is(err, tt.expectedError) {
				t.Fatalf("error: got %v, want %v", err, tt.expectedError)
			}
			if got != tt.expectedResult {
				t.Errorf("result:\ngot  %q\nwant %q", got, tt.expectedResult)
			}
		})
	}
}

func TestCreateFile_modes(t *testing.T) {
	name := "demo"
	tmpl := &types.Template{FileName: "demo.bicep", Metadata: &types.Metadata{Name: &name}}
	sections := []types.Section{types.DescriptionSection}
	const body = "# demo\n"
	const block = BeginMarker + "\n" + body + EndMarker + "\n"

	tests := []struct {
		name            string
		existing        *string // nil means file does not exist
		opts            types.Options
		expectedContent string
		expectedError   error
	}{
		{name: "replace_overwrites", existing: ptr("old\n" + block), opts: types.Options{Mode: types.ModeReplace}, expectedContent: body},
		{name: "auto_without_file_replaces", existing: nil, opts: types.Options{Mode: types.ModeAuto}, expectedContent: body},
		{
			name:            "auto_with_markers_injects",
			existing:        ptr("top\r\n" + BeginMarker + "\nold\n" + EndMarker + "\r\nbottom\r\n"),
			opts:            types.Options{Mode: types.ModeAuto},
			expectedContent: "top\r\n" + crlf(strings.TrimSuffix(block, "\n")) + "\r\nbottom\r\n",
		},
		{name: "inject_creates_file", existing: nil, opts: types.Options{Mode: types.ModeInject}, expectedContent: block},
		{name: "inject_appends", existing: ptr("# Mine\n"), opts: types.Options{Mode: types.ModeInject}, expectedContent: "# Mine\n\n" + block},
		{
			name:            "malformed_leaves_file_untouched",
			existing:        ptr("x\n" + EndMarker + "\n"),
			opts:            types.Options{Mode: types.ModeAuto},
			expectedContent: "x\n" + EndMarker + "\n",
			expectedError:   ErrMalformedMarkers,
		},
		{
			name:            "same_line_markers_leave_file_untouched",
			existing:        ptr(BeginMarker + EndMarker + "\n"),
			opts:            types.Options{Mode: types.ModeInject},
			expectedContent: BeginMarker + EndMarker + "\n",
			expectedError:   ErrMalformedMarkers,
		},
		{
			name:            "auto_inline_mention_leaves_file_untouched",
			existing:        ptr("Use " + BeginMarker + " to start.\n"),
			opts:            types.Options{Mode: types.ModeAuto},
			expectedContent: "Use " + BeginMarker + " to start.\n",
			expectedError:   ErrMalformedMarkers,
		},
		{name: "no_title_omits_h1", existing: nil, opts: types.Options{Mode: types.ModeReplace, NoTitle: true}, expectedContent: "\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "README.md")
			if tt.existing != nil {
				if err := os.WriteFile(path, []byte(*tt.existing), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			tt.opts.Sections = sections
			err := CreateFile(path, tmpl, &tt.opts)
			if !errors.Is(err, tt.expectedError) {
				t.Fatalf("error: got %v, want %v", err, tt.expectedError)
			}
			if err != nil && !strings.Contains(err.Error(), path) {
				t.Errorf("error %q does not name the file %q", err, path)
			}
			got, readErr := os.ReadFile(path)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if string(got) != tt.expectedContent {
				t.Errorf("content:\ngot  %q\nwant %q", got, tt.expectedContent)
			}
		})
	}
}

func TestCreateFile_idempotent(t *testing.T) {
	name := "demo"
	tmpl := &types.Template{FileName: "demo.bicep", Metadata: &types.Metadata{Name: &name}}
	modes := []types.Mode{types.ModeAuto, types.ModeReplace, types.ModeInject}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "README.md")
			opts := types.Options{Mode: mode, Sections: []types.Section{types.DescriptionSection}}
			if err := CreateFile(path, tmpl, &opts); err != nil {
				t.Fatal(err)
			}
			first, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			// Make the file read-only: a second run must not need to write.
			if err := os.Chmod(path, 0o400); err != nil {
				t.Fatal(err)
			}
			if err := CreateFile(path, tmpl, &opts); err != nil {
				t.Fatalf("second run: %v", err)
			}
			second, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(first, second) {
				t.Errorf("second run changed content:\n%q\n%q", first, second)
			}
		})
	}
}

func ptr(s string) *string { return &s }

func Test_buildMarkdownString_no_title(t *testing.T) {
	name := "demo"
	description := "A demo."
	tmpl := &types.Template{FileName: "demo.bicep", Metadata: &types.Metadata{Name: &name, Description: &description}}

	tests := []struct {
		name           string
		noTitle        bool
		expectedResult string
	}{
		{name: "title_included_by_default", noTitle: false, expectedResult: "# demo\n\n## Description\n\nA demo.\n"},
		{name: "no_title_omits_h1_and_blank_line", noTitle: true, expectedResult: "## Description\n\nA demo.\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var sb strings.Builder
			opts := types.Options{Sections: []types.Section{types.DescriptionSection}, NoTitle: tt.noTitle}
			if err := buildMarkdownString(&sb, tmpl, &opts); err != nil {
				t.Fatal(err)
			}
			if sb.String() != tt.expectedResult {
				t.Errorf("got %q, want %q", sb.String(), tt.expectedResult)
			}
		})
	}
}

func Test_buildMarkdownString_title_base(t *testing.T) {
	abs, err := filepath.Abs("conf")
	if err != nil {
		t.Fatal(err)
	}
	named := "named"

	tests := []struct {
		name           string
		fileName       string
		metadataName   *string
		titleBase      string
		expectedResult string
	}{
		{name: "no_base_keeps_path_as_given", fileName: filepath.Join("conf", "bicep", "main.bicep"), expectedResult: "# conf/bicep/main.bicep\n"},
		{name: "relative_to_relative_base", fileName: filepath.Join("conf", "bicep", "main.bicep"), titleBase: "conf", expectedResult: "# bicep/main.bicep\n"},
		{name: "relative_to_dot_base", fileName: filepath.Join("bicep", "main.bicep"), titleBase: ".", expectedResult: "# bicep/main.bicep\n"},
		{name: "relative_file_to_absolute_base", fileName: filepath.Join("conf", "bicep", "main.bicep"), titleBase: abs, expectedResult: "# bicep/main.bicep\n"},
		{name: "absolute_file_to_relative_base", fileName: filepath.Join(abs, "bicep", "main.bicep"), titleBase: "conf", expectedResult: "# bicep/main.bicep\n"},
		{name: "file_outside_base", fileName: filepath.Join("src", "main.bicep"), titleBase: "conf", expectedResult: "# ../src/main.bicep\n"},
		{name: "metadata_name_wins", fileName: filepath.Join("conf", "main.bicep"), metadataName: &named, titleBase: "conf", expectedResult: "# named\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpl := &types.Template{FileName: tt.fileName}
			if tt.metadataName != nil {
				tmpl.Metadata = &types.Metadata{Name: tt.metadataName}
			}
			var sb strings.Builder
			if err := buildMarkdownString(&sb, tmpl, &types.Options{TitleBase: tt.titleBase}); err != nil {
				t.Fatal(err)
			}
			if sb.String() != tt.expectedResult {
				t.Errorf("got %q, want %q", sb.String(), tt.expectedResult)
			}
		})
	}
}
