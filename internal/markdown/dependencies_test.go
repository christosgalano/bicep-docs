package markdown

import (
	"reflect"
	"strings"
	"testing"

	"github.com/christosgalano/bicep-docs/internal/types"
)

// dependenciesHeader is what every non-empty dependencies section starts with.
const dependenciesHeader = "## Dependencies\n\n" + dependenciesIntro + "\n\n```mermaid\nflowchart LR\n"

// fixtureGraph mirrors the graph that Bicep reports for internal/template/testdata/graph/main.bicep
// (see TestRPCEngine_DeploymentGraph_fixture): a nested child is named after its symbolic name alone.
func fixtureGraph() *types.DeploymentGraph {
	const storage = "Microsoft.Storage/storageAccounts"
	return &types.DeploymentGraph{
		Nodes: []types.GraphNode{
			{Name: "accounts", Type: storage},
			{Name: "blob", Type: storage + "/blobServices"},
			{Name: "container", Type: storage + "/blobServices/containers"},
			{Name: "data", Type: storage},
			{Name: "insights", Type: "Microsoft.Insights/components"},
			{Name: "single", Type: "<module>", Module: true, Source: "modules/storage.bicep"},
			{Name: "storages", Type: "<module>", Module: true, Source: "modules/storage.bicep"},
			{Name: "subnet", Type: "Microsoft.Network/virtualNetworks/subnets"},
			{Name: "vnet", Type: "Microsoft.Network/virtualNetworks", Existing: true},
		},
		Edges: []types.GraphEdge{
			{From: "data", To: "blob"},
			{From: "blob", To: "container"},
			{From: "insights", To: "single"},
			{From: "subnet", To: "storages"},
			{From: "vnet", To: "subnet"},
		},
	}
}

func Test_generateDependenciesSection(t *testing.T) {
	tests := []struct {
		name  string
		graph *types.DeploymentGraph
		want  string
	}{
		{name: "nil_graph", graph: nil, want: ""},
		{name: "no_nodes_no_edges", graph: &types.DeploymentGraph{}, want: ""},
		{
			name:  "nodes_without_edges",
			graph: &types.DeploymentGraph{Nodes: []types.GraphNode{{Name: "a", Type: "T/a"}, {Name: "b", Type: "T/b"}}},
			want:  "",
		},
		{
			name: "single_edge_resource_and_module",
			graph: &types.DeploymentGraph{
				Nodes: []types.GraphNode{
					{Name: "identity", Type: "<module>", Module: true, Source: "../../modules/identity/main.bicep"},
					{Name: "rg", Type: "Microsoft.Resources/resourceGroups"},
					{Name: "unrelated", Type: "Microsoft.Storage/storageAccounts"},
				},
				Edges: []types.GraphEdge{{From: "rg", To: "identity"}},
			},
			want: dependenciesHeader +
				"  n_identity[[\"identity<br/>../../modules/identity/main.bicep\"]]\n" +
				"  n_rg[\"rg<br/>Microsoft.Resources/resourceGroups\"]\n" +
				"  n_rg --> n_identity\n" +
				"```\n",
		},
		{
			name: "sorted_and_deduplicated",
			graph: &types.DeploymentGraph{
				Nodes: []types.GraphNode{{Name: "b", Type: "T/b"}, {Name: "a", Type: "T/a"}, {Name: "c", Type: "T/c"}},
				Edges: []types.GraphEdge{{From: "c", To: "a"}, {From: "b", To: "c"}, {From: "a", To: "b"}, {From: "b", To: "c"}},
			},
			want: dependenciesHeader +
				"  n_a[\"a<br/>T/a\"]\n  n_b[\"b<br/>T/b\"]\n  n_c[\"c<br/>T/c\"]\n" +
				"  n_a --> n_b\n  n_b --> n_c\n  n_c --> n_a\n" +
				"```\n",
		},
		{
			name: "byte_order_not_locale_order",
			graph: &types.DeploymentGraph{
				Nodes: []types.GraphNode{{Name: "a", Type: "T"}, {Name: "B", Type: "T"}},
				Edges: []types.GraphEdge{{From: "a", To: "B"}},
			},
			want: dependenciesHeader +
				"  n_B[\"B<br/>T\"]\n  n_a[\"a<br/>T\"]\n" +
				"  n_a --> n_B\n" +
				"```\n",
		},
		{
			name: "reserved_words_get_prefixed_ids",
			graph: &types.DeploymentGraph{
				Nodes: []types.GraphNode{{Name: "end", Type: "T"}, {Name: "o", Type: "T"}, {Name: "x", Type: "T"}, {Name: "graph", Type: "T"}},
				Edges: []types.GraphEdge{{From: "end", To: "o"}, {From: "o", To: "x"}, {From: "x", To: "graph"}},
			},
			want: dependenciesHeader +
				"  n_end[\"end<br/>T\"]\n  n_graph[\"graph<br/>T\"]\n  n_o[\"o<br/>T\"]\n  n_x[\"x<br/>T\"]\n" +
				"  n_end --> n_o\n  n_o --> n_x\n  n_x --> n_graph\n" +
				"```\n",
		},
		{
			name: "unsafe_characters_in_names",
			graph: &types.DeploymentGraph{
				Nodes: []types.GraphNode{{Name: "parent::child", Type: "T/c"}, {Name: "parent", Type: "T/p"}},
				Edges: []types.GraphEdge{{From: "parent", To: "parent::child"}},
			},
			want: dependenciesHeader +
				"  n_parent[\"parent<br/>T/p\"]\n  n_parent__child[\"parent::child<br/>T/c\"]\n" +
				"  n_parent --> n_parent__child\n" +
				"```\n",
		},
		{
			name: "colliding_ids_are_made_unique",
			graph: &types.DeploymentGraph{
				Nodes: []types.GraphNode{{Name: "a-b", Type: "T"}, {Name: "a.b", Type: "T"}, {Name: "a_b", Type: "T"}, {Name: "a_b_2", Type: "T"}},
				Edges: []types.GraphEdge{{From: "a-b", To: "a.b"}, {From: "a_b", To: "a_b_2"}},
			},
			want: dependenciesHeader +
				"  n_a_b[\"a-b<br/>T\"]\n  n_a_b_3[\"a.b<br/>T\"]\n  n_a_b_4[\"a_b<br/>T\"]\n  n_a_b_2[\"a_b_2<br/>T\"]\n" +
				"  n_a_b --> n_a_b_3\n  n_a_b_4 --> n_a_b_2\n" +
				"```\n",
		},
		{
			name: "labels_are_escaped",
			graph: &types.DeploymentGraph{
				Nodes: []types.GraphNode{
					{Name: "a", Type: `T/"quoted"<x>#1`},
					{Name: "m", Type: "<module>", Module: true, Source: "br:example.io/mod\"s\":1.0"},
				},
				Edges: []types.GraphEdge{{From: "a", To: "m"}},
			},
			want: dependenciesHeader +
				"  n_a[\"a<br/>T/#quot;quoted#quot;#lt;x#gt;#35;1\"]\n" +
				"  n_m[[\"m<br/>br:example.io/mod#quot;s#quot;:1.0\"]]\n" +
				"  n_a --> n_m\n" +
				"```\n",
		},
		{
			name: "module_without_source",
			graph: &types.DeploymentGraph{
				Nodes: []types.GraphNode{{Name: "m", Type: "<module>", Module: true}, {Name: "r", Type: "T"}},
				Edges: []types.GraphEdge{{From: "r", To: "m"}},
			},
			want: dependenciesHeader +
				"  n_m[[\"m<br/>module\"]]\n  n_r[\"r<br/>T\"]\n" +
				"  n_r --> n_m\n" +
				"```\n",
		},
		{
			name: "existing_resources_are_dashed",
			graph: &types.DeploymentGraph{
				Nodes: []types.GraphNode{{Name: "a", Type: "T", Existing: true}, {Name: "b", Type: "T"}, {Name: "c", Type: "T", Existing: true}},
				Edges: []types.GraphEdge{{From: "a", To: "b"}, {From: "c", To: "b"}},
			},
			want: dependenciesHeader +
				"  n_a[\"a<br/>T\"]\n  n_b[\"b<br/>T\"]\n  n_c[\"c<br/>T\"]\n" +
				"  n_a --> n_b\n  n_c --> n_b\n" +
				"  classDef existing stroke-dasharray: 5 5\n  class n_a,n_c existing\n" +
				"```\n",
		},
		{
			name: "edge_with_unknown_node",
			graph: &types.DeploymentGraph{
				Nodes: []types.GraphNode{{Name: "a", Type: "T"}},
				Edges: []types.GraphEdge{{From: "a", To: "ghost"}},
			},
			want: dependenciesHeader +
				"  n_a[\"a<br/>T\"]\n  n_ghost[\"ghost\"]\n" +
				"  n_a --> n_ghost\n" +
				"```\n",
		},
		{
			name:  "bicep_fixture",
			graph: fixtureGraph(),
			want: dependenciesHeader +
				"  n_blob[\"blob<br/>Microsoft.Storage/storageAccounts/blobServices\"]\n" +
				"  n_container[\"container<br/>Microsoft.Storage/storageAccounts/blobServices/containers\"]\n" +
				"  n_data[\"data<br/>Microsoft.Storage/storageAccounts\"]\n" +
				"  n_insights[\"insights<br/>Microsoft.Insights/components\"]\n" +
				"  n_single[[\"single<br/>modules/storage.bicep\"]]\n" +
				"  n_storages[[\"storages<br/>modules/storage.bicep\"]]\n" +
				"  n_subnet[\"subnet<br/>Microsoft.Network/virtualNetworks/subnets\"]\n" +
				"  n_vnet[\"vnet<br/>Microsoft.Network/virtualNetworks\"]\n" +
				"  n_blob --> n_container\n  n_data --> n_blob\n  n_insights --> n_single\n  n_subnet --> n_storages\n  n_vnet --> n_subnet\n" +
				"  classDef existing stroke-dasharray: 5 5\n  class n_vnet existing\n" +
				"```\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := generateDependenciesSection(&types.Template{Graph: tt.graph})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

func Test_generateDependenciesSection_doesNotModifyGraph(t *testing.T) {
	graph := fixtureGraph()
	graph.Edges = append(graph.Edges, graph.Edges[0])
	want := fixtureGraph()
	want.Edges = append(want.Edges, want.Edges[0])

	if _, err := generateDependenciesSection(&types.Template{Graph: graph}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !reflect.DeepEqual(graph, want) {
		t.Errorf("graph was modified: got %+v, want %+v", graph, want)
	}
}

func Test_mermaidIDs_areUniqueAndSafe(t *testing.T) {
	names := []string{"a", "a-b", "a.b", "a_b", "a_b_2", "a b", "é", "è", "end", "n_a"}
	nodes := make([]types.GraphNode, len(names))
	for i, n := range names {
		nodes[i] = types.GraphNode{Name: n}
	}
	ids := mermaidIDs(nodes)

	seen := map[string]string{}
	for name, id := range ids {
		if other, dup := seen[id]; dup {
			t.Errorf("id %q is used by both %q and %q", id, other, name)
		}
		seen[id] = name
		if !strings.HasPrefix(id, "n_") || strings.Trim(id, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_") != "" {
			t.Errorf("id %q of %q is not a safe identifier", id, name)
		}
	}
	if len(ids) != len(names) {
		t.Errorf("got %d ids, want %d", len(ids), len(names))
	}
}
