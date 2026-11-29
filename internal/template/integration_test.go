package template

import (
	"bytes"
	"io/fs"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	json "github.com/json-iterator/go"

	"github.com/christosgalano/bicep-docs/internal/types"
)

// realToolchain returns the tools found by the discovery, skipping the test if there is no Bicep binary.
func realToolchain(t *testing.T) toolchain {
	t.Helper()
	tc, err := discover()
	if err != nil || tc.bicep == "" {
		t.Skip("no Bicep binary found")
	}
	return tc
}

// bicepFiles lists the .bicep files under the given roots.
func bicepFiles(t *testing.T, roots ...string) []string {
	t.Helper()
	var files []string
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && filepath.Ext(path) == bicepExtension {
				files = append(files, path)
			}
			return err
		})
		if err != nil {
			t.Fatalf("failed to list %s: %v", root, err)
		}
	}
	return files
}

// sameTemplate reports whether two compiled templates are equal as JSON documents, ignoring the templateHash.
// Bicep is not deterministic for some templates: two runs of 'bicep build' on the same file can differ in the
// templateHash and in the order of some properties. Neither matters to bicep-docs.
func sameTemplate(t *testing.T, a, b []byte) bool {
	t.Helper()
	if bytes.Equal(a, b) {
		return true
	}
	var x, y map[string]any
	if err := json.Unmarshal(a, &x); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if err := json.Unmarshal(b, &y); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	for _, doc := range []map[string]any{x, y} {
		if md, ok := doc["metadata"].(map[string]any); ok {
			if gen, ok := md["_generator"].(map[string]any); ok {
				delete(gen, "templateHash")
			}
		}
	}
	return reflect.DeepEqual(x, y)
}

// TestEngines_compileIdentical checks that the jsonrpc engine returns the bytes of 'bicep build --stdout'
// (up to the non-deterministic parts, see sameTemplate) for every example and test fixture, and fails exactly where the build engine fails.
func TestEngines_compileIdentical(t *testing.T) {
	tc := realToolchain(t)
	build := newBuildEngine(tc)
	rpc, err := newRPCEngine(tc.bicep)
	if err != nil {
		t.Fatalf("failed to start the jsonrpc engine: %v", err)
	}
	defer rpc.Close()

	compiled := 0
	for _, file := range bicepFiles(t, "../../examples", "testdata") {
		t.Run(strings.NewReplacer("/", "_", "\\", "_", ".", "_").Replace(strings.TrimLeft(file, "./")), func(t *testing.T) {
			want, buildErr := build.Compile(file)
			got, rpcErr := rpc.Compile(file)
			if (buildErr == nil) != (rpcErr == nil) {
				t.Fatalf("build error = %v, jsonrpc error = %v", buildErr, rpcErr)
			}
			if buildErr != nil {
				return // Does not compile (an invalid fixture, or a registry module that cannot be restored here).
			}
			compiled++
			if !sameTemplate(t, got, want) {
				t.Errorf("jsonrpc output (%d bytes) differs from build output (%d bytes)", len(got), len(want))
			}
		})
	}
	if compiled == 0 {
		t.Error("no file compiled")
	}
}

func TestRPCEngine_compileErrors(t *testing.T) {
	tc := realToolchain(t)
	rpc, err := newRPCEngine(tc.bicep)
	if err != nil {
		t.Fatalf("failed to start the jsonrpc engine: %v", err)
	}
	defer rpc.Close()

	tests := []struct {
		name          string
		file          string
		expectedParts []string
	}{
		{name: "multiple_errors", file: "testdata/multiple_errors.bicep", expectedParts: []string{"BCP057", "BCP033", ": Error "}},
		{name: "non_existent_file", file: "testdata/non_existent.bicep", expectedParts: []string{"non_existent.bicep"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := rpc.Compile(tt.file)
			if err == nil {
				t.Fatal("Compile() expected an error")
			}
			for _, p := range tt.expectedParts {
				if !strings.Contains(err.Error(), p) {
					t.Errorf("error %q does not contain %q", err, p)
				}
			}
			if strings.Contains(err.Error(), "Warning") || strings.Contains(err.Error(), "   at ") {
				t.Errorf("error %q contains warnings or a stack trace", err)
			}
		})
	}
}

func TestRPCEngine_DeploymentGraph_real(t *testing.T) {
	tc := realToolchain(t)
	rpc, err := newRPCEngine(tc.bicep)
	if err != nil {
		t.Fatalf("failed to start the jsonrpc engine: %v", err)
	}
	defer rpc.Close()

	file := "../../examples/directory/bicep/environments/development/main.bicep"
	graph, err := rpc.DeploymentGraph(file)
	if err != nil {
		t.Fatalf("DeploymentGraph() error: %v", err)
	}
	if want := (types.GraphEdge{From: "rg", To: "identity"}); !containsEdge(graph.Edges, want) {
		t.Errorf("edges %+v do not contain %+v", graph.Edges, want)
	}
	identity := findNode(graph.Nodes, "identity")
	if identity == nil || !identity.Module || identity.Type != "<module>" || identity.Source == "" {
		t.Errorf("node identity = %+v, want a module with a source", identity)
	}
	if rg := findNode(graph.Nodes, "rg"); rg == nil || rg.Module || rg.Existing || rg.Source != "" {
		t.Errorf("node rg = %+v, want a plain resource", rg)
	}
}

// TestRPCEngine_DeploymentGraph_fixture records the graph that Bicep reports for a template with loops, conditions,
// an existing resource, child resources (declared with 'parent:' and nested in their parent) and modules.
// The symbolic name of a nested child is reported as is ("blob"), not qualified with its parent.
func TestRPCEngine_DeploymentGraph_fixture(t *testing.T) {
	tc := realToolchain(t)
	rpc, err := newRPCEngine(tc.bicep)
	if err != nil {
		t.Fatalf("failed to start the jsonrpc engine: %v", err)
	}
	defer rpc.Close()

	file := filepath.Join("testdata", "graph", "main.bicep")
	if _, err := rpc.Compile(file); err != nil {
		t.Fatalf("Compile() error: %v", err)
	}
	got, err := rpc.DeploymentGraph(file)
	if err != nil {
		t.Fatalf("DeploymentGraph() error: %v", err)
	}

	const storage = "Microsoft.Storage/storageAccounts"
	want := &types.DeploymentGraph{
		Nodes: []types.GraphNode{
			{Name: "accounts", Type: storage},
			{Name: "blob", Type: storage + "/blobServices"},
			{Name: "container", Type: storage + "/blobServices/containers"},
			{Name: "data", Type: storage},
			{Name: "insights", Type: "Microsoft.Insights/components"},
			{Name: "single", Type: moduleNodeType, Module: true, Source: "modules/storage.bicep"},
			{Name: "storages", Type: moduleNodeType, Module: true, Source: "modules/storage.bicep"},
			{Name: "subnet", Type: "Microsoft.Network/virtualNetworks/subnets"},
			{Name: "vnet", Type: "Microsoft.Network/virtualNetworks", Existing: true},
		},
		Edges: []types.GraphEdge{
			{From: "blob", To: "container"},
			{From: "data", To: "blob"},
			{From: "insights", To: "single"},
			{From: "subnet", To: "storages"},
			{From: "vnet", To: "subnet"},
		},
	}
	slices.SortFunc(got.Nodes, func(a, b types.GraphNode) int { return strings.Compare(a.Name, b.Name) })
	slices.SortFunc(got.Edges, func(a, b types.GraphEdge) int {
		return strings.Compare(a.From+"\x00"+a.To, b.From+"\x00"+b.To)
	})
	if !reflect.DeepEqual(got, want) {
		t.Errorf("DeploymentGraph() = %+v, want %+v", got, want)
	}
}

func TestRPCEngine_Version_real(t *testing.T) {
	tc := realToolchain(t)
	rpc, err := newRPCEngine(tc.bicep)
	if err != nil {
		t.Fatalf("failed to start the jsonrpc engine: %v", err)
	}
	defer rpc.Close()

	if rpc.Version() == unknownVersion || rpc.Version() == "" {
		t.Errorf("Version() = %q", rpc.Version())
	}
	if got, want := rpc.Version(), newBuildEngine(tc).Version(); got != want {
		t.Errorf("jsonrpc version %q != build version %q", got, want)
	}
}

func findNode(nodes []types.GraphNode, name string) *types.GraphNode {
	for i := range nodes {
		if nodes[i].Name == name {
			return &nodes[i]
		}
	}
	return nil
}

func containsEdge(edges []types.GraphEdge, want types.GraphEdge) bool {
	for _, e := range edges {
		if reflect.DeepEqual(e, want) {
			return true
		}
	}
	return false
}
