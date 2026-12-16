package store

import (
	"fmt"
	"slices"
)

func catalogAction(actionID string) (WorkflowActionDefinition, error) {
	policy, ok := builtinActionPolicies[actionID]
	if !ok {
		return WorkflowActionDefinition{}, definitionFailure(KindDefinitionActionUnknown, fmt.Sprintf("action %s is not in the action catalog", actionID))
	}
	return cloneWorkflowAction(WorkflowActionDefinition{
		ID: actionID, Consequence: policy.Consequence, ExecutionMode: policy.ExecutionMode,
		RequiredCapability: policy.RequiredCapability, Payload: policy.Payload, PublicPayload: policy.PublicPayload,
	}), nil
}

func cloneWorkflowAction(action WorkflowActionDefinition) WorkflowActionDefinition {
	clonePayload := func(payload WorkflowPayloadDefinition) WorkflowPayloadDefinition {
		payload.Fields = slices.Clone(payload.Fields)
		for i := range payload.Fields {
			field := &payload.Fields[i]
			field.Enum = slices.Clone(field.Enum)
			field.Forbidden = slices.Clone(field.Forbidden)
			for _, bound := range []**int64{&field.MinLength, &field.MaxLength, &field.MinItems, &field.MaxItems, &field.Minimum, &field.Maximum, &field.ItemMinCodePoints, &field.ItemMaxCodePoints} {
				if *bound != nil {
					value := **bound
					*bound = &value
				}
			}
		}
		return payload
	}
	action.Payload = clonePayload(action.Payload)
	if action.PublicPayload != nil {
		payload := clonePayload(*action.PublicPayload)
		action.PublicPayload = &payload
	}
	return action
}
