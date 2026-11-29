package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/christosgalano/bicep-docs/internal/types"
)

const usageModulePlaceholder = "'path_to_module | container_registry_reference'"

// usageSnippet returns the Bicep code block of the Usage section in the Markdown document.
func usageSnippet(t *testing.T, markdownDoc string) string {
	t.Helper()
	_, rest, ok := strings.Cut(markdownDoc, "```bicep\n")
	if !ok {
		t.Fatalf("no bicep code block in:\n%s", markdownDoc)
	}
	snippet, _, ok := strings.Cut(rest, "```")
	if !ok {
		t.Fatalf("unterminated bicep code block in:\n%s", markdownDoc)
	}
	return snippet
}

// writeInDir writes data to the file name inside dir.
func writeInDir(t *testing.T, dir, name string, data []byte) {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatalf("failed to open %s: %v", dir, err)
	}
	defer root.Close()
	if err := root.WriteFile(name, data, 0o600); err != nil {
		t.Fatalf("failed to write %s in %s: %v", name, dir, err)
	}
}

func TestGenerateDocs_usage_snippet_compiles(t *testing.T) {
	if _, err := exec.LookPath("bicep"); err != nil {
		t.Skip("bicep CLI not found on PATH")
	}

	tests := []struct {
		name     string
		fixture  string
		required map[string]string // required parameter -> value, filled in the consumer
		support  string            // declarations the snippet refers to (parameters/variables of the consumer)
	}{
		{
			name:     "tricky_defaults",
			fixture:  filepath.Join("testdata", "usage", "main.bicep"),
			required: map[string]string{"rName": "'x'", "rCount": "1"},
			support:  "param pQuote string = 'q'\nparam pNum int = 2\nparam pFlag bool = true\nparam pOpt string?\nparam pSrcObj object = {}\nparam pSrcArr array = []\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			module, err := os.ReadFile(tt.fixture)
			if err != nil {
				t.Fatalf("failed to read fixture: %v", err)
			}
			writeInDir(t, dir, "module.bicep", module)

			readme := filepath.Join(dir, "README.md")
			opts := types.Options{Sections: []types.Section{types.UsageSection}, Mode: types.ModeReplace}
			if err := GenerateDocs(filepath.Join(dir, "module.bicep"), readme, &opts); err != nil {
				t.Fatalf("failed to generate docs: %v", err)
			}
			doc, err := os.ReadFile(readme)
			if err != nil {
				t.Fatalf("failed to read generated docs: %v", err)
			}

			if strings.Contains(string(doc), "ARM template expressions") {
				t.Errorf("a default could not be converted to Bicep:\n%s", doc)
			}

			snippet := strings.Replace(usageSnippet(t, string(doc)), usageModulePlaceholder, "'module.bicep'", 1)
			for name, value := range tt.required {
				snippet = strings.Replace(snippet, "    "+name+":\n", "    "+name+": "+value+"\n", 1)
			}
			writeInDir(t, dir, "consumer.bicep", []byte(tt.support+snippet))

			build := exec.Command("bicep", "build", "consumer.bicep", "--stdout")
			build.Dir = dir
			var output bytes.Buffer
			build.Stdout, build.Stderr = &output, &output
			if err := build.Run(); err != nil {
				t.Fatalf("bicep build failed: %v\n%s", err, output.String())
			}
		})
	}
}
