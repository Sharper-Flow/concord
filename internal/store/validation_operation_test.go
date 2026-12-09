package store

import (
	"errors"
	"testing"
)

func TestValidationFailureNamesItsSubject(t *testing.T) {
	cases := []struct {
		name string
		err  error
		op   string
	}{
		{"registry", validateKnowledgeDomainRegistry(KnowledgeDomainRegistry{}), "validate_domain_registry"},
		{"law", validateKnowledgeRecordAuthority(KnowledgeRecord{}), "validate_law_record"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var failure *Failure
			if !errors.As(tc.err, &failure) || failure.Op != tc.op {
				t.Fatalf("failure = %v, want operation %q", tc.err, tc.op)
			}
		})
	}
}
