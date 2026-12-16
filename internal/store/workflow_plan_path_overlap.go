package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
)

// PlannedPathOverlap identifies one exact planned write shared with a peer.
type PlannedPathOverlap struct {
	WorkID string
	Path   string
}

// PlannedPathOverlapResult is a bounded point-in-time advisory, not an authority.
type PlannedPathOverlapResult struct {
	Matches    []PlannedPathOverlap
	Incomplete bool
}

// PlanPathOverlaps compares the current source plan recorded by the workflow
// operation operationID with up to 100 current same-Project peers. The caller
// must authorize product_read for the Project and bound the deadline before
// calling; errors mean the advisory must be omitted.
func (s *Store) PlanPathOverlaps(ctx context.Context, projectID, workID, operationID string) (PlannedPathOverlapResult, error) {
	touches, err := planTouchesField()
	if err != nil {
		return PlannedPathOverlapResult{}, err
	}
	var result PlannedPathOverlapResult
	err = s.readSnapshot(ctx, func(q queryer) error {
		return planPathOverlapsSnapshot(ctx, q, touches, projectID, workID, operationID, &result)
	})
	if err != nil {
		return PlannedPathOverlapResult{}, err
	}
	sort.Slice(result.Matches, func(i, j int) bool {
		if result.Matches[i].Path != result.Matches[j].Path {
			return result.Matches[i].Path < result.Matches[j].Path
		}
		return result.Matches[i].WorkID < result.Matches[j].WorkID
	})
	if len(result.Matches) > 13 {
		result.Matches = result.Matches[:13]
		result.Incomplete = true
	}
	return result, nil
}

// planPathOverlapsSnapshot sets *out to the unsorted, uncapped matches only
// when the whole scan succeeds.
func planPathOverlapsSnapshot(ctx context.Context, q queryer, touches WorkflowPayloadField, projectID, workID, operationID string, out *PlannedPathOverlapResult) error {
	source, err := overlapSourcePaths(ctx, q, touches, projectID, workID, operationID)
	if err != nil {
		return err
	}
	peers, err := overlapPeerIDs(ctx, q, projectID, workID)
	if err != nil {
		return err
	}
	var result PlannedPathOverlapResult
	if len(peers) > 100 {
		result.Incomplete = true
		peers = peers[:100]
	}
	for _, peer := range peers {
		paths, incomplete, err := overlapPeerPaths(ctx, q, touches, peer)
		if err != nil {
			return err
		}
		result.Incomplete = result.Incomplete || incomplete
		for path := range paths {
			if source[path] {
				result.Matches = append(result.Matches, PlannedPathOverlap{WorkID: peer, Path: path})
			}
		}
	}
	*out = result
	return nil
}

func overlapSourcePaths(ctx context.Context, q queryer, touches WorkflowPayloadField, projectID, workID, operationID string) (map[string]bool, error) {
	var payload string
	err := q.QueryRowContext(ctx, `
SELECT p.payload
FROM workflow_plan_records p
JOIN effect_receipts r ON r.event_id=p.event_ref AND r.kind='workflow.plan_recorded'
  AND r.subject_type='work_item' AND r.subject_id=p.work_id
JOIN workflow_instances i ON i.work_id=p.work_id AND i.workflow_type IN ('change','fix')
JOIN work_items w ON w.id=p.work_id AND w.lifecycle IN ('needed','in_progress')
WHERE p.work_id=? AND p.event_ref=?
  AND EXISTS(SELECT 1 FROM work_projects WHERE work_id=p.work_id AND project_id=?)
  AND (SELECT count(*) FROM work_projects WHERE work_id=p.work_id)=1
  AND NOT EXISTS(SELECT 1 FROM effect_receipts m WHERE m.subject_type='work_item'
    AND m.subject_id=p.work_id AND m.kind IN ('work.memberships_replaced','work_project.added','work_project.removed','work_project.role_changed')
    AND m.effect_seq>r.effect_seq)`, workID, operationID+":semantic", projectID).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("source plan is no longer applicable")
	}
	if err != nil {
		return nil, err
	}
	return overlapWritePaths(touches, payload)
}

func overlapPeerIDs(ctx context.Context, q queryer, projectID, workID string) ([]string, error) {
	rows, err := q.QueryContext(ctx, `
SELECT p.work_id
FROM work_projects wp INDEXED BY work_projects_by_project
JOIN work_items w ON w.id=wp.work_id AND w.lifecycle IN ('needed','in_progress')
JOIN workflow_instances i ON i.work_id=wp.work_id AND i.workflow_type IN ('change','fix')
JOIN workflow_plan_records p ON p.work_id=wp.work_id
WHERE wp.project_id=? AND wp.work_id<>?
  AND (SELECT count(*) FROM work_projects WHERE work_id=wp.work_id)=1
ORDER BY wp.work_id LIMIT 101`, projectID, workID)
	if err != nil {
		return nil, err
	}
	var peers []string
	for rows.Next() {
		var peer string
		if err := rows.Scan(&peer); err != nil {
			rows.Close()
			return nil, err
		}
		peers = append(peers, peer)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return peers, nil
}

func overlapPeerPaths(ctx context.Context, q queryer, touches WorkflowPayloadField, peer string) (map[string]bool, bool, error) {
	var raw string
	var seq sql.NullInt64
	var moved bool
	err := q.QueryRowContext(ctx, `
SELECT p.payload, r.effect_seq,
  EXISTS(SELECT 1 FROM effect_receipts m WHERE m.subject_type='work_item'
    AND m.subject_id=p.work_id AND m.kind IN ('work.memberships_replaced','work_project.added','work_project.removed','work_project.role_changed')
    AND m.effect_seq>r.effect_seq)
FROM workflow_plan_records p
LEFT JOIN effect_receipts r ON r.event_id=p.event_ref AND r.kind='workflow.plan_recorded'
  AND r.subject_type='work_item' AND r.subject_id=p.work_id
WHERE p.work_id=?`, peer).Scan(&raw, &seq, &moved)
	if err != nil {
		return nil, false, err
	}
	if !seq.Valid {
		return nil, true, nil
	}
	if moved {
		return nil, false, nil
	}
	paths, err := overlapWritePaths(touches, raw)
	if err != nil {
		return nil, true, nil
	}
	return paths, false, nil
}

func planTouchesField() (WorkflowPayloadField, error) {
	action, err := catalogAction("record_plan")
	if err != nil {
		return WorkflowPayloadField{}, err
	}
	for _, field := range action.Payload.Fields {
		if field.Name == "touches" {
			return field, nil
		}
	}
	return WorkflowPayloadField{}, errors.New("plan touches schema unavailable")
}

func overlapWritePaths(field WorkflowPayloadField, payload string) (map[string]bool, error) {
	var document map[string]json.RawMessage
	if err := json.Unmarshal([]byte(payload), &document); err != nil {
		return nil, err
	}
	raw := document["touches"]
	if !validateWorkflowPayloadValue(field, raw) {
		return nil, errors.New("invalid plan touches")
	}
	if err := validateWorkflowPayloadSchema(workflowLivePayloadSchemaDocument(), field, raw); err != nil {
		return nil, err
	}
	var touches []struct {
		Path string `json:"path"`
		Role string `json:"role"`
	}
	if err := json.Unmarshal(raw, &touches); err != nil {
		return nil, err
	}
	paths := make(map[string]bool, len(touches))
	seen := make(map[string]bool, len(touches))
	for _, touch := range touches {
		if seen[touch.Path] {
			return nil, errors.New("duplicate plan path")
		}
		seen[touch.Path] = true
		if touch.Role == "change" {
			paths[touch.Path] = true
		}
	}
	return paths, nil
}
