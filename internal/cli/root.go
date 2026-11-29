/*
Package cli provides a command-line interface (CLI) for the bicep-docs tool, utilizing cobra-cli.
*/
package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/christosgalano/bicep-docs/internal/types"
)

// CLI constants.
const (
	defaultOutput   = "README.md"
	defaultSections = "description,usage,modules,resources,dependencies,extensions,parameters,parameter-files,uddts,udfs,variables,outputs"
)

// rootCmd represents the base command when called without any subcommands.
var rootCmd = newRootCmd()

// newRootCmd builds the root command. The settings resolved in PreRunE (flags merged with the config file)
// are handed over to Run through a variable local to the command, not through package-level state.
func newRootCmd() *cobra.Command {
	var resolved settings

	cmd := &cobra.Command{
		Version: "v1.9.0",
		Use:     "bicep-docs",
		Short:   "bicep-docs is a command-line tool that generates documentation for Bicep templates.",
		Long: `bicep-docs is a command-line tool that generates documentation for Bicep templates.

It parses Bicep files or directories to produce Markdown documentation. For directories,
it processes all main.bicep files, creating README.md in each directory containing a main.bicep file.
For a single Bicep file, it generates the file given by --output (or the config file's output key). Without one,
the default is README.md in the current directory, or, if the input file comes from the config file, README.md
in the directory of that input file.

Settings can also be provided in a YAML config file (--config, or .bicep-docs.yaml / .bicep-docs.yml in
the current directory). Flags set on the command line take precedence over the config file, which takes
precedence over the defaults. Keys: input, output, mode, pattern, engine, include-sections, exclude-sections,
show-all-decorators, no-title, verbose (--check is command-line only). Relative input and output paths
in the config file are resolved against the directory of the config file. Setting --include-sections or
--exclude-sections on the command line replaces both section keys of the config file.

Use --pattern (directory input only) to select other files than main.bicep, e.g. --pattern '*.bicep'.
The pattern is a basename glob and only '.bicep' files are matched; hidden directories are skipped.
Each match gets a Markdown file next to it: README.md for main.bicep, otherwise <name>.md
(storage.module.bicep -> storage.module.md), so a README not generated from main.bicep is never overwritten.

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

Build engine (--engine):
  auto     use one long-lived 'bicep jsonrpc' process for all files, falling back to 'bicep build' (default)
  jsonrpc  like auto, but fail if the jsonrpc server cannot be started
  build    run 'bicep build' (or 'az bicep build') once per file
The Bicep binary is taken from the BICEP_DOCS_BICEP environment variable if set, otherwise from 'bicep' on the PATH,
otherwise from the binary managed by the Azure CLI (~/.azure/bin, or $AZURE_CONFIG_DIR/bin); without any of them,
only the build engine with 'az bicep build' is available.

Azure CLI or Bicep CLI need to be installed.
`,
		PreRunE: func(cmd *cobra.Command, _ []string) error {
			// Flag parsing has succeeded: errors from here on (config, validation) are not usage mistakes.
			cmd.SilenceUsage = true

			s, configPath, err := prepare(cmd.Flags())
			if err != nil {
				return err
			}
			if s.opts.Verbose && configPath != "" {
				fmt.Printf("Using config file %s\n", configPath)
			}
			resolved = s
			return nil
		},
		Run: func(_ *cobra.Command, _ []string) {
			if err := GenerateDocs(resolved.input, resolved.output, &resolved.opts); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
		},
	}

	registerFlags(cmd.Flags())
	return cmd
}

// Execute executes the root command.
func Execute() error {
	return rootCmd.Execute()
}

// registerFlags defines the CLI flags. Their values are read back by resolveOptions,
// after being merged with the config file.
func registerFlags(flags *pflag.FlagSet) {
	flags.StringP("input", "i", "", "input Bicep file or directory (required, here or in the config file)")
	flags.StringP(
		"output", "o", defaultOutput,
		"output Markdown file; ignored if input is a directory; "+
			"default: README.md in the current directory (in the input file's directory if the input comes from the config file)",
	)
	flags.StringP("config", "c", "", "config file (YAML); defaults to .bicep-docs.yaml or .bicep-docs.yml in the current directory, if present")
	flags.BoolP("verbose", "V", false, "verbose output")
	flags.StringP(
		"include-sections", "I", defaultSections,
		"comma-separated list of sections to include in the output, order matters",
	)
	flags.StringP(
		"exclude-sections", "E", "",
		"comma-separated list of sections to exclude from the default output; "+
			"available sections: description, usage, modules, resources, dependencies, extensions, parameters, parameter-files, uddts, udfs, variables, outputs",
	)
	flags.Bool("show-all-decorators", false, "show all decorator columns (exportable, constraints) in the output tables")
	flags.String(
		"mode", string(types.ModeAuto),
		"how to write the output file: auto (inject if markers are present, otherwise replace), "+
			"replace (overwrite the file), inject (update only the content between the "+
			"<!-- BEGIN_BICEP_DOCS --> and <!-- END_BICEP_DOCS --> markers)",
	)
	flags.String(
		"engine", string(types.EngineAuto),
		"how Bicep files are compiled: auto (one long-lived 'bicep jsonrpc' process, falling back to 'bicep build'), "+
			"jsonrpc (fail if the jsonrpc server cannot be started), build (one 'bicep build' or 'az bicep build' per file); "+
			"the Bicep binary can be set with the BICEP_DOCS_BICEP environment variable",
	)
	flags.Bool("no-title", false, "omit the top-level title (# <name>) from the generated documentation")
	flags.Bool("check", false, "do not write anything; exit with code 1 and list the files that are missing or out of date")
	flags.String(
		"pattern", defaultPattern,
		"basename glob selecting the Bicep files to document when input is a directory (e.g. '*.bicep', '*.module.bicep'); "+
			"only '.bicep' files are matched; invalid with a file input",
	)
}
