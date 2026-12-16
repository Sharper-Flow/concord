package store

import (
	"sort"
	"testing"
)

// This structural guard keeps the action table equal to the plan's live actions.
func TestWorkflowActionReachability(t *testing.T) {
	live := make(map[string]bool)
	for _, id := range WorkflowPlanWriteActionIDs() {
		live[id] = true
	}
	for _, steps := range workflowStepTemplates {
		for _, step := range steps {
			for _, id := range step.Actions {
				live[id] = true
			}
		}
	}
	var extra, missing []string
	for id := range builtinActionPolicies {
		if !live[id] {
			extra = append(extra, id)
		}
	}
	for id := range live {
		if _, ok := builtinActionPolicies[id]; !ok {
			missing = append(missing, id)
		}
	}
	sort.Strings(extra)
	sort.Strings(missing)
	if len(extra) > 0 || len(missing) > 0 {
		t.Errorf("action policy reachability: extra %v; missing %v", extra, missing)
	}
}
