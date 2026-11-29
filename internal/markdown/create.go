/*
Package markdown provides functionality to create a Markdown file from a Bicep template.
*/
package markdown

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/christosgalano/bicep-docs/internal/types"
)

// ErrNilTemplate is returned when a nil template is passed for rendering.
var ErrNilTemplate = errors.New("invalid template (nil)")

// CreateFile creates or updates a file with the specified filename using the provided template.
// How the generated Markdown is combined with existing content is controlled by opts.Mode
// (see renderOutput): replace overwrites, inject only touches the region between the markers.
// If the resulting content equals the current file content, no changes are made.
// The options control verbosity, the sections to include, the decorator columns and the top-level title.
// A nil opts is treated as the zero Options.
// Returns an error if any operation fails; on malformed markers the file is left untouched.
func CreateFile(filename string, template *types.Template, opts *types.Options) error {
	if opts == nil {
		opts = &types.Options{}
	}
	output, fileExists, changed, err := render(filename, template, opts)
	if err != nil {
		return err
	}

	// Check if file needs to be updated
	if !changed {
		if opts.Verbose {
			fmt.Printf("No changes to %s\n", filename)
		}
		return nil
	}

	if err := writeFile(filename, output); err != nil {
		return err
	}

	// Print message to stdout
	if opts.Verbose {
		if fileExists {
			fmt.Printf("Updated %s\n", filename)
		} else {
			fmt.Printf("Created %s\n", filename)
		}
	}

	return nil
}

// Render computes the exact content CreateFile would write to filename, without writing anything.
// It honours the same options as CreateFile (mode, title, sections, decorators).
// The changed result is true when filename is missing or its current content differs from the returned content.
// A nil opts is treated as the zero Options.
// Returns an error if the template is nil, the file cannot be read or the existing markers are malformed.
func Render(filename string, template *types.Template, opts *types.Options) (content string, changed bool, err error) {
	if opts == nil {
		opts = &types.Options{}
	}
	content, _, changed, err = render(filename, template, opts)
	return content, changed, err
}

// render is the shared implementation of CreateFile and Render; it additionally reports whether the file exists.
// The opts must not be nil.
func render(filename string, template *types.Template, opts *types.Options) (output string, fileExists, changed bool, err error) {
	if template == nil {
		return "", false, false, ErrNilTemplate
	}

	// Read the existing file, if any
	fileExists, fileContent, err := readExisting(filename)
	if err != nil {
		return "", false, false, err
	}

	generated, err := Generate(template, opts)
	if err != nil {
		return "", false, false, err
	}

	// Combine the generated content with the existing content; JSON has no markers and is written as is.
	output = generated
	if opts.Format != types.FormatJSON {
		output, err = renderOutput(fileContent, fileExists, generated, opts.Mode)
		if err != nil {
			return "", false, false, fmt.Errorf("%s: %w", filename, err)
		}
	}

	return output, fileExists, !fileExists || fileContent != output, nil
}

// readExisting reports whether filename exists (and is not a directory) and returns its content.
func readExisting(filename string) (exists bool, content string, err error) {
	exists, err = checkFileExists(filename)
	if err != nil || !exists {
		return false, "", err
	}
	content, err = readFileContent(filename)
	if err != nil {
		return false, "", err
	}
	return true, content, nil
}

// writeFile creates or truncates filename and writes content to it.
func writeFile(filename, content string) error {
	file, err := os.Create(filename)
	if err != nil {
		return fmt.Errorf("failed to create file: %w", err)
	}
	defer file.Close()

	if _, err = file.WriteString(content); err != nil {
		return fmt.Errorf("failed to write to file: %w", err)
	}
	return nil
}

// Generate returns the documentation of the template as the options select it (the format, or a custom template)
// before it is combined with the content of an output file: Markdown with LF line endings, or JSON.
// A nil opts is treated as the zero Options.
// Returns an error if the template is nil, the options are inconsistent (see ValidateOptions),
// or the custom template cannot be parsed or executed.
func Generate(template *types.Template, opts *types.Options) (string, error) {
	if template == nil {
		return "", ErrNilTemplate
	}
	if opts == nil {
		opts = &types.Options{}
	}
	if err := ValidateOptions(opts); err != nil {
		return "", err
	}

	if opts.Format == types.FormatJSON || opts.Template != "" {
		doc, err := BuildDocument(template, opts)
		if err != nil {
			return "", fmt.Errorf("failed to build document: %w", err)
		}
		if opts.Format == types.FormatJSON {
			return RenderJSON(doc)
		}
		return executeTemplate(opts.Template, doc)
	}

	var builder strings.Builder
	builder.Grow(estimateMarkdownSize(template, opts.Sections))
	if err := buildMarkdownString(&builder, template, opts); err != nil {
		return "", fmt.Errorf("failed to build Markdown string: %w", err)
	}
	return builder.String(), nil
}

func buildMarkdownString(builder *strings.Builder, template *types.Template, opts *types.Options) error {
	// Template metadata
	if !opts.NoTitle {
		fmt.Fprintf(builder, "# %s\n\n", templateTitle(template, opts.TitleBase))
	}

	// Create a mapping between the section enum and the corresponding markdown function
	// Each function will be called in turn to generate a specific section of the markdown file.
	// The order of the functions in the slice determines the order of the sections in the markdown file.
	sectionMarkdownFunctions := map[types.Section]func(*types.Template, bool) (string, error){
		types.DescriptionSection: func(t *types.Template, _ bool) (string, error) {
			return generateDescriptionSection(t)
		},
		types.UsageSection: func(t *types.Template, _ bool) (string, error) {
			return generateUsageSection(t)
		},
		types.ModulesSection: func(t *types.Template, _ bool) (string, error) {
			return generateModulesSection(t)
		},
		types.ResourcesSection: func(t *types.Template, _ bool) (string, error) {
			return generateResourcesSection(t)
		},
		types.DependenciesSection: func(t *types.Template, _ bool) (string, error) {
			return generateDependenciesSection(t)
		},
		types.ExtensionsSection: func(t *types.Template, _ bool) (string, error) {
			return generateExtensionsSection(t)
		},
		types.ParametersSection: generateParametersSection,
		types.ParameterFilesSection: func(t *types.Template, _ bool) (string, error) {
			return generateParameterFilesSection(t)
		},
		types.UserDefinedDataTypesSection: generateUserDefinedDataTypesSection,
		types.UserDefinedFunctionsSection: generateUserDefinedFunctionsSection,
		types.VariablesSection:            generateVariablesSection,
		types.OutputsSection:              generateOutputsSection,
	}

	// Iterate over the sections slice and call the corresponding function for each section
	for _, section := range opts.Sections {
		if function, ok := sectionMarkdownFunctions[section]; ok {
			sectionContent, err := function(template, opts.ShowAllDecorators)
			if err != nil {
				return err
			}
			builder.WriteString(sectionContent)
			if sectionContent != "" {
				builder.WriteString("\n")
			}
		} else {
			return fmt.Errorf("invalid section: %s", section)
		}
	}

	// Trim trailing newlines and add a single newline at the end
	result := strings.TrimRight(builder.String(), "\n") + "\n"
	builder.Reset()
	builder.WriteString(result)

	return nil
}

// templateTitle returns the title of the documentation of a template: its metadata name if it has one,
// otherwise the path of the Bicep file (see titlePath).
func templateTitle(template *types.Template, titleBase string) string {
	if template.Metadata != nil && template.Metadata.Name != nil && *template.Metadata.Name != "" {
		return *template.Metadata.Name
	}
	return titlePath(template.FileName, titleBase)
}

// titlePath returns the path of the Bicep file as shown in the title, always with forward slashes: relative to
// base when base is set, so that the title does not depend on the working directory, and as given otherwise
// (or when no relative path can be computed).
func titlePath(fileName, base string) string {
	// Forward slashes keep titles identical across operating systems (e.g. --check on Linux CI
	// against documentation generated on Windows).
	fallback := filepath.ToSlash(fileName)
	if base == "" {
		return fallback
	}
	absFile, err := filepath.Abs(fileName)
	if err != nil {
		return fallback
	}
	absBase, err := filepath.Abs(base)
	if err != nil {
		return fallback
	}
	rel, err := filepath.Rel(absBase, absFile)
	if err != nil {
		return fallback
	}
	return filepath.ToSlash(rel)
}

// estimateMarkdownSize estimates the size of the markdown file based on the template content and sections.
//
//nolint:mnd,gocyclo // This function does some estimations based on the template content.
func estimateMarkdownSize(template *types.Template, sections []types.Section) int {
	baseSize := 500 // Start with a base size for the title and basic structure

	for _, section := range sections {
		switch section {
		case types.DescriptionSection:
			if template.Metadata != nil && template.Metadata.Description != nil {
				baseSize += len(*template.Metadata.Description) + 50 // Add description length plus some overhead
			}
		case types.UsageSection:
			baseSize += 150 + (len(template.Parameters) * 20) // Estimate based on number of parameters
		case types.ModulesSection:
			baseSize += len(template.Modules) * 100 // Estimate 100 characters per module
		case types.ResourcesSection:
			baseSize += len(template.Resources) * 150 // Estimate 150 characters per resource
		case types.DependenciesSection:
			if template.Graph != nil {
				baseSize += 100 + len(template.Graph.Edges)*80 // Estimate 80 characters per edge
			}
		case types.ExtensionsSection:
			baseSize += len(template.Extensions) * 50 // Estimate 50 characters per extension
		case types.ParametersSection:
			baseSize += len(template.Parameters) * 50 // Estimate 50 characters per parameter
		case types.ParameterFilesSection:
			baseSize += len(template.ParamFiles) * len(template.Parameters) * 30 // Estimate 30 characters per cell
		case types.UserDefinedDataTypesSection:
			baseSize += len(template.UserDefinedDataTypes) * 50 // Estimate 50 characters per user-defined type
		case types.UserDefinedFunctionsSection:
			baseSize += len(template.UserDefinedFunctions) * 40 // Estimate 40 characters per user-defined function
		case types.VariablesSection:
			baseSize += len(template.Variables) * 40 // Estimate 40 characters per variable
		case types.OutputsSection:
			baseSize += len(template.Outputs) * 50 // Estimate 50 characters per output
		}
	}

	return baseSize
}
