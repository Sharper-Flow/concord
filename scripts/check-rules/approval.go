package main

import (
	"context"
	"errors"
	"fmt"
	"io"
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

func checkApprovals(ctx context.Context, output io.Writer, repo, base, head, bodyFile string) error {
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
	if before.registry == nil && after.registry == nil {
		return nil // Neither side has rules, so the body owes this check nothing.
	}
	body, err := os.ReadFile(bodyFile) //nolint:gosec // The caller names the file that holds the pull request body.
	if err != nil {
		return err
	}
	approvals := map[string]string{}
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
		if _, duplicate := approvals[match[1]]; duplicate {
			findings = append(findings, fmt.Errorf("pull request body line %d: duplicate approval for %s; keep one line per rule", i+1, match[1]))
			continue
		}
		approvals[match[1]] = match[2]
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
		link, supplied := approvals[id]
		switch {
		case required && !supplied:
			findings = append(findings, fmt.Errorf("%s (%s): add `Operator-approved: %s <https link>` to the pull request body", id, change, id))
		case !required && supplied:
			findings = append(findings, fmt.Errorf("%s: no operator-rule change; remove the stale Operator-approved line", id))
		case required && supplied:
			rule, exists := after.rules[id]
			if !exists {
				rule = before.rules[id]
			}
			if _, err := fmt.Fprintf(output, "Accepted approval: %s %q %s\n", id, rule.file, link); err != nil {
				findings = append(findings, fmt.Errorf("log approval for %s: %w", id, err))
			}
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
		updated, found := after.rules[id]
		if !found && old.header.ChangeBy == "operator" {
			changes[id] = old.file + ": retired"
		}
		if !found || (old.header.ChangeBy != "operator" && updated.header.ChangeBy != "operator") {
			continue
		}
		fields := changedHeader(old.header, updated.header)
		if ruleDomain(old, before) != ruleDomain(updated, after) {
			fields = append(fields, "moved to another Domain")
		}
		if len(fields) != 0 {
			changes[id] = updated.file + ": " + strings.Join(fields, ", ")
		} else if !sameRuleBody(old, updated, oldTargets, newTargets) {
			change := "body changed"
			if old.body == updated.body {
				change = "an unchanged link reaches a different rule or none"
			}
			changes[id] = updated.file + ": " + change
		}
	}
	for id, updated := range after.rules {
		if _, found := before.rules[id]; !found && updated.header.ChangeBy == "operator" {
			changes[id] = updated.file + ": added"
		}
	}
	return changes
}

func changedHeader(old, updated rulefile.Header) []string {
	var fields []string
	if old.Title != updated.Title {
		fields = append(fields, "title changed")
	}
	if old.Kind != updated.Kind {
		fields = append(fields, "kind changed")
	}
	if old.ChangeBy != updated.ChangeBy {
		fields = append(fields, fmt.Sprintf("change-by changed from %s to %s", old.ChangeBy, updated.ChangeBy))
	}
	if !reflect.DeepEqual(old.AlsoBinds, updated.AlsoBinds) {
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

func sameRuleBody(old, updated rule, oldTargets, newTargets map[string]string) bool {
	if !slices.Equal(reachedRules(old, oldTargets), reachedRules(updated, newTargets)) {
		return false
	}
	if old.body == updated.body {
		return true
	}
	// Literal NUL bytes must not compare equal to generated link markers.
	if strings.ContainsRune(old.body, 0) || strings.ContainsRune(updated.body, 0) {
		return false
	}
	return normalizeRuleBody(old, oldTargets) == normalizeRuleBody(updated, newTargets)
}

var (
	looseRuleLink  = regexp.MustCompile(`(?:\]\(|\[[^]\r\n]+\]:)[[:space:]]*(?:<([^<>\r\n]+)>|([^[:space:]<>()\\\x00]+))`)
	inlineRuleLink = regexp.MustCompile(`\[[\pL\pN _-]+\]\(((?:\.{1,2}/)*(?:[a-zA-Z0-9_:-][a-zA-Z0-9_.:-]*/)*[a-zA-Z0-9_:-][a-zA-Z0-9_.:-]*)(#[a-zA-Z0-9_.:-]*)?\)`)
	plainRuleProse = regexp.MustCompile(`^[\pL\pM\pN \n.,;:'"!?/()_#=*-]*$`)
	indentedLine   = regexp.MustCompile(`(?m)^(?:[ \t]|(?:[-+*]|[0-9]{1,9}[.)]) {5})`)
)

// Inspect inline destinations and reference definitions even in literal or
// ambiguous text. This can require approval, but never waives a text edit.
func reachedRules(r rule, targets map[string]string) []string {
	var ids []string
	for _, match := range looseRuleLink.FindAllStringSubmatch(r.body, -1) {
		destination := match[1] + match[2] // Exactly one capture matched.
		ids = append(ids, relativeRuleTarget(r.file, destination, targets))
	}
	return ids
}

// Only waive edits in plain, unindented prose with standalone inline links.
// If any part of the body falls outside that subset, compare every byte.
func normalizeRuleBody(r rule, targets map[string]string) string {
	if indentedLine.MatchString(r.body) {
		return r.body
	}
	var normalized strings.Builder
	previous := 0
	for _, match := range inlineRuleLink.FindAllStringSubmatchIndex(r.body, -1) {
		if !plainRuleProse.MatchString(r.body[previous:match[0]]) ||
			(match[0] > 0 && !strings.ContainsRune(" \n", rune(r.body[match[0]-1]))) {
			return r.body
		}
		normalized.WriteString(r.body[previous:match[2]])
		start, end := match[2], match[3]
		if id := relativeRuleTarget(r.file, r.body[start:end], targets); id != "" {
			normalized.WriteByte(0)
			normalized.WriteString(id)
			normalized.WriteByte(0)
		} else {
			normalized.WriteString(r.body[start:end])
		}
		normalized.WriteString(r.body[end:match[1]])
		previous = match[1]
	}
	if previous == 0 || !plainRuleProse.MatchString(r.body[previous:]) {
		return r.body
	}
	normalized.WriteString(r.body[previous:])
	return normalized.String()
}

func relativeRuleTarget(file, destination string, targets map[string]string) string {
	rawPath, _, _ := strings.Cut(destination, "#")
	rawPath, _, _ = strings.Cut(rawPath, "?")
	firstSegment, _, _ := strings.Cut(rawPath, "/")
	if rawPath == "" || strings.Contains(firstSegment, ":") {
		return ""
	}
	relative, err := url.PathUnescape(rawPath)
	if err != nil || path.IsAbs(relative) {
		return ""
	}
	return targets[path.Join(path.Dir(file), relative)]
}
