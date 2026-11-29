package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/spf13/pflag"

	"github.com/christosgalano/bicep-docs/internal/types"
)

func strPtr(s string) *string { return &s }
func boolPtr(b bool) *bool    { return &b }

func configFixture(name string) string { return filepath.Join("testdata", "config", name) }

// derefStr formats an optional string so that failure messages show values instead of pointer addresses.
func derefStr(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return strconv.Quote(*s)
}

// formatConfig formats a file config with its pointer fields dereferenced.
func formatConfig(c *fileConfig) string {
	if c == nil {
		return "<nil>"
	}
	derefBool := func(b *bool) string {
		if b == nil {
			return "<nil>"
		}
		return strconv.FormatBool(*b)
	}
	return fmt.Sprintf("{Input:%s Output:%s Mode:%s Format:%s Template:%s Pattern:%s Engine:%s IncludeSections:%q ExcludeSections:%q ShowAllDecorators:%s NoTitle:%s Verbose:%s}",
		derefStr(c.Input), derefStr(c.Output), derefStr(c.Mode), derefStr(c.Format), derefStr(c.Template), derefStr(c.Pattern), derefStr(c.Engine), c.IncludeSections, c.ExcludeSections,
		derefBool(c.ShowAllDecorators), derefBool(c.NoTitle), derefBool(c.Verbose))
}

// writeAbsoluteConfig writes a config file whose input and output are absolute on the running OS
// (a static fixture cannot be, as '/opt/...' is not absolute on Windows) and returns its path with the two paths.
// The paths are single-quoted in YAML so that Windows backslashes are kept literally.
func writeAbsoluteConfig(t *testing.T) (configPath, input, output string) {
	t.Helper()
	root := t.TempDir()
	input = filepath.Join(root, "abs", "bicep")
	output = filepath.Join(root, "abs", "docs", "README.md")
	quote := func(p string) string { return "'" + strings.ReplaceAll(p, "'", "''") + "'" }
	configPath = filepath.Join(t.TempDir(), "absolute_paths.yaml")
	writeFixture(t, configPath, "input: "+quote(input)+"\noutput: "+quote(output)+"\n")
	return configPath, input, output
}

func Test_loadConfig(t *testing.T) {
	absConfig, absInput, absOutput := writeAbsoluteConfig(t)
	tests := []struct {
		name              string
		path              string
		explicit          bool
		expected          *fileConfig
		expectedPath      string
		expectedError     error
		expectedInMessage string
	}{
		{
			name:     "valid_full",
			path:     configFixture("valid_full.yaml"),
			explicit: true,
			expected: &fileConfig{
				Input:             strPtr(filepath.Join("testdata", "config", "bicep")),
				Output:            strPtr(filepath.Join("testdata", "config", "docs", "README.md")),
				Mode:              strPtr("inject"),
				Pattern:           strPtr("*.bicep"),
				Engine:            strPtr("build"),
				IncludeSections:   []string{"resources", "parameters"},
				ShowAllDecorators: boolPtr(true),
				NoTitle:           boolPtr(true),
				Verbose:           boolPtr(true),
			},
			expectedPath: configFixture("valid_full.yaml"),
		},
		{
			name:         "exclude_flow_list",
			path:         configFixture("valid_exclude.yaml"),
			explicit:     true,
			expected:     &fileConfig{ExcludeSections: []string{"udfs", "uddts"}},
			expectedPath: configFixture("valid_exclude.yaml"),
		},
		{
			name:     "relative_paths_resolved_against_config_dir",
			path:     configFixture("relative_paths.yaml"),
			explicit: true,
			expected: &fileConfig{
				Input:  strPtr(filepath.Join("testdata", "config", "bicep")),
				Output: strPtr(filepath.Join("testdata", "config", "docs", "README.md")),
			},
			expectedPath: configFixture("relative_paths.yaml"),
		},
		{
			name:     "absolute_paths_untouched",
			path:     absConfig,
			explicit: true,
			expected: &fileConfig{
				Input:  strPtr(absInput),
				Output: strPtr(absOutput),
			},
			expectedPath: absConfig,
		},
		{
			name:         "empty_input_stays_empty",
			path:         configFixture("empty_input.yaml"),
			explicit:     true,
			expected:     &fileConfig{Input: strPtr("")},
			expectedPath: configFixture("empty_input.yaml"),
		},
		{
			name:         "empty_output_is_not_set",
			path:         configFixture("empty_output.yaml"),
			explicit:     true,
			expected:     &fileConfig{},
			expectedPath: configFixture("empty_output.yaml"),
		},
		{name: "empty_file", path: configFixture("empty.yaml"), explicit: true, expected: &fileConfig{}, expectedPath: configFixture("empty.yaml")},
		{
			name:              "unknown_key",
			path:              configFixture("unknown_key.yaml"),
			explicit:          true,
			expectedError:     ErrInvalidConfig,
			expectedInMessage: "colour",
		},
		{
			name:              "check_not_allowed_in_config",
			path:              configFixture("check_not_allowed.yaml"),
			explicit:          true,
			expectedError:     ErrInvalidConfig,
			expectedInMessage: "check",
		},
		{
			name:              "bad_scalar_type",
			path:              configFixture("bad_type.yaml"),
			explicit:          true,
			expectedError:     ErrInvalidConfig,
			expectedInMessage: "line 1",
		},
		{name: "bad_list_type", path: configFixture("bad_list_type.yaml"), explicit: true, expectedError: ErrInvalidConfig},
		{name: "empty_include_list", path: configFixture("empty_list.yaml"), explicit: true, expectedError: ErrInvalidConfig},
		{name: "missing_explicit", path: configFixture("does_not_exist.yaml"), explicit: true, expectedError: ErrConfigNotFound},
		{name: "missing_optional", path: configFixture("does_not_exist.yaml"), explicit: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, path, err := loadConfig(tt.path, tt.explicit)
			if !errors.Is(err, tt.expectedError) {
				t.Fatalf("error: got %v, want %v", err, tt.expectedError)
			}
			if tt.expectedInMessage != "" && !strings.Contains(err.Error(), tt.expectedInMessage) {
				t.Errorf("error %q should name %q", err, tt.expectedInMessage)
			}
			if !reflect.DeepEqual(got, tt.expected) {
				t.Errorf("config: got %s, want %s", formatConfig(got), formatConfig(tt.expected))
			}
			if path != tt.expectedPath {
				t.Errorf("path: got %q, want %q", path, tt.expectedPath)
			}
		})
	}
}

func Test_discoverConfig(t *testing.T) {
	tests := []struct {
		name         string
		files        map[string]string
		expectedPath string
		expectedMode *string
	}{
		{name: "no_config", files: nil, expectedPath: ""},
		{name: "yaml_found", files: map[string]string{".bicep-docs.yaml": "mode: inject\n"}, expectedPath: ".bicep-docs.yaml", expectedMode: strPtr("inject")},
		{name: "yml_found", files: map[string]string{".bicep-docs.yml": "mode: replace\n"}, expectedPath: ".bicep-docs.yml", expectedMode: strPtr("replace")},
		{
			name:         "yaml_wins_over_yml",
			files:        map[string]string{".bicep-docs.yaml": "mode: inject\n", ".bicep-docs.yml": "mode: replace\n"},
			expectedPath: ".bicep-docs.yaml",
			expectedMode: strPtr("inject"),
		},
		{name: "unrelated_file_ignored", files: map[string]string{"bicep-docs.yaml": "mode: inject\n"}, expectedPath: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, content := range tt.files {
				writeFixture(t, filepath.Join(dir, name), content)
			}
			t.Chdir(dir)

			cfg, path, err := discoverConfig()
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if path != tt.expectedPath {
				t.Errorf("path: got %q, want %q", path, tt.expectedPath)
			}
			if (cfg == nil) != (tt.expectedPath == "") {
				t.Fatalf("config presence: got %v for path %q", cfg, path)
			}
			if cfg != nil && !reflect.DeepEqual(cfg.Mode, tt.expectedMode) {
				t.Errorf("mode: got %v, want %v", cfg.Mode, tt.expectedMode)
			}
		})
	}
}

// parseFlags returns a flag set with all CLI flags registered, parsed from args.
func parseFlags(t *testing.T, args ...string) *pflag.FlagSet {
	t.Helper()
	cmd := newRootCmd()
	if err := cmd.ParseFlags(args); err != nil {
		t.Fatalf("failed to parse flags %v: %v", args, err)
	}
	return cmd.Flags()
}

func Test_resolveOptions(t *testing.T) {
	inputDir := t.TempDir()
	allSections, err := computeSectionDifference(defaultSections, "")
	if err != nil {
		t.Fatalf("failed to compute default sections: %v", err)
	}
	withoutUDFs, err := computeSectionDifference(defaultSections, "udfs")
	if err != nil {
		t.Fatalf("failed to compute sections: %v", err)
	}

	defaults := settings{
		input:  "in",
		output: "README.md",
		opts:   types.Options{Sections: allSections, Mode: types.ModeAuto, Format: types.FormatMarkdown, Engine: types.EngineAuto, Pattern: defaultPattern},
	}
	with := func(f func(s *settings)) settings {
		s := defaults
		f(&s)
		return s
	}

	tests := []struct {
		name          string
		args          []string
		cfg           *fileConfig
		expected      settings
		expectedError error
		// expectedFailure is for errors without a sentinel (an invalid section is a plain error).
		expectedFailure bool
	}{
		{name: "flags_only_defaults", args: []string{"-i", "in"}, cfg: nil, expected: defaults},
		{name: "empty_config_defaults", args: []string{"-i", "in"}, cfg: &fileConfig{}, expected: defaults},
		{
			name: "config_overrides_default",
			args: []string{"-i", "in"},
			cfg: &fileConfig{
				Output: strPtr("out.md"), Mode: strPtr("inject"), Pattern: strPtr("*.bicep"),
				ShowAllDecorators: boolPtr(true), NoTitle: boolPtr(true), Verbose: boolPtr(true),
			},
			expected: with(func(s *settings) {
				s.output = "out.md"
				s.opts.Mode = types.ModeInject
				s.opts.Pattern = "*.bicep"
				s.opts.ShowAllDecorators, s.opts.NoTitle, s.opts.Verbose = true, true, true
			}),
		},
		{
			name: "flag_overrides_config",
			args: []string{"-i", "flag_in", "-o", "flag_out.md", "--mode", "replace", "--pattern", "main.bicep"},
			cfg:  &fileConfig{Input: strPtr("cfg_in"), Output: strPtr("cfg_out.md"), Mode: strPtr("inject"), Pattern: strPtr("*.bicep")},
			expected: with(func(s *settings) {
				s.input, s.output = "flag_in", "flag_out.md"
				s.opts.Mode = types.ModeReplace
				s.opts.Pattern, s.opts.PatternExplicit = defaultPattern, true
			}),
		},
		{
			name:     "explicit_false_flag_overrides_config_true",
			args:     []string{"-i", "in", "--verbose=false", "--no-title=false"},
			cfg:      &fileConfig{Verbose: boolPtr(true), NoTitle: boolPtr(true)},
			expected: defaults,
		},
		{
			name:     "config_input_used",
			args:     nil,
			cfg:      &fileConfig{Input: strPtr("in")},
			expected: defaults,
		},
		{
			name: "config_input_file_defaults_output_next_to_it",
			args: nil,
			cfg:  &fileConfig{Input: strPtr(filepath.Join("sub", "main.bicep"))},
			expected: with(func(s *settings) {
				s.input, s.output = filepath.Join("sub", "main.bicep"), filepath.Join("sub", "README.md")
			}),
		},
		{
			name: "config_input_directory_keeps_default_output",
			args: nil,
			cfg:  &fileConfig{Input: strPtr(inputDir)},
			expected: with(func(s *settings) {
				s.input = inputDir
			}),
		},
		{
			name: "config_input_with_output_flag",
			args: []string{"-o", "out.md"},
			cfg:  &fileConfig{Input: strPtr(filepath.Join("sub", "main.bicep"))},
			expected: with(func(s *settings) {
				s.input, s.output = filepath.Join("sub", "main.bicep"), "out.md"
			}),
		},
		{
			name: "config_input_with_config_output",
			args: nil,
			cfg:  &fileConfig{Input: strPtr(filepath.Join("sub", "main.bicep")), Output: strPtr("docs.md")},
			expected: with(func(s *settings) {
				s.input, s.output = filepath.Join("sub", "main.bicep"), "docs.md"
			}),
		},
		{
			name: "flag_input_with_config_keeps_default_output",
			args: []string{"-i", filepath.Join("flag", "main.bicep")},
			cfg:  &fileConfig{Input: strPtr(filepath.Join("sub", "main.bicep"))},
			expected: with(func(s *settings) {
				s.input = filepath.Join("flag", "main.bicep")
			}),
		},
		{
			name: "check_is_flag_only",
			args: []string{"-i", "in", "--check"},
			cfg:  &fileConfig{},
			expected: with(func(s *settings) {
				s.opts.Check = true
			}),
		},
		{
			name: "config_pattern_is_not_explicit",
			args: []string{"-i", "in"},
			cfg:  &fileConfig{Pattern: strPtr("*.module.bicep")},
			expected: with(func(s *settings) {
				s.opts.Pattern = "*.module.bicep"
			}),
		},
		{
			name: "flag_pattern_is_explicit",
			args: []string{"-i", "in", "--pattern", "*.bicep"},
			cfg:  &fileConfig{},
			expected: with(func(s *settings) {
				s.opts.Pattern, s.opts.PatternExplicit = "*.bicep", true
			}),
		},
		{
			name: "config_include_sections",
			args: []string{"-i", "in"},
			cfg:  &fileConfig{IncludeSections: []string{"resources", "parameters"}},
			expected: with(func(s *settings) {
				s.opts.Sections = []types.Section{types.ResourcesSection, types.ParametersSection}
			}),
		},
		{
			name:     "config_exclude_sections",
			args:     []string{"-i", "in"},
			cfg:      &fileConfig{ExcludeSections: []string{"udfs"}},
			expected: with(func(s *settings) { s.opts.Sections = withoutUDFs }),
		},
		{
			name: "flag_include_overrides_config_include",
			args: []string{"-i", "in", "-I", "outputs"},
			cfg:  &fileConfig{IncludeSections: []string{"resources"}},
			expected: with(func(s *settings) {
				s.opts.Sections = []types.Section{types.OutputsSection}
			}),
		},
		{
			name:     "flag_exclude_overrides_config_include",
			args:     []string{"-i", "in", "-E", "udfs"},
			cfg:      &fileConfig{IncludeSections: []string{"resources"}},
			expected: with(func(s *settings) { s.opts.Sections = withoutUDFs }),
		},
		{
			name: "flag_include_overrides_config_exclude",
			args: []string{"-i", "in", "-I", "resources"},
			cfg:  &fileConfig{ExcludeSections: []string{"udfs"}},
			expected: with(func(s *settings) {
				s.opts.Sections = []types.Section{types.ResourcesSection}
			}),
		},
		{
			name:     "flag_include_ignores_both_config_keys",
			args:     []string{"-i", "in", "-I", defaultSections},
			cfg:      &fileConfig{IncludeSections: []string{"resources"}, ExcludeSections: []string{"udfs"}},
			expected: defaults,
		},
		{
			name:          "config_include_and_exclude_conflict",
			args:          []string{"-i", "in"},
			cfg:           &fileConfig{IncludeSections: []string{"resources"}, ExcludeSections: []string{"udfs"}},
			expectedError: ErrIncludeExcludeConflict,
		},
		{
			name:          "flags_include_and_exclude_conflict",
			args:          []string{"-i", "in", "-I", "resources", "-E", "udfs"},
			cfg:           nil,
			expectedError: ErrIncludeExcludeConflict,
		},
		{
			name:     "flags_default_include_with_exclude_allowed",
			args:     []string{"-i", "in", "-I", defaultSections, "-E", "udfs"},
			cfg:      nil,
			expected: with(func(s *settings) { s.opts.Sections = withoutUDFs }),
		},
		{
			name:            "invalid_config_section",
			args:            []string{"-i", "in"},
			cfg:             &fileConfig{IncludeSections: []string{"bogus"}},
			expectedFailure: true,
		},
		{
			name:          "invalid_config_mode",
			args:          []string{"-i", "in"},
			cfg:           &fileConfig{Mode: strPtr("append")},
			expectedError: types.ErrInvalidMode,
		},
		{
			name:          "invalid_flag_mode",
			args:          []string{"-i", "in", "--mode", "append"},
			cfg:           nil,
			expectedError: types.ErrInvalidMode,
		},
		{
			name:     "config_engine",
			args:     []string{"-i", "in"},
			cfg:      &fileConfig{Engine: strPtr("build")},
			expected: with(func(s *settings) { s.opts.Engine = types.EngineBuild }),
		},
		{
			name:     "flag_engine_overrides_config",
			args:     []string{"-i", "in", "--engine", "jsonrpc"},
			cfg:      &fileConfig{Engine: strPtr("build")},
			expected: with(func(s *settings) { s.opts.Engine = types.EngineJSONRPC }),
		},
		{
			name:          "invalid_config_engine",
			args:          []string{"-i", "in"},
			cfg:           &fileConfig{Engine: strPtr("docker")},
			expectedError: types.ErrInvalidEngine,
		},
		{
			name:          "invalid_flag_engine",
			args:          []string{"-i", "in", "--engine", "docker"},
			cfg:           nil,
			expectedError: types.ErrInvalidEngine,
		},
		{name: "missing_input", args: nil, cfg: &fileConfig{}, expectedError: ErrMissingInput},
		{name: "empty_config_input", args: nil, cfg: &fileConfig{Input: strPtr("")}, expectedError: ErrMissingInput},
		{name: "missing_input_no_config", args: nil, cfg: nil, expectedError: ErrMissingInput},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := resolveOptions(parseFlags(t, tt.args...), tt.cfg)
			if tt.expectedFailure {
				if err == nil {
					t.Fatal("expected an error, got nil")
				}
				return
			}
			if !errors.Is(err, tt.expectedError) {
				t.Fatalf("error: got %v, want %v", err, tt.expectedError)
			}
			if err == nil && !reflect.DeepEqual(got, tt.expected) {
				t.Errorf("settings:\n got  %+v\n want %+v", got, tt.expected)
			}
		})
	}
}

func Test_prepare(t *testing.T) {
	tests := []struct {
		name          string
		files         map[string]string // relative to the temp CWD
		args          []string
		expectedIn    string
		expectedOut   string
		expectedPath  string
		expectedMode  types.Mode
		expectedError error
	}{
		{
			name:         "autodiscovered_yaml",
			files:        map[string]string{".bicep-docs.yaml": "input: bicep\nmode: inject\n"},
			expectedIn:   "bicep",
			expectedOut:  "README.md",
			expectedPath: ".bicep-docs.yaml",
			expectedMode: types.ModeInject,
		},
		{
			name:         "autodiscovered_yml",
			files:        map[string]string{".bicep-docs.yml": "input: bicep\n"},
			expectedIn:   "bicep",
			expectedOut:  "README.md",
			expectedPath: ".bicep-docs.yml",
			expectedMode: types.ModeAuto,
		},
		{
			name:         "flag_overrides_discovered_config",
			files:        map[string]string{".bicep-docs.yaml": "input: bicep\nmode: inject\n"},
			args:         []string{"-i", "other", "--mode", "replace"},
			expectedIn:   "other",
			expectedOut:  "README.md",
			expectedPath: ".bicep-docs.yaml",
			expectedMode: types.ModeReplace,
		},
		{
			name:         "explicit_config_long_flag",
			files:        map[string]string{"custom.yaml": "input: bicep\n"},
			args:         []string{"--config", "custom.yaml"},
			expectedIn:   "bicep",
			expectedOut:  "README.md",
			expectedPath: "custom.yaml",
			expectedMode: types.ModeAuto,
		},
		{
			name:         "explicit_config_short_flag_takes_precedence_over_discovery",
			files:        map[string]string{".bicep-docs.yaml": "input: discovered\n", "custom.yaml": "input: explicit\n"},
			args:         []string{"-c", "custom.yaml"},
			expectedIn:   "explicit",
			expectedOut:  "README.md",
			expectedPath: "custom.yaml",
			expectedMode: types.ModeAuto,
		},
		{
			name:         "explicit_config_relative_paths",
			files:        map[string]string{"conf/cfg.yaml": "input: bicep\noutput: docs/OUT.md\n"},
			args:         []string{"-c", "conf/cfg.yaml"},
			expectedIn:   filepath.Join("conf", "bicep"),
			expectedOut:  filepath.Join("conf", "docs", "OUT.md"),
			expectedPath: filepath.Join("conf", "cfg.yaml"),
			expectedMode: types.ModeAuto,
		},
		{
			name:         "config_input_file_default_output_next_to_input",
			files:        map[string]string{"conf/cfg.yaml": "input: src/main.bicep\n"},
			args:         []string{"-c", "conf/cfg.yaml"},
			expectedIn:   filepath.Join("conf", "src", "main.bicep"),
			expectedOut:  filepath.Join("conf", "src", "README.md"),
			expectedPath: filepath.Join("conf", "cfg.yaml"),
			expectedMode: types.ModeAuto,
		},
		{
			name:         "config_input_directory_default_output_unchanged",
			files:        map[string]string{"conf/cfg.yaml": "input: src\n", "conf/src/main.bicep": ""},
			args:         []string{"-c", "conf/cfg.yaml"},
			expectedIn:   filepath.Join("conf", "src"),
			expectedOut:  "README.md",
			expectedPath: filepath.Join("conf", "cfg.yaml"),
			expectedMode: types.ModeAuto,
		},
		{
			name:         "config_input_file_with_output_flag",
			files:        map[string]string{"conf/cfg.yaml": "input: src/main.bicep\n"},
			args:         []string{"-c", "conf/cfg.yaml", "-o", "docs/OUT.md"},
			expectedIn:   filepath.Join("conf", "src", "main.bicep"),
			expectedOut:  filepath.Join("docs", "OUT.md"),
			expectedPath: filepath.Join("conf", "cfg.yaml"),
			expectedMode: types.ModeAuto,
		},
		{
			name:         "config_empty_output_is_not_set",
			files:        map[string]string{"conf/cfg.yaml": "input: src/main.bicep\noutput: \"\"\n"},
			args:         []string{"-c", "conf/cfg.yaml"},
			expectedIn:   filepath.Join("conf", "src", "main.bicep"),
			expectedOut:  filepath.Join("conf", "src", "README.md"),
			expectedPath: filepath.Join("conf", "cfg.yaml"),
			expectedMode: types.ModeAuto,
		},
		{
			name:         "config_empty_output_with_directory_input",
			files:        map[string]string{"conf/cfg.yaml": "input: src\noutput: \"\"\n", "conf/src/main.bicep": ""},
			args:         []string{"-c", "conf/cfg.yaml"},
			expectedIn:   filepath.Join("conf", "src"),
			expectedOut:  "README.md",
			expectedPath: filepath.Join("conf", "cfg.yaml"),
			expectedMode: types.ModeAuto,
		},
		{
			name:          "config_empty_input",
			files:         map[string]string{".bicep-docs.yaml": "input: \"\"\n"},
			expectedError: ErrMissingInput,
		},
		{name: "explicit_config_missing", args: []string{"-c", "nope.yaml", "-i", "in"}, expectedError: ErrConfigNotFound},
		{
			name:          "invalid_discovered_config",
			files:         map[string]string{".bicep-docs.yaml": "colour: red\n"},
			args:          []string{"-i", "in"},
			expectedError: ErrInvalidConfig,
		},
		{name: "no_config_no_input", expectedError: ErrMissingInput},
		{
			name:          "config_without_input",
			files:         map[string]string{".bicep-docs.yaml": "mode: inject\n"},
			expectedError: ErrMissingInput,
		},
		{
			name:         "no_config_flags_only",
			args:         []string{"-i", "in"},
			expectedIn:   "in",
			expectedOut:  "README.md",
			expectedMode: types.ModeAuto,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, content := range tt.files {
				path := filepath.Join(dir, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
					t.Fatalf("failed to create directory: %v", err)
				}
				writeFixture(t, path, content)
			}
			t.Chdir(dir)

			s, path, err := prepare(parseFlags(t, tt.args...))
			if !errors.Is(err, tt.expectedError) {
				t.Fatalf("error: got %v, want %v", err, tt.expectedError)
			}
			if err != nil {
				return
			}
			// Paths given on the command line are kept as typed (with '/'), so compare them in their cleaned form.
			if filepath.Clean(s.input) != filepath.Clean(tt.expectedIn) || filepath.Clean(s.output) != filepath.Clean(tt.expectedOut) {
				t.Errorf("paths: got (%q, %q), want (%q, %q)", s.input, s.output, tt.expectedIn, tt.expectedOut)
			}
			if filepath.Clean(path) != filepath.Clean(tt.expectedPath) {
				t.Errorf("config path: got %q, want %q", path, tt.expectedPath)
			}
			// The title of the documentation is relative to the directory of the config file, if there is one.
			wantTitleBase := ""
			if tt.expectedPath != "" {
				wantTitleBase = filepath.Dir(tt.expectedPath)
			}
			if filepath.Clean(s.opts.TitleBase) != filepath.Clean(wantTitleBase) {
				t.Errorf("title base: got %q, want %q", s.opts.TitleBase, wantTitleBase)
			}
			if s.opts.Mode != tt.expectedMode {
				t.Errorf("mode: got %q, want %q", s.opts.Mode, tt.expectedMode)
			}
		})
	}
}
