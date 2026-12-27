package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/sharper-flow/concord/internal/rulefile"
)

var approvalLine = regexp.MustCompile(`^Operator-approved: (r-[a-z0-9]{6}) (https://[^[:space:]<>]+)$`)

func checkApprovals(ctx context.Context, repo, base, head, bodyFile string) error {
	headOID, err := git(ctx, repo, "rev-parse", "--verify", "--end-of-options", head+"^{commit}")
	if err != nil {
		return err
	}
	baseOID, err := git(ctx, repo, "rev-parse", "--verify", "--end-of-options", base+"^{commit}")
	if err != nil {
		return err
	}
	common, err := git(ctx, repo, "merge-base", strings.TrimSpace(baseOID), strings.TrimSpace(headOID))
	if err != nil {
		return err
	}
	before, err := readLayout(ctx, repo, strings.TrimSpace(common))
	if err != nil {
		return fmt.Errorf("merge-base rules: %w", err)
	}
	after, err := readLayout(ctx, repo, strings.TrimSpace(headOID))
	if err != nil {
		return fmt.Errorf("head rules: %w", err)
	}
	body, err := os.ReadFile(bodyFile)
	if err != nil {
		return err
	}
	approvals := map[string]bool{}
	var findings []error
	for i, line := range strings.Split(strings.ReplaceAll(string(body), "\r\n", "\n"), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "Operator-approved:") {
			continue
		}
		match := approvalLine.FindStringSubmatch(line)
		if match == nil || !approvalURL(match[2]) {
			findings = append(findings, fmt.Errorf("pull request body line %d: use Operator-approved: <rule-id> <https link>", i+1))
			continue
		}
		if approvals[match[1]] {
			findings = append(findings, fmt.Errorf("pull request body line %d: duplicate approval for %s; keep one line per rule", i+1, match[1]))
		}
		approvals[match[1]] = true
	}
	changes := operatorChanges(before, after)
	ids := make(map[string]bool)
	for id := range changes {
		ids[id] = true
	}
	for id := range approvals {
		ids[id] = true
	}
	ordered := make([]string, 0, len(ids))
	for id := range ids {
		ordered = append(ordered, id)
	}
	slices.Sort(ordered)
	for _, id := range ordered {
		change, required := changes[id]
		switch {
		case required && !approvals[id]:
			findings = append(findings, fmt.Errorf("%s (%s): add `Operator-approved: %s <https link>` to the pull request body", id, change, id))
		case !required && approvals[id]:
			findings = append(findings, fmt.Errorf("%s: no operator-rule change; remove the stale Operator-approved line", id))
		}
	}
	return errors.Join(findings...)
}

func approvalURL(value string) bool {
	u, err := url.Parse(value)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil
}

func operatorChanges(before, after layout) map[string]string {
	changes := map[string]string{}
	oldTargets, newTargets := ruleTargets(before), ruleTargets(after)
	for id, old := range before.rules {
		new, found := after.rules[id]
		if !found && old.header.ChangeBy == "operator" {
			changes[id] = "retired"
		}
		if !found || (old.header.ChangeBy != "operator" && new.header.ChangeBy != "operator") {
			continue
		}
		fields := changedHeader(old.header, new.header)
		if ruleDomain(old, before) != ruleDomain(new, after) {
			fields = append(fields, "moved to another Domain")
		}
		if len(fields) != 0 {
			changes[id] = strings.Join(fields, ", ")
		} else if !sameRuleBody(old, new, oldTargets, newTargets) {
			changes[id] = "body changed"
		}
	}
	for id, new := range after.rules {
		if _, found := before.rules[id]; !found && new.header.ChangeBy == "operator" {
			changes[id] = "added"
		}
	}
	return changes
}

func changedHeader(old, new rulefile.Header) []string {
	var fields []string
	if old.Title != new.Title {
		fields = append(fields, "title changed")
	}
	if old.Kind != new.Kind {
		fields = append(fields, "kind changed")
	}
	if old.ChangeBy != new.ChangeBy {
		fields = append(fields, fmt.Sprintf("change-by changed from %s to %s", old.ChangeBy, new.ChangeBy))
	}
	if !reflect.DeepEqual(old.AlsoBinds, new.AlsoBinds) {
		fields = append(fields, "also-binds changed")
	}
	return fields
}

func ruleDomain(r rule, layout layout) string {
	if r.folder == "whole-product" {
		return layout.registry.RootDomainID
	}
	return r.folder
}

func ruleTargets(layout layout) map[string]string {
	targets := make(map[string]string, len(layout.rules))
	for id, candidate := range layout.rules {
		targets[candidate.file] = id
	}
	return targets
}

func sameRuleBody(old, new rule, oldTargets, newTargets map[string]string) bool {
	// A literal NUL must never compare equal to a generated link marker.
	if strings.ContainsRune(old.body, 0) || strings.ContainsRune(new.body, 0) {
		return old.body == new.body
	}
	return normalizeRuleBody(old, oldTargets) == normalizeRuleBody(new, newTargets)
}

var inlineRuleLink = regexp.MustCompile(`\]\(([^[:space:]\p{Z}\x{85}()\\<>]+)\)`)

// Recognize plain inline destinations even in code; leave reference, titled,
// escaped, and other unusual forms verbatim so repairs require approval.
func normalizeRuleBody(r rule, targets map[string]string) string {
	var normalized strings.Builder
	copied := 0
	for _, match := range inlineRuleLink.FindAllStringSubmatchIndex(r.body, -1) {
		if match[0] > 0 && r.body[match[0]-1] == '\\' {
			continue
		}
		start, end := match[2], match[3]
		destination := r.body[start:end]
		rawPath, _, _ := strings.Cut(destination, "#")
		firstSegment, _, _ := strings.Cut(rawPath, "/")
		if rawPath == "" || strings.Contains(firstSegment, ":") || strings.Contains(rawPath, "?") {
			continue
		}
		relative, err := url.PathUnescape(rawPath)
		if err != nil || path.IsAbs(relative) {
			continue
		}
		id, ok := targets[path.Join(path.Dir(r.file), relative)]
		if !ok {
			continue
		}
		normalized.WriteString(r.body[copied:start])
		normalized.WriteByte(0)
		normalized.WriteString(id)
		normalized.WriteByte(0)
		normalized.WriteString(destination[len(rawPath):])
		copied = end
	}
	if copied == 0 {
		return r.body
	}
	normalized.WriteString(r.body[copied:])
	return normalized.String()
}
