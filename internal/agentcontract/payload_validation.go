package agentcontract

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/sharper-flow/concord/internal/payloadschema"
)

func ValidateOperationPayload(tool, operation string, data []byte, result bool) error {
	if err := payloadschema.ValidateUniqueJSON(data); err != nil {
		return err
	}
	contract, ok := ValidateContractOperation(tool, operation)
	if !ok {
		return fmt.Errorf("unknown operation payload %s.%s", tool, operation)
	}
	name := contract.ResultSchema
	if !result {
		name = contract.InputSchema
	}
	if name == "" {
		return fmt.Errorf("operation payload schema is not generated for %s", contract.ID)
	}
	if result {
		if err := ValidateGeneratedPayload(tool, contract.ID, name, data, true); err != nil {
			return err
		}
		return payloadschema.Validate(name, data)
	}
	// The schema alone admits input: the generator refuses an operation input
	// root that is not closed or declares patternProperties, so a schema pass
	// implies the generated root rule passes. The rule only renders refusals.
	detail := payloadschema.Validate(name, data)
	if detail == nil || payloadschema.HasSelectedGuidance(detail) {
		return detail
	}
	if err := ValidateGeneratedPayload(tool, contract.ID, name, data, false); err != nil {
		return err
	}
	return detail
}

// ValidateGeneratedPayload checks the generated root rule and attributes
// undeclared fields to sibling operations when their ownership is known.
func ValidateGeneratedPayload(tool, operation, schemaName string, data []byte, result bool) error {
	rule, ok := GeneratedPayloadRules[schemaName]
	if !ok {
		return fmt.Errorf("unknown payload schema %s", schemaName)
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(data, &object); err != nil {
		return fmt.Errorf("payload is not an object: %w", err)
	}
	allowed := map[string]bool{}
	for _, name := range rule.Properties {
		allowed[name] = true
	}
	missing, unknown := payloadschema.ObjectFieldNames(object, rule.Required, func(name string) bool { return allowed[name] })
	segments := []string{}
	for _, name := range missing {
		segments = append(segments, fmt.Sprintf("missing payload field %s", name))
	}
	direction := "input"
	if result {
		direction = "result"
	}
	for _, name := range unknown {
		owners := GeneratedPayloadFieldOwners[tool+"/"+direction][name]
		if len(owners) != 0 {
			segments = append(segments, fmt.Sprintf("unknown payload field %s for operation %s; field is declared by operation(s) %s", name, operation, strings.Join(owners, ", ")))
		} else {
			segments = append(segments, fmt.Sprintf("unknown payload field %s", name))
		}
	}
	if len(segments) != 0 {
		return fmt.Errorf("%s", strings.Join(segments, "; "))
	}
	return nil
}
