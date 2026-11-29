package types

// DeploymentGraph is the deployment graph of a Bicep file as reported by the Bicep compiler:
// the resources and modules declared in the file and the dependencies between them.
type DeploymentGraph struct {
	Nodes []GraphNode
	Edges []GraphEdge
}

// GraphNode is a resource or module of a DeploymentGraph.
type GraphNode struct {
	// Name is the symbolic name.
	Name string
	// Type is the resource type, or "<module>" for a module.
	Type string
	// Existing reports whether the node is an 'existing' resource.
	Existing bool
	// Module reports whether the node is a module (Type is "<module>").
	Module bool
	// Source is the module source (a relative path or a registry reference); empty if not a module or not reported.
	Source string
}

// GraphEdge is a dependency between two nodes, in deployment order.
type GraphEdge struct {
	// From is the symbolic name of the dependency, which is deployed first.
	From string
	// To is the symbolic name of the dependent, which is deployed after From.
	To string
}
