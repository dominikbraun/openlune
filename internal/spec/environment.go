package spec

import (
	"fmt"
	"maps"
	"slices"

	"go.yaml.in/yaml/v3"
)

// EnvironmentSources is an ordered, nonempty list of alternatives resolved at
// execution time.
// Manifest scalars decode as singleton lists; saved state uses lists.
type EnvironmentSources []string

func (sources *EnvironmentSources) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode && node.Tag == "!!str" {
		*sources = EnvironmentSources{node.Value}
		return nil
	}

	if node.Kind != yaml.SequenceNode {
		return fmt.Errorf("cannot unmarshal envFrom source: expected a reference or nonempty list of references")
	}

	for _, entry := range node.Content {
		if entry.Kind == yaml.AliasNode {
			entry = entry.Alias
		}

		if entry.Kind != yaml.ScalarNode || entry.Tag != "!!str" {
			return fmt.Errorf("cannot unmarshal envFrom source: list entries must be reference strings")
		}
	}

	var references []string
	if err := node.Decode(&references); err != nil {
		return err
	}

	*sources = references
	return nil
}

func CloneEnvironmentFrom(sources map[string]EnvironmentSources) map[string]EnvironmentSources {
	cloned := maps.Clone(sources)

	for target, references := range cloned {
		cloned[target] = slices.Clone(references)
	}

	return cloned
}
