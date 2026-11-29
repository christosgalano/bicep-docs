package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/pflag"
	"go.yaml.in/yaml/v3"

	"github.com/christosgalano/bicep-docs/internal/markdown"
	"github.com/christosgalano/bicep-docs/internal/types"
)

var (
	// ErrConfigNotFound is returned when a config file requested with --config does not exist.
	ErrConfigNotFound = errors.New("config file not found")
	// ErrInvalidConfig is returned when a config file cannot be parsed or contains unknown keys or values of the wrong type.
	ErrInvalidConfig = errors.New("invalid config file")
	// ErrMissingInput is returned when neither the --input flag nor the config file provides an input.
	ErrMissingInput = errors.New("--input is required (flag or config file)")
	// ErrIncludeExcludeConflict is returned when both include and exclude sections are configured.
	ErrIncludeExcludeConflict = errors.New("include and exclude arguments cannot be provided simultaneously (even with default input for include)")
)

// configFileNames are the config files auto-discovered in the working directory, in order of precedence.
var configFileNames = []string{configFileYAML, configFileYML}

// Names of the config files that are auto-discovered.
const (
	configFileYAML = ".bicep-docs.yaml"
	configFileYML  = ".bicep-docs.yml"
)

// fileConfig mirrors the keys of a config file. A nil field means the key is absent.
// The CLI-only --check flag is deliberately not a key, so it is rejected as unknown.
type fileConfig struct {
	Input             *string  `yaml:"input"`
	Output            *string  `yaml:"output"`
	Mode              *string  `yaml:"mode"`
	Format            *string  `yaml:"format"`
	Template          *string  `yaml:"template"`
	Pattern           *string  `yaml:"pattern"`
	Engine            *string  `yaml:"engine"`
	IncludeSections   []string `yaml:"include-sections"`
	ExcludeSections   []string `yaml:"exclude-sections"`
	ShowAllDecorators *bool    `yaml:"show-all-decorators"`
	NoTitle           *bool    `yaml:"no-title"`
	Verbose           *bool    `yaml:"verbose"`
}

// settings are the fully resolved inputs of a run.
type settings struct {
	input  string
	output string
	opts   types.Options
}

// loadConfig reads and validates the config file at path and returns it with the path it was read from.
//
// If the file does not exist, it is an error wrapping ErrConfigNotFound when explicit is true
// (the user named it), and "no config" (nil, "", nil) otherwise.
// Relative input and output paths are resolved against the directory of the config file.
func loadConfig(path string, explicit bool) (*fileConfig, string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, "", fmt.Errorf("failed to read config file %s: %w", path, err)
		}
		if explicit {
			return nil, "", fmt.Errorf("%w: %s", ErrConfigNotFound, path)
		}
		return nil, "", nil
	}

	cfg, err := parseConfig(data)
	if err != nil {
		return nil, "", fmt.Errorf("%w %s: %w", ErrInvalidConfig, path, err)
	}
	cfg.resolvePaths(filepath.Dir(path))
	return cfg, path, nil
}

// parseConfig decodes data strictly: unknown keys and values of the wrong type are errors.
// An empty document is a valid, empty config.
func parseConfig(data []byte) (*fileConfig, error) {
	var cfg fileConfig
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if (cfg.IncludeSections != nil && len(cfg.IncludeSections) == 0) || (cfg.ExcludeSections != nil && len(cfg.ExcludeSections) == 0) {
		return nil, errors.New("include-sections and exclude-sections must not be empty lists")
	}
	return &cfg, nil
}

// resolvePaths makes relative input, output and template paths relative to dir (the config file's directory).
// An empty path means "not set", not the directory of the config file: an empty input stays empty
// (and is reported as missing) and an empty output or template is dropped, so that the default applies.
// The output "-" (stdout) is not a path and stays as it is.
func (c *fileConfig) resolvePaths(dir string) {
	if c.Output != nil && *c.Output == "" {
		c.Output = nil
	}
	if c.Template != nil && *c.Template == "" {
		c.Template = nil
	}
	for _, p := range []*string{c.Input, c.Output, c.Template} {
		if p != nil && *p != "" && *p != stdoutOutput && !filepath.IsAbs(*p) {
			*p = filepath.Join(dir, *p)
		}
	}
}

// discoverConfig looks for a config file in the current working directory (see configFileNames).
// It returns nil, "", nil if there is none.
func discoverConfig() (*fileConfig, string, error) {
	for _, name := range configFileNames {
		cfg, path, err := loadConfig(name, false)
		if err != nil || cfg != nil {
			return cfg, path, err
		}
	}
	return nil, "", nil
}

// prepare loads the config file (the one named by --config, or else a discovered one) and merges it with the flags.
// It also returns the path of the config file in use, or "" if there is none.
func prepare(flags *pflag.FlagSet) (settings, string, error) {
	var (
		cfg  *fileConfig
		path string
		err  error
	)
	if flags.Changed("config") {
		var configPath string
		if configPath, err = flags.GetString("config"); err != nil {
			return settings{}, "", err
		}
		cfg, path, err = loadConfig(configPath, true)
	} else {
		cfg, path, err = discoverConfig()
	}
	if err != nil {
		return settings{}, "", err
	}

	s, err := resolveOptions(flags, cfg)
	if err == nil && path != "" {
		// Titles are relative to the config file, whatever the working directory is.
		s.opts.TitleBase = filepath.Dir(path)
	}
	return s, path, err
}

// pick implements the precedence flag (when set explicitly) > config (when present) > flag default.
func pick[T any](flagChanged bool, flagValue T, cfgValue *T) T {
	if flagChanged || cfgValue == nil {
		return flagValue
	}
	return *cfgValue
}

// flagReader reads typed flag values, remembering the first error (only possible on a programming mistake).
type flagReader struct {
	flags *pflag.FlagSet
	err   error
}

func (r *flagReader) str(name string) string {
	v, err := r.flags.GetString(name)
	r.record(err)
	return v
}

func (r *flagReader) boolean(name string) bool {
	v, err := r.flags.GetBool(name)
	r.record(err)
	return v
}

func (r *flagReader) changed(name string) bool { return r.flags.Changed(name) }

func (r *flagReader) record(err error) {
	if err != nil && r.err == nil {
		r.err = err
	}
}

// resolveOptions merges the flags with the config file (which may be nil) into the settings of a run.
//
// Precedence: a flag set explicitly on the command line, then the config value, then the flag default.
// Sections are selected as a whole (see resolveSections); the section and mode validation applies to the merged result.
func resolveOptions(flags *pflag.FlagSet, cfg *fileConfig) (settings, error) {
	if cfg == nil {
		cfg = &fileConfig{}
	}
	r := &flagReader{flags: flags}

	s := settings{
		input:  pick(r.changed("input"), r.str("input"), cfg.Input),
		output: pick(r.changed("output"), r.str("output"), cfg.Output),
		opts: types.Options{
			Verbose:           pick(r.changed("verbose"), r.boolean("verbose"), cfg.Verbose),
			ShowAllDecorators: pick(r.changed("show-all-decorators"), r.boolean("show-all-decorators"), cfg.ShowAllDecorators),
			NoTitle:           pick(r.changed("no-title"), r.boolean("no-title"), cfg.NoTitle),
			Template:          pick(r.changed("template"), r.str("template"), cfg.Template),
			Check:             r.boolean("check"),
			Pattern:           pick(r.changed("pattern"), r.str("pattern"), cfg.Pattern),
			PatternExplicit:   r.changed("pattern"),
		},
	}

	mode := pick(r.changed("mode"), r.str("mode"), cfg.Mode)
	format := pick(r.changed("format"), r.str("format"), cfg.Format)
	engine := pick(r.changed("engine"), r.str("engine"), cfg.Engine)
	if r.err != nil {
		return settings{}, r.err
	}

	if s.input == "" {
		return settings{}, ErrMissingInput
	}

	var err error
	if s.opts.Format, err = types.ParseFormat(format); err != nil {
		return settings{}, err
	}
	if cfg.Output == nil && !r.changed("output") {
		s.output = defaultOutputFor(s.input, s.opts.Format, cfg.Input != nil && !r.changed("input"))
	}

	if s.opts.Sections, err = resolveSections(r, cfg); err != nil {
		return settings{}, err
	}
	if s.opts.Mode, err = types.ParseMode(mode); err != nil {
		return settings{}, err
	}
	if s.opts.Engine, err = types.ParseEngine(engine); err != nil {
		return settings{}, err
	}
	if err := markdown.ValidateOptions(&s.opts); err != nil {
		return settings{}, err
	}
	return s, nil
}

// defaultOutputFor returns the default output file of a run whose output is not set (flag or config):
// README.md, or <name>.docs.json for the JSON format (<name> is the file name of the input without ".bicep"),
// in the current directory. If the input comes from the config file (fromConfig), it is in the directory of the
// input file instead, so that a default output cannot overwrite a file elsewhere (such as the README.md in the
// repository root). A directory input ignores the output, so it keeps the plain default.
func defaultOutputFor(input string, format types.Format, fromConfig bool) string {
	name := defaultOutput
	if format == types.FormatJSON {
		name = strings.TrimSuffix(filepath.Base(input), bicepExtension) + jsonExtension
	}
	if info, err := os.Stat(input); err == nil && info.IsDir() {
		return defaultOutput
	}
	if !fromConfig {
		return name
	}
	return filepath.Join(filepath.Dir(input), name)
}

// resolveSections determines the final list of sections to include in the output.
//
// If either --include-sections or --exclude-sections is set explicitly, the command-line selection wins
// wholesale and both config keys are ignored. Otherwise the config selection applies.
// Include and exclude must not be given together: on the command line (an include other than the default
// plus an exclude) or in the config file (both keys).
func resolveSections(r *flagReader, cfg *fileConfig) ([]types.Section, error) {
	var include, exclude string
	switch {
	case r.changed("include-sections") || r.changed("exclude-sections"):
		include, exclude = r.str("include-sections"), r.str("exclude-sections")
		if r.err == nil && include != defaultSections && exclude != "" {
			return nil, ErrIncludeExcludeConflict
		}
	case cfg.IncludeSections != nil && cfg.ExcludeSections != nil:
		return nil, ErrIncludeExcludeConflict
	case cfg.IncludeSections != nil:
		include = strings.Join(cfg.IncludeSections, ",")
	case cfg.ExcludeSections != nil:
		include, exclude = defaultSections, strings.Join(cfg.ExcludeSections, ",")
	default:
		include = defaultSections
	}
	if r.err != nil {
		return nil, r.err
	}

	// The difference between include and exclude is the final list of sections to include in the output.
	return computeSectionDifference(include, exclude)
}
