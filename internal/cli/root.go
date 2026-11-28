/*
Package cli provides a command-line interface (CLI) for the bicep-docs tool, utilizing cobra-cli.
*/
package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/christosgalano/bicep-docs/internal/types"
)

// CLI flags.
var (
	input             string
	output            string
	verbose           bool
	includeSections   string
	excludeSections   string
	showAllDecorators bool
	mode              string
	noTitle           bool
	check             bool
	pattern           string
)

// CLI variables.
var (
	sections   []types.Section
	parsedMode types.Mode
	patternSet bool // whether --pattern was given explicitly (set in PreRunE)
)

// CLI constants.
const (
	defaultSections = "description,usage,modules,resources,parameters,uddts,udfs,variables,outputs"
)

// rootCmd represents the base command when called without any subcommands.
var rootCmd = &cobra.Command{
	Version: "v1.8.0",
	Use:     "bicep-docs",
	Short:   "bicep-docs is a command-line tool that generates documentation for Bicep templates.",
	Long: `bicep-docs is a command-line tool that generates documentation for Bicep templates.

It parses Bicep files or directories to produce Markdown documentation. For directories,
it processes all main.bicep files, creating README.md in each directory containing a main.bicep file.
For single Bicep files, it generates a README.md in the same directory unless an output path is specified.

Use --pattern (directory input only) to select other files than main.bicep, e.g. --pattern '*.bicep'.
The pattern is a basename glob and only '.bicep' files are matched; hidden directories are skipped.
Each match gets a Markdown file next to it: README.md for main.bicep or when it is the only match in its
directory, otherwise <name>.md (storage.module.bicep -> storage.module.md).

Output modes (--mode):
  auto     inject if the existing file contains the markers below, otherwise replace (default)
  replace  overwrite the whole file with the generated documentation
  inject   update only the content between the markers, keeping everything else untouched;
           if the file has no markers, a marked block is appended; if it is missing, it is created

Markers (must appear exactly once each, BEGIN before END):
  <!-- BEGIN_BICEP_DOCS -->
  <!-- END_BICEP_DOCS -->

Malformed markers are reported as an error and the file is left untouched.
Use --no-title to omit the top-level "# <name>" heading from the generated documentation.

Use --check to verify that the documentation is up to date without writing anything: every
out-of-date or missing file is listed on stderr and the exit code is 1 (useful in CI).

Azure CLI or Bicep CLI need to be installed.
`,
	//revive:disable:unused-parameter
	Run: func(cmd *cobra.Command, args []string) {
		if err := GenerateDocs(input, output, currentOptions()); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	},
}

// currentOptions assembles the generation options from the parsed CLI flags.
//
// The pattern is only passed on when --pattern was set explicitly, so that GenerateDocs can reject it for file input.
func currentOptions() types.Options {
	explicitPattern := ""
	if patternSet {
		explicitPattern = pattern
	}
	return types.Options{
		Pattern:           explicitPattern,
		Verbose:           verbose,
		Sections:          sections,
		ShowAllDecorators: showAllDecorators,
		Mode:              parsedMode,
		NoTitle:           noTitle,
		Check:             check,
	}
}

// Execute executes the root command.
func Execute() error {
	return rootCmd.Execute()
}

// init initializes the root command.
func init() {
	// input - required
	rootCmd.Flags().StringVarP(
		&input,
		"input",
		"i",
		"",
		"input Bicep file or directory",
	)
	if err := rootCmd.MarkFlagRequired("input"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	// output - optional
	rootCmd.Flags().StringVarP(
		&output,
		"output",
		"o",
		"README.md",
		"output Markdown file; ignored if input is a directory",
	)

	// verbose - optional
	rootCmd.Flags().BoolVarP(
		&verbose,
		"verbose",
		"V",
		false,
		"verbose output",
	)

	// include-sections - optional
	rootCmd.Flags().StringVarP(
		&includeSections,
		"include-sections",
		"I",
		defaultSections,
		"comma-separated list of sections to include in the output, order matters",
		// "available sections: description, usage, modules, resources, parameters, uddts, "+
		// "udfs, variables, outputs",
	)

	// exclude-sections - optional
	rootCmd.Flags().StringVarP(
		&excludeSections,
		"exclude-sections",
		"E",
		"",
		"comma-separated list of sections to exclude from the default output; "+
			"available sections: description, usage, modules, resources, parameters, uddts, udfs, variables, outputs",
	)

	// show-all-decorators - optional
	rootCmd.Flags().BoolVar(
		&showAllDecorators,
		"show-all-decorators",
		false,
		"show all decorator columns (exportable, constraints) in the output tables",
	)

	// mode - optional
	rootCmd.Flags().StringVar(
		&mode,
		"mode",
		string(types.ModeAuto),
		"how to write the output file: auto (inject if markers are present, otherwise replace), "+
			"replace (overwrite the file), inject (update only the content between the "+
			"<!-- BEGIN_BICEP_DOCS --> and <!-- END_BICEP_DOCS --> markers)",
	)

	// no-title - optional
	rootCmd.Flags().BoolVar(
		&noTitle,
		"no-title",
		false,
		"omit the top-level title (# <name>) from the generated documentation",
	)

	// check - optional
	rootCmd.Flags().BoolVar(
		&check,
		"check",
		false,
		"do not write anything; exit with code 1 and list the files that are missing or out of date",
	)

	// pattern - optional
	rootCmd.Flags().StringVar(
		&pattern,
		"pattern",
		defaultPattern,
		"basename glob selecting the Bicep files to document when input is a directory (e.g. '*.bicep', '*.module.bicep'); "+
			"only '.bicep' files are matched; invalid with a file input",
	)

	rootCmd.PreRunE = func(cmd *cobra.Command, args []string) error {
		patternSet = cmd.Flags().Changed("pattern")

		// Check for mutual exclusivity of include and exclude flags
		if includeSections != defaultSections && excludeSections != "" {
			return fmt.Errorf("include and exclude arguments cannot be provided simultaneously (even with default input for include)")
		}

		// Find the difference between include and exclude sections.
		// This will be the final list of sections to include in the output.
		var err error
		sections, err = computeSectionDifference(includeSections, excludeSections)
		if err != nil {
			return err
		}

		// Validate the output mode
		parsedMode, err = types.ParseMode(mode)
		if err != nil {
			return err
		}

		return nil
	}
}
