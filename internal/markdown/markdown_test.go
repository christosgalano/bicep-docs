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
		SymbolicName: "ex", Type: "Microsoft.Storage/storageAccounts", Existing: true, NullIfNotFound: true, Description: "Desc.",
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
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := resourceRow(resource, tt.cols); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("resourceRow() = %v, want %v", got, tt.want)
			}
		})
	}
}
