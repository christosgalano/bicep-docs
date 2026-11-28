package markdown

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/christosgalano/bicep-docs/internal/types"
)

func TestRender(t *testing.T) {
	tmpl := &types.Template{FileName: "test.bicep"}
	base := types.Options{Sections: []types.Section{types.DescriptionSection}}
	replace := base
	replace.Mode = types.ModeReplace
	inject := base
	inject.Mode = types.ModeInject
	noTitle := replace
	noTitle.NoTitle = true

	const generated = "# test.bicep\n"
	const injected = BeginMarker + "\n" + generated + EndMarker
	const staleInjected = "intro\n\n" + BeginMarker + "\nold\n" + EndMarker + "\n\noutro\n"
	const freshInjected = "intro\n\n" + injected + "\n\noutro\n"

	tests := []struct {
		name            string
		existing        *string // nil means the file does not exist
		tmpl            *types.Template
		opts            types.Options
		expectedContent string
		expectedChanged bool
		expectedError   error
	}{
		{name: "missing_file", existing: nil, tmpl: tmpl, opts: replace, expectedContent: generated, expectedChanged: true},
		{name: "identical_file", existing: ptr(generated), tmpl: tmpl, opts: replace, expectedContent: generated, expectedChanged: false},
		{name: "different_file", existing: ptr("old\n"), tmpl: tmpl, opts: replace, expectedContent: generated, expectedChanged: true},
		{name: "no_title_respected", existing: ptr(generated), tmpl: tmpl, opts: noTitle, expectedContent: "\n", expectedChanged: true},
		{name: "check_crlf_golden_up_to_date", existing: ptr("# test.bicep\r\n"), tmpl: tmpl, opts: replace, expectedContent: "# test.bicep\r\n", expectedChanged: false},
		{
			name:            "check_crlf_inject_golden_up_to_date",
			existing:        ptr("intro\r\n" + BeginMarker + "\r\n# test.bicep\r\n" + EndMarker + "\r\n"),
			tmpl:            tmpl,
			opts:            inject,
			expectedContent: "intro\r\n" + BeginMarker + "\r\n# test.bicep\r\n" + EndMarker + "\r\n",
			expectedChanged: false,
		},
		{name: "inject_up_to_date", existing: ptr(freshInjected), tmpl: tmpl, opts: inject, expectedContent: freshInjected, expectedChanged: false},
		{name: "inject_stale_block", existing: ptr(staleInjected), tmpl: tmpl, opts: inject, expectedContent: freshInjected, expectedChanged: true},
		{name: "inject_missing_file", existing: nil, tmpl: tmpl, opts: inject, expectedContent: injected + "\n", expectedChanged: true},
		{name: "malformed_markers", existing: ptr(BeginMarker + "\n"), tmpl: tmpl, opts: inject, expectedError: ErrMalformedMarkers},
		{name: "nil_template", existing: nil, tmpl: nil, opts: replace, expectedError: ErrNilTemplate},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			filename := filepath.Join(t.TempDir(), "README.md")
			if tt.existing != nil {
				if err := os.WriteFile(filename, []byte(*tt.existing), 0o600); err != nil {
					t.Fatalf("failed to write fixture: %v", err)
				}
			}

			content, changed, err := Render(filename, tt.tmpl, &tt.opts)
			if !errors.Is(err, tt.expectedError) {
				t.Fatalf("error: got %v, want %v", err, tt.expectedError)
			}
			if err != nil {
				return
			}
			if changed != tt.expectedChanged {
				t.Errorf("changed: got %v, want %v", changed, tt.expectedChanged)
			}
			if content != tt.expectedContent {
				t.Errorf("content: got %q, want %q", content, tt.expectedContent)
			}

			// Render must never touch the filesystem.
			got, readErr := os.ReadFile(filename)
			switch {
			case tt.existing == nil && readErr == nil:
				t.Errorf("Render created %s", filename)
			case tt.existing != nil && string(got) != *tt.existing:
				t.Errorf("Render modified %s: got %q, want %q", filename, got, *tt.existing)
			}
		})
	}
}

func Test_nil_options(t *testing.T) {
	tmpl := &types.Template{FileName: "test.bicep"}
	const expected = "# test.bicep\n"

	tests := []struct {
		name string
		run  func(t *testing.T, filename string) (string, error)
	}{
		{
			name: "render",
			run: func(_ *testing.T, filename string) (string, error) {
				content, _, err := Render(filename, tmpl, nil)
				return content, err
			},
		},
		{
			name: "create_file",
			run: func(t *testing.T, filename string) (string, error) {
				if err := CreateFile(filename, tmpl, nil); err != nil {
					return "", err
				}
				data, err := os.ReadFile(filename)
				if err != nil {
					t.Fatal(err)
				}
				return string(data), nil
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.run(t, filepath.Join(t.TempDir(), "README.md"))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != expected {
				t.Errorf("content: got %q, want %q", got, expected)
			}
		})
	}
}
