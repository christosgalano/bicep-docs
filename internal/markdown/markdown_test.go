package markdown

import (
	"reflect"
	"strings"
	"testing"

	"github.com/christosgalano/bicep-docs/internal/types"
)

const storageLink = "[Microsoft.Storage/storageAccounts](https://learn.microsoft.com/en-us/azure/templates/microsoft.storage/storageaccounts)"

func Test_generateResourcesSection(t *testing.T) {
	tests := []struct {
		name         string
		resources    []types.Resource
		wantHeader   string
		wantRows     []string
		wantNoHeader []string
	}{
		{
			name:       "no_existing_columns_omitted",
			resources:  []types.Resource{{SymbolicName: "plain", Type: "Microsoft.Storage/storageAccounts", Description: "Plain."}},
			wantHeader: "| Symbolic Name | Type | Description |",
			wantRows:   []string{"| plain | " + storageLink + " | Plain. |"},
			wantNoHeader: []string{
				"Existing", "Null If Not Found",
			},
		},
		{
			name: "existing_column_shown",
			resources: []types.Resource{
				{SymbolicName: "ex", Type: "Microsoft.Storage/storageAccounts", Existing: true, Description: "Existing."},
				{SymbolicName: "plain", Type: "Microsoft.Storage/storageAccounts", Description: "Plain."},
			},
			wantHeader: "| Symbolic Name | Type | Existing | Description |",
			wantRows: []string{
				"| ex | " + storageLink + " | Yes | Existing. |",
				"| plain | " + storageLink + " |  | Plain. |",
			},
			wantNoHeader: []string{"Null If Not Found"},
		},
		{
			name: "null_if_not_found_column_shown",
			resources: []types.Resource{
				{SymbolicName: "ex", Type: "Microsoft.Storage/storageAccounts", Existing: true, NullIfNotFound: true, Description: "Nullable."},
				{SymbolicName: "ex2", Type: "Microsoft.Storage/storageAccounts", Existing: true, Description: "Strict."},
			},
			wantHeader: "| Symbolic Name | Type | Existing | Null If Not Found | Description |",
			wantRows: []string{
				"| ex | " + storageLink + " | Yes | Yes | Nullable. |",
				"| ex2 | " + storageLink + " | Yes |  | Strict. |",
			},
		},
		{
			name: "existing_and_conditional_and_decorators_order",
			resources: []types.Resource{
				{
					SymbolicName: "ex", Type: "Microsoft.Storage/storageAccounts", Condition: "deploy", RetryOn: "['Conflict'], 2",
					OnlyIfNotExists: true, Existing: true, NullIfNotFound: true, Description: "All.",
				},
			},
			wantHeader: "| Symbolic Name | Type | Condition | Retry On | Only If Not Exists | Existing | Null If Not Found | Description |",
			wantRows:   []string{"| ex | " + storageLink + " | `deploy` | `['Conflict'], 2` | Yes | Yes | Yes | All. |"},
		},
		{
			name: "api_version_column_after_type",
			resources: []types.Resource{
				{SymbolicName: "sa", Type: "Microsoft.Storage/storageAccounts", APIVersion: "2023-05-01", Description: "Storage."},
				{SymbolicName: "grp", Type: "Microsoft.Graph/groups", APIVersion: "v1.0", Description: "Group."},
				{SymbolicName: "noversion", Type: "Microsoft.Web/serverfarms", Description: "No version."},
			},
			wantHeader: "| Symbolic Name | Type | API Version | Description |",
			wantRows: []string{
				"| sa | " + storageLink + " | 2023-05-01 | Storage. |",
				"| grp | [Microsoft.Graph/groups](https://learn.microsoft.com/en-us/azure/templates/microsoft.graph/groups) | v1.0 | Group. |",
				"| noversion | [Microsoft.Web/serverfarms](https://learn.microsoft.com/en-us/azure/templates/microsoft.web/serverfarms) |  | No version. |",
			},
			wantNoHeader: []string{"Batch Size"},
		},
		{
			name: "batch_size_column_shown",
			resources: []types.Resource{
				{SymbolicName: "loop", Type: "Microsoft.Storage/storageAccounts", BatchSize: "2", Description: "Loop."},
				{SymbolicName: "plain", Type: "Microsoft.Storage/storageAccounts", Description: "Plain."},
			},
			wantHeader: "| Symbolic Name | Type | Batch Size | Description |",
			wantRows: []string{
				"| loop | " + storageLink + " | 2 | Loop. |",
				"| plain | " + storageLink + " |  | Plain. |",
			},
			wantNoHeader: []string{"API Version"},
		},
		{
			name: "all_columns_order",
			resources: []types.Resource{
				{
					SymbolicName: "all", Type: "Microsoft.Storage/storageAccounts", APIVersion: "2023-05-01", Condition: "deploy", RetryOn: "['Conflict'], 2",
					OnlyIfNotExists: true, Existing: true, NullIfNotFound: true, BatchSize: "3", Description: "All.",
				},
			},
			wantHeader: "| Symbolic Name | Type | API Version | Condition | Retry On | Only If Not Exists | Existing | Null If Not Found | Batch Size | Description |",
			wantRows:   []string{"| all | " + storageLink + " | 2023-05-01 | `deploy` | `['Conflict'], 2` | Yes | Yes | Yes | 3 | All. |"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := generateResourcesSection(&types.Template{Resources: tt.resources})
			if err != nil {
				t.Fatalf("generateResourcesSection() error = %v", err)
			}
			if !strings.Contains(got, tt.wantHeader+"\n") {
				t.Errorf("header %q not found in:\n%s", tt.wantHeader, got)
			}
			for _, row := range tt.wantRows {
				if !strings.Contains(got, row+"\n") {
					t.Errorf("row %q not found in:\n%s", row, got)
				}
			}
			for _, header := range tt.wantNoHeader {
				if strings.Contains(got, header) {
					t.Errorf("unexpected column %q in:\n%s", header, got)
				}
			}
		})
	}
}

func Test_resourceRow(t *testing.T) {
	resource := &types.Resource{
		SymbolicName: "ex", Type: "Microsoft.Storage/storageAccounts", APIVersion: "2023-05-01", BatchSize: "4", Existing: true, NullIfNotFound: true, Description: "Desc.",
	}
	tests := []struct {
		name string
		cols resourceColumns
		want []string
	}{
		{name: "no_optional_columns", cols: resourceColumns{}, want: []string{"ex", storageLink, "Desc."}},
		{name: "existing_only", cols: resourceColumns{existing: true}, want: []string{"ex", storageLink, "Yes", "Desc."}},
		{name: "null_if_not_found_only", cols: resourceColumns{nullIfNotFound: true}, want: []string{"ex", storageLink, "Yes", "Desc."}},
		{name: "both", cols: resourceColumns{existing: true, nullIfNotFound: true}, want: []string{"ex", storageLink, "Yes", "Yes", "Desc."}},
		{name: "api_version_only", cols: resourceColumns{apiVersion: true}, want: []string{"ex", storageLink, "2023-05-01", "Desc."}},
		{name: "batch_size_only", cols: resourceColumns{batchSize: true}, want: []string{"ex", storageLink, "4", "Desc."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := resourceRow(resource, tt.cols); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("resourceRow() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_generateModulesSection(t *testing.T) {
	tests := []struct {
		name         string
		modules      []types.Module
		wantHeader   string
		wantRows     []string
		wantNoHeader []string
	}{
		{
			name:         "batch_size_column_omitted",
			modules:      []types.Module{{SymbolicName: "plain", Source: "./plain.bicep", Description: "Plain."}},
			wantHeader:   "| Symbolic Name | Source | Description |",
			wantRows:     []string{"| plain | ./plain.bicep | Plain. |"},
			wantNoHeader: []string{"Batch Size"},
		},
		{
			name: "batch_size_column_shown",
			modules: []types.Module{
				{SymbolicName: "loop", Source: "./loop.bicep", BatchSize: "2", Description: "Loop."},
				{SymbolicName: "plain", Source: "./plain.bicep", Description: "Plain."},
			},
			wantHeader: "| Symbolic Name | Source | Batch Size | Description |",
			wantRows: []string{
				"| loop | ./loop.bicep | 2 | Loop. |",
				"| plain | ./plain.bicep |  | Plain. |",
			},
		},
		{
			name: "condition_and_batch_size_order",
			modules: []types.Module{
				{SymbolicName: "loop", Source: "./loop.bicep", Condition: "deploy", BatchSize: "2", Description: "Loop."},
			},
			wantHeader: "| Symbolic Name | Source | Condition | Batch Size | Description |",
			wantRows:   []string{"| loop | ./loop.bicep | `deploy` | 2 | Loop. |"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := generateModulesSection(&types.Template{Modules: tt.modules})
			if err != nil {
				t.Fatalf("generateModulesSection() error = %v", err)
			}
			if !strings.Contains(got, tt.wantHeader+"\n") {
				t.Errorf("header %q not found in:\n%s", tt.wantHeader, got)
			}
			for _, row := range tt.wantRows {
				if !strings.Contains(got, row+"\n") {
					t.Errorf("row %q not found in:\n%s", row, got)
				}
			}
			for _, header := range tt.wantNoHeader {
				if strings.Contains(got, header) {
					t.Errorf("unexpected column %q in:\n%s", header, got)
				}
			}
		})
	}
}
