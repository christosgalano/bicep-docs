package markdown

import (
	"slices"
	"strconv"
	"strings"

	"github.com/christosgalano/bicep-docs/internal/types"
)

const (
	// The sentence (dependenciesIntro) under the heading of the dependencies section.
	dependenciesIntro = "Arrows point from a resource or module to the ones that depend on it. " +
		"Modules have a double border and existing resources a dashed one."
	mermaidIndent    = "  "
	mermaidIDPrefix  = "n_"
	mermaidLineBreak = "<br/>"
	mermaidClass     = "existing"
	mermaidClassDef  = "classDef existing stroke-dasharray: 5 5"
	moduleLabel      = "module" // Second line of the label of a module without a reported source.
)

// mermaidEscaper escapes the characters that would end or change a label inside double quotes of a Mermaid flowchart.
// '#' comes first in the replacement list so that it also protects against entity codes in the text.
var mermaidEscaper = strings.NewReplacer("#", "#35;", `"`, "#quot;", "<", "#lt;", ">", "#gt;", "\r\n", " ", "\n", " ", "\r", " ")

// generateDependenciesSection renders the deployment graph of the template as a Mermaid flowchart.
// It returns an empty string if the template has no graph or the graph has no edges: a diagram of
// unconnected nodes tells nothing that the resources and modules sections do not.
//
// Only the nodes that take part in an edge are drawn. Nodes are sorted by name and edges by (from, to),
// and duplicate edges are removed, so that the output is deterministic.
// An arrow points from a dependency to its dependents, i.e. in deployment order.
func generateDependenciesSection(template *types.Template) (string, error) {
	graph := template.Graph
	if graph == nil {
		return "", nil
	}
	edges := sortedEdges(graph.Edges)
	if len(edges) == 0 {
		return "", nil
	}

	nodes := edgeNodes(graph.Nodes, edges)
	ids := mermaidIDs(nodes)

	var sb strings.Builder
	sb.WriteString("## Dependencies\n\n")
	sb.WriteString(dependenciesIntro + "\n\n")
	sb.WriteString("```mermaid\nflowchart LR\n")

	var existing []string
	for _, n := range nodes {
		sb.WriteString(mermaidIndent + mermaidNode(ids[n.Name], n) + "\n")
		if n.Existing {
			existing = append(existing, ids[n.Name])
		}
	}
	for _, e := range edges {
		sb.WriteString(mermaidIndent + ids[e.From] + " --> " + ids[e.To] + "\n")
	}
	if len(existing) > 0 {
		sb.WriteString(mermaidIndent + mermaidClassDef + "\n")
		sb.WriteString(mermaidIndent + "class " + strings.Join(existing, ",") + " " + mermaidClass + "\n")
	}
	sb.WriteString("```\n")
	return sb.String(), nil
}

// sortedEdges returns the edges sorted by (From, To) without duplicates.
func sortedEdges(edges []types.GraphEdge) []types.GraphEdge {
	sorted := slices.Clone(edges)
	slices.SortFunc(sorted, func(a, b types.GraphEdge) int {
		if c := strings.Compare(a.From, b.From); c != 0 {
			return c
		}
		return strings.Compare(a.To, b.To)
	})
	return slices.Compact(sorted)
}

// edgeNodes returns the nodes that appear in an edge, sorted by name. A name without a node in nodes
// (which the compiler does not produce) is represented by a plain node.
func edgeNodes(nodes []types.GraphNode, edges []types.GraphEdge) []types.GraphNode {
	byName := make(map[string]types.GraphNode, len(nodes))
	for _, n := range nodes {
		byName[n.Name] = n
	}
	used := make(map[string]types.GraphNode)
	for _, e := range edges {
		for _, name := range []string{e.From, e.To} {
			n, ok := byName[name]
			if !ok {
				n = types.GraphNode{Name: name}
			}
			used[name] = n
		}
	}
	result := make([]types.GraphNode, 0, len(used))
	for _, n := range used {
		result = append(result, n)
	}
	slices.SortFunc(result, func(a, b types.GraphNode) int { return strings.Compare(a.Name, b.Name) })
	return result
}

// mermaidIDs maps the name of every node to a Mermaid node id: "n_" followed by the name with every character
// outside [A-Za-z0-9_] replaced by "_". The prefix keeps names such as "end", "graph", "o" or "x" from being read
// as keywords or as arrow heads. If two names yield the same id, the one that sorts later gets a numeric suffix
// ("_2", "_3", and so on) that collides with no other id. The nodes must be sorted by name.
func mermaidIDs(nodes []types.GraphNode) map[string]string {
	base := make(map[string]string, len(nodes))
	taken := make(map[string]bool, len(nodes))
	for _, n := range nodes {
		base[n.Name] = mermaidIDPrefix + sanitizeID(n.Name)
		taken[base[n.Name]] = true
	}

	ids := make(map[string]string, len(nodes))
	assigned := make(map[string]bool, len(nodes))
	for _, n := range nodes {
		id := base[n.Name]
		for i := 2; assigned[id]; i++ {
			candidate := base[n.Name] + "_" + strconv.Itoa(i)
			if !taken[candidate] && !assigned[candidate] {
				id = candidate
			}
		}
		ids[n.Name] = id
		assigned[id] = true
	}
	return ids
}

// sanitizeID replaces every character of name that is not an ASCII letter, digit or underscore by an underscore.
func sanitizeID(name string) string {
	var sb strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_':
			sb.WriteRune(r)
		default:
			sb.WriteByte('_')
		}
	}
	return sb.String()
}

// mermaidNode renders the declaration of a node: a rectangle for a resource, a subroutine shape for a module.
// The label is the name and, on a second line, the resource type or the source of the module.
func mermaidNode(id string, n types.GraphNode) string {
	second := n.Type
	if n.Module {
		second = n.Source
		if second == "" {
			second = moduleLabel
		}
	}
	label := mermaidEscaper.Replace(n.Name)
	if second != "" {
		label += mermaidLineBreak + mermaidEscaper.Replace(second)
	}
	if n.Module {
		return id + `[["` + label + `"]]`
	}
	return id + `["` + label + `"]`
}
