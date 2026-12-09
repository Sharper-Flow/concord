package store

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func assertRetiredInitiativeFoldRefusal(t *testing.T, err error) {
	t.Helper()
	var failure *Failure
	if !errors.As(err, &failure) || failure.Kind != KindInvalidPayload || !strings.Contains(failure.Detail, "initiative work kind is retired under CD-0213") {
		t.Fatalf("error = %v, want an invalid_payload initiative fold refusal", err)
	}
}

func TestRetiredInitiativeWorkCreatedFoldRollsBackReceipt(t *testing.T) {
	s := openTemp(t)
	event := operationEvent("retired-create", "work.created", SubjectWorkItem, "retired-work", map[string]any{
		"work_kind": "initiative", "title": "Retired",
	})
	event.PayloadVersion = CurrentEventPayloadVersion("work.created")
	err := ApplyOperation(context.Background(), s, Operation{Events: []Event{event}})
	assertRetiredInitiativeFoldRefusal(t, err)
	var count int
	if err := s.DatabaseForTesting().QueryRow(`SELECT count(*) FROM effect_receipts WHERE event_id=?`, event.EventID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("retired create receipts=%d err=%v", count, err)
	}
}
