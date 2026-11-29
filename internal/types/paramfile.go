package types

// ParamFile is a .bicepparam file that targets a template.
//
// Values are taken from the source text of the file (and of the files it extends),
// never from compilation, so they may contain unevaluated expressions such as
// readEnvironmentVariable('NAME', 'default').
type ParamFile struct {
	Path   string                // Path of the file as discovered (OS form).
	Values map[string]ParamValue // Parameter assignments keyed by parameter name.
}

// ParamValue is a single parameter assignment of a ParamFile.
type ParamValue struct {
	// Expression is the source text of the right-hand side of the assignment,
	// with comments stripped and whitespace outside string literals collapsed to single spaces.
	// Line breaks (inside multi-line strings) are LF, whatever the line endings of the file are.
	Expression string
	// InheritedFrom is the path of the extended base file the assignment comes from.
	// It is empty when the assignment is made in the file itself.
	InheritedFrom string
}
