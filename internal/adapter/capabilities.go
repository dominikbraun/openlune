package adapter

import (
	"fmt"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/spec"
)

// MapCapabilities maps an agent's requested capabilities through catalog and
// returns the deviations of MapTools. Nil requests inherit the client's tools.
func MapCapabilities(requested []spec.Capability, catalog []Tool) (CapabilityMapping, []string, error) {
	mapping := CapabilityMapping{
		Requested: slices.Clone(requested),
		Inherited: requested == nil,
	}

	if requested == nil {
		return mapping, nil, nil
	}

	tools, broadened, err := MapTools(requested, catalog)
	if err != nil {
		return mapping, nil, err
	}

	mapping.Granted = tools

	return mapping, broadened, nil
}

// MapTools selects tools in catalog order. Each tool lists its full capability
// footprint. Tools whose entire footprint was requested are selected first. A
// requested capability they leave uncovered selects the first catalog tool
// granting it; each returned deviation names what that tool grants beyond the
// request. A capability no tool grants is an error.
// Inputs stay unchanged; returned capability slices are independent copies.
func MapTools(requested []spec.Capability, catalog []Tool) ([]Tool, []string, error) {
	selected := make([]bool, len(catalog))

	for index, tool := range catalog {
		selected[index] = len(tool.Capabilities) != 0 && !slices.ContainsFunc(tool.Capabilities, func(capability spec.Capability) bool {
			return !slices.Contains(requested, capability)
		})
	}

	var deviations []string

	for _, capability := range requested {
		grants := func(tool Tool) bool {
			return slices.Contains(tool.Capabilities, capability)
		}
		covered := false

		for index, tool := range catalog {
			covered = covered || selected[index] && grants(tool)
		}

		if covered {
			continue
		}

		index := slices.IndexFunc(catalog, grants)
		if index < 0 {
			return nil, nil, fmt.Errorf("unsupported capability %q", capability)
		}

		selected[index] = true
		var unrequested []string

		for _, granted := range catalog[index].Capabilities {
			if !slices.Contains(requested, granted) {
				unrequested = append(unrequested, string(granted))
			}
		}

		deviations = append(deviations, fmt.Sprintf("No native tool grants %s alone; %q also grants %s.", capability, catalog[index].Name, strings.Join(unrequested, ", ")))
	}

	tools := make([]Tool, 0, len(catalog))

	for index, tool := range catalog {
		if selected[index] {
			tool.Capabilities = slices.Clone(tool.Capabilities)
			tools = append(tools, tool)
		}
	}

	return tools, deviations, nil
}
