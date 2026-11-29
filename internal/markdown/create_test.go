package markdown

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/christosgalano/bicep-docs/internal/types"
)

var (
	defaultSections = []types.Section{
		types.DescriptionSection,
		types.UsageSection,
		types.ModulesSection,
		types.ResourcesSection,
		types.DependenciesSection,
		types.ExtensionsSection,
		types.ParametersSection,
		types.ParameterFilesSection,
		types.UserDefinedDataTypesSection,
		types.UserDefinedFunctionsSection,
		types.VariablesSection,
		types.OutputsSection,
	}
)

func TestCreateFile(t *testing.T) {
	templateName := "test"
	templateDescription := "This is a test template."
	parameterDescription := "This is a test parameter."
	stringType := "string"
	positiveIntType := "#/definitions/positive_int"

	importedRef := "#/definitions/_1.sizeT"
	derivedItemsType := "resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.properties.networkAcls.ipRules[*]"

	basicTemplate := &types.Template{
		FileName: "test.bicep",
		Modules: []types.Module{
			{
				SymbolicName: "test_module",
				Source:       "./modules/test_module/main.bicep",
				Description:  "This is a test module.",
			},
		},
		Resources: []types.Resource{
			{
				SymbolicName: "test_resource",
				Type:         "Microsoft.Storage/storageAccounts",
				APIVersion:   "2023-01-01",
				Description:  "This is a test resource.",
			},
		},
		Parameters: []types.Parameter{
			{
				Name:         "test_parameter1",
				Type:         "string",
				DefaultValue: "test",
				Metadata: &types.Metadata{
					Description: &parameterDescription,
				},
			},
			{
				Name:         "test_parameter2",
				Type:         "object",
				DefaultValue: map[string]any{},
				Metadata: &types.Metadata{
					Description: &parameterDescription,
				},
			},
			{
				Name:         "test_parameter3",
				Type:         "object",
				DefaultValue: map[string]any{"key1": "value1"},
				Metadata: &types.Metadata{
					Description: &parameterDescription,
				},
			},
		},
		Variables: []types.Variable{
			{
				Name:        "test_variable",
				Description: "This is a test variable.",
			},
		},
		Outputs: []types.Output{
			{
				Name: "test_output",
				Type: "string",
				Metadata: &types.Metadata{
					Description: func() *string { s := "This is a test output."; return &s }(),
				},
			},
		},
		Metadata: &types.Metadata{
			Name:        &templateName,
			Description: &templateDescription,
		},
	}
	extendedTemplate := &types.Template{
		FileName: "test.bicep",
		Modules: []types.Module{
			{
				SymbolicName: "test_module",
				Source:       "./modules/test_module/main.bicep",
				Description:  "This is a test module.",
			},
		},
		Resources: []types.Resource{
			{
				SymbolicName: "test_resource",
				Type:         "Microsoft.Storage/storageAccounts",
				APIVersion:   "2023-01-01",
				Description:  "This is a test resource.",
			},
		},
		Parameters: []types.Parameter{
			{
				Name: "required",
				Type: "string",
				Metadata: &types.Metadata{
					Description: func() *string { s := "This is a required parameter."; return &s }(),
				},
			},
			{
				Name:     "nullable",
				Type:     "string",
				Nullable: true,
				Metadata: &types.Metadata{
					Description: func() *string { s := "This is a nullable parameter."; return &s }(),
				},
			},
			{
				Name:         "optional",
				Type:         "string",
				DefaultValue: "test",
				Metadata: &types.Metadata{
					Description: func() *string { s := "This is an optional parameter."; return &s }(),
				},
			},
			{
				Name:         "string_array",
				Type:         "array",
				Items:        func() *types.Items { i := &types.Items{Type: &stringType}; return i }(),
				DefaultValue: []string{},
				Metadata: &types.Metadata{
					Description: func() *string { s := "This is a string array parameter."; return &s }(),
				},
			},
			{
				Name:  "pint_array",
				Type:  "array",
				Items: func() *types.Items { i := &types.Items{Ref: &positiveIntType}; return i }(),
				Metadata: &types.Metadata{
					Description: func() *string { s := "This is a positive int custom type array parameter."; return &s }(),
				},
			},
			{
				Name: "simple_array",
				Type: "array",
				Metadata: &types.Metadata{
					Description: func() *string { s := "This is simple array parameter."; return &s }(),
				},
			},
		},
		UserDefinedDataTypes: []types.UserDefinedDataType{
			{
				Name: "pint",
				Type: positiveIntType,
				Metadata: &types.Metadata{
					Description: func() *string { s := "This is a user defined type (alias)."; return &s }(),
				},
			},
			{
				Name: "positive_int",
				Type: "int",
				Metadata: &types.Metadata{
					Description: func() *string { s := "This is a user defined type."; return &s }(),
				},
			},
			{
				Name: "string_array",
				Type: "array",
				Items: &types.Items{
					Type: &stringType,
				},
				Metadata: &types.Metadata{
					Description: func() *string { s := "This is a user defined type with array items."; return &s }(),
				},
			},
			{
				Name: "custom_type",
				Type: "object",
				Metadata: &types.Metadata{
					Description: func() *string { s := "This is a user defined type with properties."; return &s }(),
				},
				Properties: []types.UserDefinedDataTypeProperty{
					{
						Name: "property1",
						Type: "string",
						Metadata: &types.Metadata{
							Description: func() *string { s := "This is a property of a user defined type."; return &s }(),
						},
					},
					{
						Name: "property_2",
						Type: positiveIntType,
						Metadata: &types.Metadata{
							Description: func() *string { s := "This is another property of a user defined type which uses ref."; return &s }(),
						},
					},
					{
						Name: "property_3",
						Type: "array",
						Items: &types.Items{
							Ref: &positiveIntType,
						},
						Metadata: &types.Metadata{
							Description: func() *string { s := "This is a property of a user defined type with array items."; return &s }(),
						},
					},
				},
			},
		},
		UserDefinedFunctions: []types.UserDefinedFunction{
			{
				Name: "build_url",
				Output: types.Output{
					Type: stringType,
				},
				Metadata: &types.Metadata{
					Description: func() *string { s := "This is a user defined function."; return &s }(),
				},
			},
			{
				Name: "double",
				Output: types.Output{
					Type: positiveIntType,
				},
				Metadata: &types.Metadata{
					Description: func() *string { s := "This is a user defined function with uddts."; return &s }(),
				},
			},
			{
				Name: "get_string_array",
				Output: types.Output{
					Type: "array",
					Items: &types.Items{
						Type: &stringType,
					},
				},
				Metadata: &types.Metadata{
					Description: func() *string { s := "This is a user defined function with array items as output."; return &s }(),
				},
			},
		},
		Variables: []types.Variable{
			{
				Name:        "test_variable",
				Description: "This is a test variable.",
			},
		},
		Outputs: []types.Output{
			{
				Name: "pint",
				Type: positiveIntType,
				Metadata: &types.Metadata{
					Description: func() *string { s := "This is an output with uddt."; return &s }(),
				},
			},
			{
				Name: "pint_array",
				Type: "array",
				Items: &types.Items{
					Ref: &positiveIntType,
				},
				Metadata: &types.Metadata{
					Description: func() *string { s := "This is an output with uddt array items."; return &s }(),
				},
			},
		},
		Metadata: &types.Metadata{
			Name:        &templateName,
			Description: &templateDescription,
		},
	}

	type args struct {
		filename          string
		template          *types.Template
		showAllDecorators bool
	}
	tests := []struct {
		name      string
		args      args
		wantErr   bool
		checkFile string
	}{
		{
			name: "basic template",
			args: args{
				filename:          "basic.md",
				template:          basicTemplate,
				showAllDecorators: false,
			},
			wantErr:   false,
			checkFile: "./testdata/basic.md",
		},
		{
			name: "extended template",
			args: args{
				filename:          "extended.md",
				template:          extendedTemplate,
				showAllDecorators: false,
			},
			wantErr:   false,
			checkFile: "./testdata/extended.md",
		},
		{
			name: "multiline markup",
			args: args{
				filename: "multiline_markup.md",
				template: &types.Template{
					FileName: "test.bicep",
					Parameters: []types.Parameter{
						{
							Name: "storageAccountName",
							Type: "string",
							Metadata: &types.Metadata{
								Description: func() *string {
									s := "Storage account name restrictions:\n" +
										"- Storage account names must be between 3 and 24 characters in length and may contain numbers and lowercase letters only.\n" +
										"- Your storage account name must be unique within Azure. No two storage accounts can have the same name.\n"
									return &s
								}(),
							},
						},
					},
				},
				showAllDecorators: false,
			},
			wantErr:   false,
			checkFile: "./testdata/multiline_markup.md",
		},
		{
			name: "no name",
			args: args{
				filename: "no_name.md",
				template: &types.Template{
					FileName: "test.bicep",
					Metadata: &types.Metadata{
						Description: &templateDescription,
					},
				},
				showAllDecorators: false,
			},
			wantErr:   false,
			checkFile: "./testdata/no_name.md",
		},
		{
			name: "no description",
			args: args{
				filename: "no_description.md",
				template: &types.Template{
					FileName: "test.bicep",
					Metadata: &types.Metadata{
						Name: &templateName,
					},
				},
				showAllDecorators: false,
			},
			wantErr:   false,
			checkFile: "./testdata/no_description.md",
		},
		{
			name: "no metadata",
			args: args{
				filename: "no_metadata.md",
				template: &types.Template{
					FileName: "test.bicep",
				},
				showAllDecorators: false,
			},
			wantErr:   false,
			checkFile: "./testdata/no_metadata.md",
		},
		{
			name: "secure params and outputs",
			args: args{
				filename: "secure.md",
				template: &types.Template{
					FileName: "test.bicep",
					Parameters: []types.Parameter{
						{
							Name:   "adminPassword",
							Type:   "securestring",
							Secure: true,
							Metadata: &types.Metadata{
								Description: func() *string {
									s := "Admin password for the virtual machine."
									return &s
								}(),
							},
						},
						{
							Name:   "secretConfig",
							Type:   "secureObject",
							Secure: true,
							Metadata: &types.Metadata{
								Description: func() *string { s := "Secret configuration object."; return &s }(),
							},
						},
						{
							Name:         "location",
							Type:         "string",
							DefaultValue: "westus",
							Metadata: &types.Metadata{
								Description: func() *string {
									s := "Non-secure parameter for comparison."
									return &s
								}(),
							},
						},
					},
					Outputs: []types.Output{
						{
							Name:   "connectionString",
							Type:   "securestring",
							Secure: true,
							Metadata: &types.Metadata{
								Description: func() *string { s := "The generated connection string."; return &s }(),
							},
						},
						{
							Name:   "secretObject",
							Type:   "secureObject",
							Secure: true,
							Metadata: &types.Metadata{
								Description: func() *string { s := "The secret configuration output."; return &s }(),
							},
						},
						{
							Name: "region",
							Type: "string",
							Metadata: &types.Metadata{
								Description: func() *string { s := "Non-secure output for comparison."; return &s }(),
							},
						},
					},
				},
				showAllDecorators: false,
			},
			wantErr:   false,
			checkFile: "./testdata/secure.md",
		},
		{
			name: "sealed UDDTs",
			args: args{
				filename: "sealed.md",
				template: &types.Template{
					FileName: "test.bicep",
					Parameters: []types.Parameter{
						{
							Name: "config",
							Type: "#/definitions/SealedConfig",
							Metadata: &types.Metadata{
								Description: func() *string { s := "Parameter using the sealed type."; return &s }(),
							},
						},
						{
							Name: "openConfig",
							Type: "#/definitions/OpenConfig",
							Metadata: &types.Metadata{
								Description: func() *string { s := "Parameter using the open type."; return &s }(),
							},
						},
					},
					UserDefinedDataTypes: []types.UserDefinedDataType{
						{
							Name:   "SealedConfig",
							Type:   "object",
							Sealed: true,
							Metadata: &types.Metadata{
								Description: func() *string {
									s := "A sealed configuration type that does not allow extra properties."
									return &s
								}(),
							},
							Properties: []types.UserDefinedDataTypeProperty{
								{
									Name: "name",
									Type: "string",
									Metadata: &types.Metadata{
										Description: func() *string { s := "The name of the resource."; return &s }(),
									},
								},
								{
									Name: "value",
									Type: "int",
									Metadata: &types.Metadata{
										Description: func() *string { s := "The numeric value."; return &s }(),
									},
								},
							},
						},
						{
							Name: "OpenConfig",
							Type: "object",
							Metadata: &types.Metadata{
								Description: func() *string { s := "An unsealed type for comparison."; return &s }(),
							},
							Properties: []types.UserDefinedDataTypeProperty{
								{
									Name: "host",
									Type: "string",
									Metadata: &types.Metadata{
										Description: func() *string { s := "The host address."; return &s }(),
									},
								},
								{
									Name: "port",
									Type: "int",
									Metadata: &types.Metadata{
										Description: func() *string { s := "The port number."; return &s }(),
									},
								},
							},
						},
					},
				},
				showAllDecorators: false,
			},
			wantErr:   false,
			checkFile: "./testdata/sealed.md",
		},
		{
			name: "exportable UDDTs and UDFs",
			args: args{
				filename: "export.md",
				template: &types.Template{
					FileName: "test.bicep",
					Parameters: []types.Parameter{
						{
							Name: "config",
							Type: "#/definitions/ExportedConfig",
							Metadata: &types.Metadata{
								Description: func() *string { s := "Parameter using the exported type."; return &s }(),
							},
						},
						{
							Name: "settings",
							Type: "#/definitions/InternalConfig",
							Metadata: &types.Metadata{
								Description: func() *string { s := "Parameter using the internal type."; return &s }(),
							},
						},
					},
					UserDefinedDataTypes: []types.UserDefinedDataType{
						{
							Name: "ExportedConfig",
							Type: "object",
							Metadata: &types.Metadata{
								Description: func() *string { s := "An exported configuration type."; return &s }(),
								Export:      func() *bool { b := true; return &b }(),
							},
							Properties: []types.UserDefinedDataTypeProperty{
								{
									Name: "name",
									Type: "string",
									Metadata: &types.Metadata{
										Description: func() *string { s := "The resource name."; return &s }(),
									},
								},
								{
									Name: "value",
									Type: "int",
									Metadata: &types.Metadata{
										Description: func() *string { s := "The numeric value."; return &s }(),
									},
								},
							},
						},
						{
							Name: "InternalConfig",
							Type: "object",
							Metadata: &types.Metadata{
								Description: func() *string { s := "An internal type (not exported)."; return &s }(),
							},
							Properties: []types.UserDefinedDataTypeProperty{
								{
									Name: "host",
									Type: "string",
									Metadata: &types.Metadata{
										Description: func() *string { s := "The host address."; return &s }(),
									},
								},
								{
									Name: "port",
									Type: "int",
									Metadata: &types.Metadata{
										Description: func() *string { s := "The port number."; return &s }(),
									},
								},
							},
						},
					},
					UserDefinedFunctions: []types.UserDefinedFunction{
						{
							Name:   "buildUrl",
							Output: types.Output{Type: "string"},
							Metadata: &types.Metadata{
								Description: func() *string { s := "Exported function to build a URL."; return &s }(),
								Export:      func() *bool { b := true; return &b }(),
							},
						},
						{
							Name:   "double",
							Output: types.Output{Type: "int"},
							Metadata: &types.Metadata{
								Description: func() *string { s := "Internal function to double a value."; return &s }(),
							},
						},
					},
				},
				showAllDecorators: false,
			},
			wantErr:   false,
			checkFile: "./testdata/export.md",
		},
		{
			name: "exportable UDDTs and UDFs with show-all-decorators",
			args: args{
				filename: "export_all.md",
				template: &types.Template{
					FileName: "test.bicep",
					Parameters: []types.Parameter{
						{
							Name: "config",
							Type: "#/definitions/ExportedConfig",
							Metadata: &types.Metadata{
								Description: func() *string { s := "Parameter using the exported type."; return &s }(),
							},
						},
						{
							Name: "settings",
							Type: "#/definitions/InternalConfig",
							Metadata: &types.Metadata{
								Description: func() *string { s := "Parameter using the internal type."; return &s }(),
							},
						},
					},
					UserDefinedDataTypes: []types.UserDefinedDataType{
						{
							Name: "ExportedConfig",
							Type: "object",
							Metadata: &types.Metadata{
								Description: func() *string { s := "An exported configuration type."; return &s }(),
								Export:      func() *bool { b := true; return &b }(),
							},
							Properties: []types.UserDefinedDataTypeProperty{
								{
									Name: "name",
									Type: "string",
									Metadata: &types.Metadata{
										Description: func() *string { s := "The resource name."; return &s }(),
									},
								},
								{
									Name: "value",
									Type: "int",
									Metadata: &types.Metadata{
										Description: func() *string { s := "The numeric value."; return &s }(),
									},
								},
							},
						},
						{
							Name: "InternalConfig",
							Type: "object",
							Metadata: &types.Metadata{
								Description: func() *string { s := "An internal type (not exported)."; return &s }(),
							},
							Properties: []types.UserDefinedDataTypeProperty{
								{
									Name: "host",
									Type: "string",
									Metadata: &types.Metadata{
										Description: func() *string { s := "The host address."; return &s }(),
									},
								},
								{
									Name: "port",
									Type: "int",
									Metadata: &types.Metadata{
										Description: func() *string { s := "The port number."; return &s }(),
									},
								},
							},
						},
					},
					UserDefinedFunctions: []types.UserDefinedFunction{
						{
							Name:   "buildUrl",
							Output: types.Output{Type: "string"},
							Metadata: &types.Metadata{
								Description: func() *string { s := "Exported function to build a URL."; return &s }(),
								Export:      func() *bool { b := true; return &b }(),
							},
						},
						{
							Name:   "double",
							Output: types.Output{Type: "int"},
							Metadata: &types.Metadata{
								Description: func() *string { s := "Internal function to double a value."; return &s }(),
							},
						},
					},
				},
				showAllDecorators: true,
			},
			wantErr:   false,
			checkFile: "./testdata/export_all.md",
		},
		{
			name: "exportable variables with show-all-decorators",
			args: args{
				filename: "export_variables.md",
				template: &types.Template{
					FileName: "test.bicep",
					Variables: []types.Variable{
						{
							Name:        "namePrefix",
							Exportable:  true,
							Description: "A shared prefix used across resources.",
						},
						{
							Name:        "internalValue",
							Description: "An internal variable (not exported).",
						},
					},
				},
				showAllDecorators: true,
			},
			wantErr:   false,
			checkFile: "./testdata/export_variables.md",
		},
		{
			name: "conditional resources and modules",
			args: args{
				filename: "condition.md",
				template: &types.Template{
					FileName: "test.bicep",
					Modules: []types.Module{
						{
							SymbolicName: "conditional_module",
							Source:       "./modules/test_module/main.bicep",
							Condition:    "deploy",
							Description:  "This is a conditional module.",
						},
						{
							SymbolicName: "plain_module",
							Source:       "./modules/other/main.bicep",
							Description:  "This is a plain module.",
						},
					},
					Resources: []types.Resource{
						{
							SymbolicName: "conditional_resource",
							Type:         "Microsoft.Storage/storageAccounts",
							APIVersion:   "2023-01-01",
							Condition:    "deploy || force",
							Description:  "This is a conditional resource.",
						},
						{
							SymbolicName: "plain_resource",
							Type:         "Microsoft.Web/serverfarms",
							APIVersion:   "2022-09-01",
							Description:  "This is a plain resource.",
						},
					},
				},
				showAllDecorators: false,
			},
			wantErr:   false,
			checkFile: "./testdata/condition.md",
		},
		{
			name: "resource decorators",
			args: args{
				filename: "decorators.md",
				template: &types.Template{
					FileName: "test.bicep",
					Resources: []types.Resource{
						{
							SymbolicName: "retry_resource",
							Type:         "Microsoft.Storage/storageAccounts",
							APIVersion:   "2023-01-01",
							RetryOn:      "['ServerError', 'Conflict'], 3",
							Description:  "This is a resource with retry behavior.",
						},
						{
							SymbolicName:    "idempotent_resource",
							Type:            "Microsoft.Storage/storageAccounts",
							APIVersion:      "2023-01-01",
							OnlyIfNotExists: true,
							Description:     "This is a resource that is only created if it does not exist.",
						},
						{
							SymbolicName: "plain_resource",
							Type:         "Microsoft.Web/serverfarms",
							APIVersion:   "2022-09-01",
							Description:  "This is a plain resource.",
						},
					},
				},
				showAllDecorators: false,
			},
			wantErr:   false,
			checkFile: "./testdata/decorators.md",
		},
		{
			name: "existing resources",
			args: args{
				filename: "existing.md",
				template: &types.Template{
					FileName: "test.bicep",
					Resources: []types.Resource{
						{
							SymbolicName: "existing_plain",
							Type:         "Microsoft.Storage/storageAccounts",
							APIVersion:   "2023-01-01",
							Existing:     true,
							Description:  "This is a plain existing resource.",
						},
						{
							SymbolicName:   "null_if_not_found",
							Type:           "Microsoft.Storage/storageAccounts",
							APIVersion:     "2023-01-01",
							Existing:       true,
							NullIfNotFound: true,
							Description:    "This is an existing resource that is null if not found.",
						},
						{
							SymbolicName: "new_resource",
							Type:         "Microsoft.Web/serverfarms",
							APIVersion:   "2022-09-01",
							Description:  "This is a new resource.",
						},
					},
				},
				showAllDecorators: false,
			},
			wantErr:   false,
			checkFile: "./testdata/existing.md",
		},
		{
			name: "api version and batch size",
			args: args{
				filename: "batch_size.md",
				template: &types.Template{
					FileName: "test.bicep",
					Modules: []types.Module{
						{
							SymbolicName: "batch_module",
							Source:       "./modules/batch/main.bicep",
							BatchSize:    "2",
							Description:  "This is a module loop with a batch size.",
						},
						{
							SymbolicName: "plain_module",
							Source:       "./modules/plain/main.bicep",
							Description:  "This is a plain module.",
						},
					},
					Resources: []types.Resource{
						{
							SymbolicName: "batch_resource",
							Type:         "Microsoft.Storage/storageAccounts",
							APIVersion:   "2023-05-01",
							BatchSize:    "1",
							Description:  "This is a resource loop with a batch size.",
						},
						{
							SymbolicName: "graph_group",
							Type:         "Microsoft.Graph/groups",
							APIVersion:   "v1.0",
							Description:  "This is an extension resource.",
						},
					},
				},
				showAllDecorators: false,
			},
			wantErr:   false,
			checkFile: "./testdata/batch_size.md",
		},
		{
			name: "extensions",
			args: args{
				filename: "extensions.md",
				template: &types.Template{
					FileName: "test.bicep",
					Resources: []types.Resource{
						{
							SymbolicName: "graph_credential",
							Type:         "Microsoft.Graph/applications/federatedIdentityCredentials",
							APIVersion:   "v1.0",
							Description:  "This is a Graph child resource.",
						},
						{
							SymbolicName: "graph_group",
							Type:         "Microsoft.Graph/groups",
							APIVersion:   "v1.0",
							Description:  "This is a Graph resource.",
						},
						{
							SymbolicName: "st",
							Type:         "Microsoft.Storage/storageAccounts",
							APIVersion:   "2023-05-01",
							Description:  "This is an ARM resource.",
						},
					},
					Extensions: []types.Extension{
						{Alias: "graph", Provider: "MicrosoftGraph", Version: "1.0.0"},
						{Alias: "kubernetes", Provider: "Kubernetes", Version: "1.0.0"},
					},
				},
				showAllDecorators: false,
			},
			wantErr:   false,
			checkFile: "./testdata/extensions.md",
		},
		{
			name: "imported types and functions",
			args: args{
				filename: "imports.md",
				template: &types.Template{
					FileName:        "test.bicep",
					DefinitionNames: map[string]string{"_1.settingsT": "settingsT", "_1.sizeT": "sizeT"},
					Parameters: []types.Parameter{
						{Name: "settings", Type: "#/definitions/_1.settingsT", Metadata: localMetadata("Shared settings.")},
						{Name: "size", Type: "#/definitions/_1.sizeT", DefaultValue: "small", Metadata: localMetadata("Size of the deployment.")},
					},
					UserDefinedDataTypes: []types.UserDefinedDataType{
						{
							Name: "localT",
							Type: "object",
							Properties: []types.UserDefinedDataTypeProperty{
								{Name: "size", Type: "#/definitions/_1.sizeT"},
								{Name: "sizes", Type: "array", Items: &types.Items{Ref: &importedRef}},
							},
							Metadata: localMetadata("A local type."),
						},
						{
							Name: "settingsT",
							Type: "object",
							Properties: []types.UserDefinedDataTypeProperty{
								{Name: "port", Type: "int", Metadata: localMetadata("The port.")},
							},
							Metadata: importedMetadata("Shared settings type.", "types.bicep"),
						},
						{
							Name:     "sizeT",
							Type:     "string",
							Metadata: importedMetadata("Shared size type.", "types.bicep"),
						},
					},
					UserDefinedFunctions: []types.UserDefinedFunction{
						{
							Name:     "localFn",
							Output:   types.Output{Type: "string"},
							Metadata: localMetadata("A local function."),
						},
						{
							Name:     "prefixName",
							Output:   types.Output{Type: "string"},
							Metadata: importedMetadata("Prefixes a name.", "types.bicep"),
						},
					},
					Outputs: []types.Output{
						{Name: "sizeOut", Type: "#/definitions/_1.sizeT"},
					},
				},
				showAllDecorators: false,
			},
			wantErr:   false,
			checkFile: "./testdata/imports.md",
		},
		{
			name: "resource derived types",
			args: args{
				filename: "derived.md",
				template: &types.Template{
					FileName: "test.bicep",
					Parameters: []types.Parameter{
						{
							Name:     "accountProps",
							Type:     "resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.properties",
							Metadata: localMetadata("The storage account properties."),
						},
						{
							Name:     "ipRules",
							Type:     "array",
							Items:    &types.Items{Type: &derivedItemsType},
							Metadata: localMetadata("IP rules."),
						},
						{
							Name:     "networkAcls",
							Type:     "resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.properties.networkAcls",
							Nullable: true,
							Metadata: localMetadata("Optional network ACLs."),
						},
						{
							Name:     "tagValue",
							Type:     "resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.tags.*",
							Metadata: localMetadata("A tag value."),
						},
					},
					UserDefinedDataTypes: []types.UserDefinedDataType{
						{
							Name: "derivedT",
							Type: "object",
							Properties: []types.UserDefinedDataTypeProperty{
								{
									Name:     "sku",
									Type:     "resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.sku",
									Metadata: localMetadata("The SKU."),
								},
							},
							Metadata: localMetadata("A type with resource-derived properties."),
						},
						{
							Name:     "kindT",
							Type:     "resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.kind",
							Metadata: localMetadata("A resource-derived type alias."),
						},
					},
					Outputs: []types.Output{
						{
							Name:     "properties",
							Type:     "resourceOutput<'Microsoft.Storage/storageAccounts@2023-05-01'>.properties",
							Metadata: localMetadata("The storage account properties."),
						},
					},
				},
				showAllDecorators: false,
			},
			wantErr:   false,
			checkFile: "./testdata/derived.md",
		},
		{
			name: "given path is a directory",
			args: args{
				filename:          "testdata",
				template:          nil,
				showAllDecorators: false,
			},
			wantErr: true,
		},
		{
			name: "nil template",
			args: args{
				filename:          "nil_template.md",
				template:          nil,
				showAllDecorators: false,
			},
			wantErr: true,
		},
	}

	// Create a temporary directory for the output files
	tempDir, err := os.MkdirTemp("", "test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Call CreateFile with the filename in the temporary directory
			filename := filepath.Join(tempDir, tt.args.filename)
			if err := CreateFile(filename, tt.args.template, &types.Options{Sections: defaultSections, ShowAllDecorators: tt.args.showAllDecorators, Mode: types.ModeReplace}); (err != nil) != tt.wantErr {
				t.Errorf("CreateFile() error = %v, wantErr %v", err, tt.wantErr)
			}

			if tt.wantErr {
				return
			}

			// Compare the contents of the generated file with the expected file
			if err := compareFiles(filename, tt.checkFile); err != nil {
				t.Errorf("CreateFile() = %v", err)
			}
		})
	}
}

func Test_checkFileExists(t *testing.T) {
	type args struct {
		filename string
	}
	tests := []struct {
		name    string
		args    args
		want    bool
		wantErr bool
	}{
		{
			name:    "file exists",
			args:    args{filename: "./testdata/basic.md"},
			want:    true,
			wantErr: false,
		},
		{
			name:    "file does not exist",
			args:    args{filename: "./testdata/does_not_exist.md"},
			want:    false,
			wantErr: false,
		},
		{
			name:    "given path is a directory",
			args:    args{filename: "./testdata"},
			want:    false,
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := checkFileExists(tt.args.filename)
			if (err != nil) != tt.wantErr {
				t.Errorf("checkFileExists() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("checkFileExists() = %v, want %v", got, tt.want)
			}
		})
	}
}

// compareFiles compares the contents of two files.
func compareFiles(file1, file2 string) error {
	// Read the contents of the first file
	generatedContent, err := os.ReadFile(file1)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", file1, err)
	}

	// Read the contents of the second file
	expectedContent, err := os.ReadFile(file2)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", file2, err)
	}

	// Normalize the newline characters
	generatedContent = bytes.ReplaceAll(generatedContent, []byte("\r\n"), []byte("\n"))
	expectedContent = bytes.ReplaceAll(expectedContent, []byte("\r\n"), []byte("\n"))

	// Compare the contents of the two files
	if !bytes.Equal(generatedContent, expectedContent) {
		return fmt.Errorf("contents of %s and %s are not the same:\n%s\n------\n%s", file1, file2, generatedContent, expectedContent)
	}

	return nil
}

func TestRender_dependenciesAndParameterFiles(t *testing.T) {
	template := &types.Template{
		FileName:   "main.bicep",
		Resources:  []types.Resource{{SymbolicName: "rg", Type: "Microsoft.Resources/resourceGroups"}},
		Parameters: []types.Parameter{{Name: "name", Type: "string"}},
		Graph: &types.DeploymentGraph{
			Nodes: []types.GraphNode{{Name: "rg", Type: "Microsoft.Resources/resourceGroups"}, {Name: "m", Type: "<module>", Module: true, Source: "m.bicep"}},
			Edges: []types.GraphEdge{{From: "rg", To: "m"}},
		},
		ParamFiles: []types.ParamFile{{Path: "dev.bicepparam", Values: map[string]types.ParamValue{"name": {Expression: "'x'"}}}},
	}
	tests := []struct {
		name      string
		sections  []types.Section
		wantOrder []string
		wantNone  []string
	}{
		{
			name:      "default_order",
			sections:  defaultSections,
			wantOrder: []string{"## Resources", "## Dependencies", "## Parameters", "## Parameter Files"},
		},
		{
			name:      "follows_the_requested_order",
			sections:  []types.Section{types.ParameterFilesSection, types.DependenciesSection},
			wantOrder: []string{"## Parameter Files", "## Dependencies"},
			wantNone:  []string{"## Resources", "## Parameters\n"},
		},
		{
			name:     "excluded",
			sections: []types.Section{types.ResourcesSection, types.ParametersSection},
			wantNone: []string{"## Dependencies", "## Parameter Files"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _, err := Render(filepath.Join(t.TempDir(), "README.md"), template, &types.Options{Sections: tt.sections, NoTitle: true})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			last := -1
			for _, h := range tt.wantOrder {
				i := strings.Index(got, h)
				if i <= last {
					t.Errorf("heading %q is missing or out of order in:\n%s", h, got)
				}
				last = i
			}
			for _, h := range tt.wantNone {
				if strings.Contains(got, h) {
					t.Errorf("unexpected %q in:\n%s", h, got)
				}
			}
		})
	}
}

func Test_estimateMarkdownSize_dependenciesAndParameterFiles(t *testing.T) {
	template := &types.Template{
		Parameters: []types.Parameter{{Name: "a"}, {Name: "b"}},
		Graph:      &types.DeploymentGraph{Edges: []types.GraphEdge{{From: "a", To: "b"}}},
		ParamFiles: []types.ParamFile{{Path: "x.bicepparam"}},
	}
	base := estimateMarkdownSize(template, nil)
	for _, section := range []types.Section{types.DependenciesSection, types.ParameterFilesSection} {
		if got := estimateMarkdownSize(template, []types.Section{section}); got <= base {
			t.Errorf("estimate with the %s section = %d, want more than %d", section, got, base)
		}
	}
}
