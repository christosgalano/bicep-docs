package cli

import (
	"testing"

	"github.com/spf13/cobra"

	"github.com/christosgalano/bicep-docs/internal/types"
)

func Test_rootCmd_flags(t *testing.T) {
	tests := []struct {
		name      string
		flag      string
		shorthand string
		defValue  string
	}{
		{name: "input", flag: "input", shorthand: "i", defValue: ""},
		{name: "output", flag: "output", shorthand: "o", defValue: "README.md"},
		{name: "config", flag: "config", shorthand: "c", defValue: ""},
		{name: "mode", flag: "mode", shorthand: "", defValue: string(types.ModeAuto)},
		{name: "format", flag: "format", shorthand: "", defValue: string(types.FormatMarkdown)},
		{name: "template", flag: "template", shorthand: "", defValue: ""},
		{name: "pattern", flag: "pattern", shorthand: "", defValue: defaultPattern},
		{name: "include_sections", flag: "include-sections", shorthand: "I", defValue: defaultSections},
		{name: "exclude_sections", flag: "exclude-sections", shorthand: "E", defValue: ""},
		{name: "no_title", flag: "no-title", shorthand: "", defValue: "false"},
		{name: "check", flag: "check", shorthand: "", defValue: "false"},
		{name: "verbose", flag: "verbose", shorthand: "V", defValue: "false"},
		{name: "show_all_decorators", flag: "show-all-decorators", shorthand: "", defValue: "false"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := rootCmd.Flags().Lookup(tt.flag)
			if f == nil {
				t.Fatalf("flag --%s not registered", tt.flag)
			}
			if f.DefValue != tt.defValue {
				t.Errorf("default: got %q, want %q", f.DefValue, tt.defValue)
			}
			if f.Shorthand != tt.shorthand {
				t.Errorf("shorthand: got %q, want %q", f.Shorthand, tt.shorthand)
			}
		})
	}
}

func Test_rootCmd_input_not_cobra_required(t *testing.T) {
	// The requirement is enforced after merging flags and config (see ErrMissingInput).
	f := rootCmd.Flags().Lookup("input")
	if f == nil {
		t.Fatal("flag --input not registered")
	}
	if _, required := f.Annotations[cobra.BashCompOneRequiredFlag]; required {
		t.Error("--input must not be marked required in cobra")
	}
}

func Test_defaultSections(t *testing.T) {
	const want = "description,usage,modules,resources,dependencies,extensions,parameters,parameter-files,uddts,udfs,variables,outputs"
	if defaultSections != want {
		t.Errorf("defaultSections = %q, want %q", defaultSections, want)
	}

	sections, err := computeSectionDifference(defaultSections, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(sections) != 12 || sections[4] != types.DependenciesSection || sections[5] != types.ExtensionsSection {
		t.Errorf("sections = %v, want dependencies after resources", sections)
	}
	if sections[7] != types.ParameterFilesSection || sections[6] != types.ParametersSection {
		t.Errorf("sections = %v, want parameter-files right after parameters", sections)
	}
}
