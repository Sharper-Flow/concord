package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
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

func checkApprovals(ctx context.Context, output io.Writer, repo, base, head, bodyFile string, current layout) error {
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
	if err := checkOperatorLinks(current, after); err != nil {
		return err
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
	before, beforePlain := normalizeRuleBody(old, oldTargets)
	after, afterPlain := normalizeRuleBody(updated, newTargets)
	return beforePlain && afterPlain && before == after
}

var (
	inlineRuleLink = regexp.MustCompile(`!?\[([^][\\\x00-\x1f\x7f]+)\]\(([a-zA-Z0-9._~:/+#=-]+)\)`)
	ruleLinkTokens = regexp.MustCompile(`(?i)<[a-z0-9_-]+>|//|www\.|\\|@[a-z0-9_.-]+\.[a-z0-9_-]+|&(?:#[0-9]+|#x[0-9a-f]+|[a-z][a-z0-9]+);|<[a-z/!?]|\][\[(:]|(?:\x60{3,}|~{3,})[^\r\n]*\bmermaid\b`)
	simpleCode     = regexp.MustCompile("^[^`]*(?:`[^`\r\n]+`(?:[^`]+`[^`\r\n]+`)*)?[^`]*$")
	plainRuleProse = regexp.MustCompile(`^[\pL\pM\pN \n.,;:'"!?/()_#=*-]*$`)
)

const operatorLinkForm = "this rule needs the operator's approval to change. Use [label](relative/path.md) only in the body and <name> for placeholders. No web addresses, email-like text, //, backslashes, HTML tags, comments or entities, or Mermaid diagrams. If the approved wording needs another form, stop and ask; do not reword it or move its meaning elsewhere."

func checkOperatorLinks(snapshots ...layout) error {
	var findings []error
	seen := make(map[string]bool)
	for _, l := range snapshots {
		for _, id := range slices.Sorted(maps.Keys(l.rules)) {
			r := l.rules[id]
			if r.header.ChangeBy != "operator" {
				continue
			}
			report := func(line int) {
				location := fmt.Sprintf("%s:%d", r.file, line)
				if !seen[location] {
					findings = append(findings, fmt.Errorf("%s: %s", location, operatorLinkForm))
					seen[location] = true
				}
			}
			if err := reportHeaderLinks(r.front, report); err != nil {
				findings = append(findings, fmt.Errorf("%s: read checked JSON header: %w", r.file, err))
			}
			line, prev := r.bodyLine, 0
			for _, match := range badLinkTokens(r.body, ruleLinks(r)) {
				line += strings.Count(r.body[prev:match[0]], "\n")
				prev = match[0]
				report(line)
			}
		}
	}
	return errors.Join(findings...)
}

// Scan decoded strings in the validated JSON, including array items. JSON
// strings occupy one physical line even when they decode to several lines.
func reportHeaderLinks(front []byte, report func(int)) error {
	dec := json.NewDecoder(bytes.NewReader(front))
	line, prev := 2, int64(0) // The opening delimiter is line one.
	for {
		token, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if text, ok := token.(string); ok {
			end := dec.InputOffset()
			line += bytes.Count(front[prev:end], []byte{'\n'})
			prev = end
			if len(badLinkTokens(text, nil)) != 0 {
				report(line)
			}
		}
	}
}

// Scan literal text, including accepted labels and destinations. A match
// ending in '>' is a bare placeholder, not HTML with attributes or a closing tag.
func badLinkTokens(text string, links [][]int) [][]int {
	brackets := make(map[int]bool, len(links))
	for _, match := range links {
		brackets[match[3]] = true
	}
	return slices.DeleteFunc(ruleLinkTokens.FindAllStringIndex(text, -1), func(match []int) bool {
		return brackets[match[0]] || text[match[1]-1] == '>'
	})
}

func ruleLinks(r rule) [][]int {
	return slices.DeleteFunc(inlineRuleLink.FindAllStringSubmatchIndex(r.body, -1), func(match []int) bool {
		// A code pair in a label must not share a delimiter with surrounding
		// prose. Do not try to interpret mixed or multiline delimiters.
		if label := r.body[match[2]:match[3]]; strings.ContainsRune(label, '`') &&
			(!simpleCode.MatchString(r.body) || !simpleCode.MatchString(r.body[:match[0]]) || !simpleCode.MatchString(label)) {
			return true
		}
		_, valid := ruleLinkPath(r.file, r.body[match[4]:match[5]])
		return !valid
	})
}

func reachedRules(r rule, targets map[string]string) []string {
	var ids []string
	for _, match := range ruleLinks(r) {
		file, _ := ruleLinkPath(r.file, r.body[match[4]:match[5]])
		ids = append(ids, targets[file])
	}
	return ids
}

// Only waive edits in plain, unindented prose with standalone inline links.
// If any part of the body falls outside that subset, compare every byte.
func normalizeRuleBody(r rule, targets map[string]string) (string, bool) {
	links := ruleLinks(r)
	if strings.Contains(r.body, "    ") || strings.ContainsRune(r.body, '\t') || len(badLinkTokens(r.body, links)) != 0 {
		return "", false
	}
	var normalized strings.Builder
	previous := 0
	for _, match := range links {
		if !plainRuleProse.MatchString(r.body[previous:match[0]]) ||
			!plainRuleProse.MatchString(r.body[match[2]:match[3]]) ||
			(match[0] > 0 && !strings.ContainsRune(" \n", rune(r.body[match[0]-1]))) {
			return "", false
		}
		start, end := match[4], match[5]
		normalized.WriteString(r.body[previous:start])
		destination, _, _ := strings.Cut(r.body[start:end], "#")
		file, _ := ruleLinkPath(r.file, r.body[start:end])
		if id := targets[file]; id != "" {
			normalized.WriteByte(0)
			normalized.WriteString(id)
			normalized.WriteByte(0)
			normalized.WriteString(r.body[start+len(destination) : end])
		} else {
			normalized.WriteString(r.body[start:end])
		}
		normalized.WriteString(r.body[end:match[1]])
		previous = match[1]
	}
	if previous == 0 || !plainRuleProse.MatchString(r.body[previous:]) {
		return "", false
	}
	normalized.WriteString(r.body[previous:])
	return normalized.String(), true
}

func ruleLinkPath(file, destination string) (string, bool) {
	rawPath, _, _ := strings.Cut(destination, "#")
	if rawPath == "" {
		return file, true
	}
	firstSegment, _, _ := strings.Cut(rawPath, "/")
	joined := path.Join(path.Dir(file), rawPath)
	return joined, !strings.Contains(firstSegment, ":") && !path.IsAbs(rawPath) &&
		joined != ".." && !strings.HasPrefix(joined, "../")
}
