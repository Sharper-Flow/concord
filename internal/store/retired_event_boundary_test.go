package store

import (
	"reflect"
	"testing"
)

func TestRetiredEventKindsUseUnknownBoundary(t *testing.T) {
	s := worktreeFixture(t)
	version := readWorkVersion(t, s, "work-w")
	receipts := currentEffectRows(t, s)
	for _, kind := range []string{
		"work.sized", "work.resized", "worker.job_split", "worker.job_split_discharged",
		"workflow.definition_selected", "workflow.backlog_alignment_recorded",
		"product.planning_mode_set", "initiative_entry.added", "initiative_entry.removed",
		"initiative_entry.reordered", "initiative_entry.requiredness_changed", "initiative.narrative_revised",
		"managed_resource.created", "managed_resource.consumer_added", "managed_resource.updated",
		"domain.resource_attachments_replaced",
	} {
		t.Run(kind, func(t *testing.T) {
			event := operationEvent("retired-"+kind, kind, SubjectWorkItem, "work-w", map[string]any{})
			err := ApplyOperation(t.Context(), s, Operation{Events: []Event{event}})
			assertFailureKind(t, err, KindUnknownEventKind)
			if readWorkVersion(t, s, "work-w") != version || !reflect.DeepEqual(currentEffectRows(t, s), receipts) {
				t.Fatal("refusal changed work version or effect receipts")
			}
		})
	}
}
