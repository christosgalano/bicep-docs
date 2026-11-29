package types

import (
	"errors"
	"testing"
)

func TestParseSectionFromString(t *testing.T) {
	tests := []struct {
		name           string
		input          string
		expectedResult Section
		expectedError  error
	}{
		{name: "description", input: "description", expectedResult: DescriptionSection},
		{name: "usage", input: "usage", expectedResult: UsageSection},
		{name: "modules", input: "modules", expectedResult: ModulesSection},
		{name: "resources", input: "resources", expectedResult: ResourcesSection},
		{name: "dependencies", input: "dependencies", expectedResult: DependenciesSection},
		{name: "parameter_files", input: "parameter-files", expectedResult: ParameterFilesSection},
		{name: "parameter_files_case_insensitive", input: "Parameter-Files", expectedResult: ParameterFilesSection},
		{name: "extensions", input: "extensions", expectedResult: ExtensionsSection},
		{name: "extensions_case_insensitive", input: "Extensions", expectedResult: ExtensionsSection},
		{name: "parameters", input: "parameters", expectedResult: ParametersSection},
		{name: "uddts", input: "uddts", expectedResult: UserDefinedDataTypesSection},
		{name: "udfs", input: "udfs", expectedResult: UserDefinedFunctionsSection},
		{name: "variables", input: "variables", expectedResult: VariablesSection},
		{name: "outputs", input: "outputs", expectedResult: OutputsSection},
		{name: "invalid_section", input: "unknown", expectedResult: "", expectedError: ErrInvalidSection},
		{name: "empty_section", input: "", expectedResult: "", expectedError: ErrInvalidSection},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseSectionFromString(tt.input)
			if !errors.Is(err, tt.expectedError) {
				t.Errorf("error: got %v, want %v", err, tt.expectedError)
			}
			if got != tt.expectedResult {
				t.Errorf("result: got %q, want %q", got, tt.expectedResult)
			}
		})
	}
}

func TestParseSectionFromString_errorMessage(t *testing.T) {
	_, err := ParseSectionFromString("bogus")
	if err == nil || err.Error() != `invalid section: "bogus"` {
		t.Errorf("error: got %v, want %q", err, `invalid section: "bogus"`)
	}
}
