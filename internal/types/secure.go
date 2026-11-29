package types

import "strings"

// definitionsRefPrefix is the prefix of a reference to a user-defined type in an ARM template.
const definitionsRefPrefix = "#/definitions/"

// secureResolver decides whether a schema of a compiled ARM template is, or contains, a secure value.
// Parameters that are typed with a user-defined type are only a "$ref" to a definition, so the definitions
// of the template have to be followed to find out.
type secureResolver struct {
	definitions map[string]any
}

// resourceDerivedMetadataKey is the metadata item that marks a type derived from a resource (resourceInput<'...'> or
// resourceOutput<'...'>). The compiled template carries only the plain type, so whether the resource schema marks a part
// of it as secret (e.g. the admin password of a virtual machine) cannot be known.
const resourceDerivedMetadataKey = "__bicep_resource_derived_type!"

// containsSecure reports whether a value of the given schema (a parameter or a definition of the compiled template)
// is or contains a secure value: the schema is the type securestring/secureObject itself, or one of the types it is
// built from is (object properties, array items, additional properties, tuple items, union members), at any depth
// and through any number of "$ref"s.
//
// It fails closed: a "$ref" that cannot be resolved counts as secure, since nothing is known about the type. So does a
// type derived from a resource, whose secrets the compiled template does not mark (see resourceDerivedMetadataKey).
// Reference cycles are followed only once.
func (r *secureResolver) containsSecure(schema any) bool {
	return r.walk(schema, make(map[string]struct{}))
}

// walk reports whether the schema is or contains a secure value. The visited set holds the definitions that were already
// followed, which both stops reference cycles and keeps the work linear in the size of the definitions.
func (r *secureResolver) walk(schema any, visited map[string]struct{}) bool {
	switch s := schema.(type) {
	case []any:
		for _, item := range s {
			if r.walk(item, visited) {
				return true
			}
		}
	case map[string]any:
		return r.walkObject(s, visited)
	}
	return false
}

// secureSchemaKeywords are the keywords whose value is a schema or a list of schemas.
var secureSchemaKeywords = []string{itemsKeyword, additionalPropertiesKeyword, "prefixItems", "oneOf", "anyOf", "allOf", "not"}

// walkObject is walk for a schema object.
func (r *secureResolver) walkObject(schema map[string]any, visited map[string]struct{}) bool {
	if typ, ok := schema["type"].(string); ok {
		if lower := strings.ToLower(typ); lower == secureStringType || lower == secureObjectType {
			return true
		}
	}
	if metadata, ok := schema["metadata"].(map[string]any); ok {
		if _, derived := metadata[resourceDerivedMetadataKey]; derived {
			return true
		}
	}
	if ref, ok := schema["$ref"]; ok && r.refSecure(ref, visited) {
		return true
	}
	for _, keyword := range secureSchemaKeywords {
		if r.walk(schema[keyword], visited) {
			return true
		}
	}
	return r.walkMembers(schema[propertiesKeyword], visited) || r.walkMembers(discriminatorMapping(schema), visited)
}

// discriminatorMapping returns the member schemas of a discriminated union, keyed by discriminator value.
func discriminatorMapping(schema map[string]any) any {
	if discriminator, ok := schema["discriminator"].(map[string]any); ok {
		return discriminator["mapping"]
	}
	return nil
}

// walkMembers is walk for the values of a map of schemas (anything else is not one).
func (r *secureResolver) walkMembers(members any, visited map[string]struct{}) bool {
	m, ok := members.(map[string]any)
	if !ok {
		return false
	}
	for _, key := range sortedKeys(m) {
		if r.walk(m[key], visited) {
			return true
		}
	}
	return false
}

// refSecure follows a "$ref". Anything but a reference to a known definition is unresolvable and counts as secure.
func (r *secureResolver) refSecure(ref any, visited map[string]struct{}) bool {
	text, ok := ref.(string)
	if !ok || !strings.HasPrefix(text, definitionsRefPrefix) {
		return true
	}
	name := strings.TrimPrefix(text, definitionsRefPrefix)
	definition, found := r.definitions[name]
	if !found {
		return true
	}
	if _, done := visited[name]; done {
		return false
	}
	visited[name] = struct{}{}
	return r.walk(definition, visited)
}

// secureParameters returns, for each parameter of the compiled template, whether its value is or contains a secure value
// (see secureResolver.containsSecure). Only parameters for which that holds are in the map.
func secureParameters(data []byte) (map[string]bool, error) {
	var raw struct {
		Parameters  map[string]any `json:"parameters"`
		Definitions map[string]any `json:"definitions"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}

	resolver := &secureResolver{definitions: raw.Definitions}
	secure := make(map[string]bool)
	for name, schema := range raw.Parameters {
		if resolver.containsSecure(schema) {
			secure[name] = true
		}
	}
	return secure, nil
}
