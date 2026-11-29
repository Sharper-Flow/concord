package payloadschema

import "sort"

// ObjectFieldNames returns missing required names in declaration order and
// undeclared names in lexical order. A nil predicate leaves names unchecked.
func ObjectFieldNames[V any](members map[string]V, required []string, declared func(string) bool) (missing, undeclared []string) {
	for _, name := range required {
		if _, present := members[name]; !present {
			missing = append(missing, name)
		}
	}
	if declared != nil {
		for name := range members {
			if !declared(name) {
				undeclared = append(undeclared, name)
			}
		}
		sort.Strings(undeclared)
	}
	return missing, undeclared
}
