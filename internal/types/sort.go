package types

import "sort"

// Sort sorts the template's parameters, user defined data types, variables,
// outputs, extensions and user defined functions by name.
//
// The sorts are stable, so items that compare equal keep the order they were added in; the unmarshaller
// adds them in a deterministic order, which keeps the generated documentation reproducible.
func (t *Template) Sort() {
	sort.SliceStable(t.Parameters, func(i, j int) bool {
		return t.Parameters[i].Name < t.Parameters[j].Name
	})

	sort.SliceStable(t.UserDefinedDataTypes, func(i, j int) bool {
		return t.UserDefinedDataTypes[i].Name < t.UserDefinedDataTypes[j].Name
	})
	for i := range t.UserDefinedDataTypes {
		sort.SliceStable(t.UserDefinedDataTypes[i].Properties, func(j, k int) bool {
			return t.UserDefinedDataTypes[i].Properties[j].Name < t.UserDefinedDataTypes[i].Properties[k].Name
		})
	}

	sort.SliceStable(t.Variables, func(i, j int) bool {
		return t.Variables[i].Name < t.Variables[j].Name
	})

	sort.SliceStable(t.Outputs, func(i, j int) bool {
		return t.Outputs[i].Name < t.Outputs[j].Name
	})

	sort.SliceStable(t.Extensions, func(i, j int) bool {
		return t.Extensions[i].Alias < t.Extensions[j].Alias
	})

	sort.SliceStable(t.UserDefinedFunctions, func(i, j int) bool {
		return t.UserDefinedFunctions[i].Name < t.UserDefinedFunctions[j].Name
	})
}
