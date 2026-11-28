package cli

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/christosgalano/bicep-docs/internal/types"
)

func Test_generateDocsFromDirectory_no_matches(t *testing.T) {
	tests := []struct {
		name           string
		files          []string // created under the directory
		pattern        string
		check          bool
		expectedStderr string // with %s standing for the directory
		expectedError  error
	}{
		{name: "empty_dir_warns", pattern: "", expectedStderr: "warning: no files matching \"main.bicep\" found under %s\n"},
		{name: "other_bicep_files_warn", files: []string{"other.bicep"}, expectedStderr: "warning: no files matching \"main.bicep\" found under %s\n"},
		{name: "custom_pattern_warns", files: []string{"main.bicep"}, pattern: "*.module.bicep", expectedStderr: "warning: no files matching \"*.module.bicep\" found under %s\n"},
		{name: "empty_dir_check_errors", check: true, expectedError: ErrNoMatches},
		{name: "custom_pattern_check_errors", files: []string{"main.bicep"}, pattern: "*.module.bicep", check: true, expectedError: ErrNoMatches},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for _, f := range tt.files {
				writeBicep(t, filepath.Join(dir, f))
			}
			var stderr bytes.Buffer
			opts := types.Options{Pattern: tt.pattern, Check: tt.check, Sections: checkSections, Mode: types.ModeReplace}

			err := generateDocsFromDirectory(dir, &opts, &stderr)
			if !errors.Is(err, tt.expectedError) {
				t.Fatalf("error: got %v, want %v", err, tt.expectedError)
			}
			wantStderr := ""
			if tt.expectedStderr != "" {
				wantStderr = fmt.Sprintf(tt.expectedStderr, dir)
			}
			if stderr.String() != wantStderr {
				t.Errorf("stderr: got %q, want %q", stderr.String(), wantStderr)
			}
			entries, readErr := os.ReadDir(dir)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if len(entries) != len(tt.files) {
				t.Errorf("directory content changed: got %d entries, want %d", len(entries), len(tt.files))
			}
		})
	}
}
