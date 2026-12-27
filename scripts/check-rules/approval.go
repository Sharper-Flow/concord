package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/sharper-flow/concord/internal/rulefile"
)

//go:embed link-destinations.js
var linkNormalizer string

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
	changes, err := operatorChanges(ctx, before, after)
	if err != nil {
		return err
	}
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

func operatorChanges(ctx context.Context, before, after layout) (map[string]string, error) {
	changes := map[string]string{}
	var compared []string
	var links []linkInput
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
		} else if old.body != new.body {
			if !utf8.ValidString(old.body) || !utf8.ValidString(new.body) || !strings.Contains(old.body, "]") || !strings.Contains(new.body, "]") {
				changes[id] = "body changed"
			} else {
				compared = append(compared, id)
				links = append(links, linkInput{old.body, old.file}, linkInput{new.body, new.file})
			}
		}
	}
	for id, new := range after.rules {
		if _, found := before.rules[id]; !found && new.header.ChangeBy == "operator" {
			changes[id] = "added"
		}
	}
	if len(links) != 0 {
		normalized, err := normalizeLinks(ctx, links, ruleTargets(before), ruleTargets(after))
		if err != nil {
			return nil, err
		}
		for i, id := range compared {
			if !bytes.Equal(normalized[2*i], normalized[2*i+1]) {
				changes[id] = "body changed"
			}
		}
	}
	return changes, nil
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

type linkInput struct {
	Body string `json:"body"`
	File string `json:"file"`
}

func ruleTargets(layout layout) map[string]string {
	targets := make(map[string]string, len(layout.rules))
	for id, candidate := range layout.rules {
		targets[candidate.file] = id
	}
	return targets
}

func normalizeLinks(ctx context.Context, input []linkInput, before, after map[string]string) ([]json.RawMessage, error) {
	data, err := json.Marshal(struct {
		Rules   []linkInput          `json:"rules"`
		Targets [2]map[string]string `json:"targets"`
	}{input, [2]map[string]string{before, after}})
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, "bun", "-e", linkNormalizer)
	cmd.Stdin = bytes.NewReader(data)
	out, err := cmd.Output()
	if err != nil {
		var failure *exec.ExitError
		if errors.As(err, &failure) {
			return nil, fmt.Errorf("read Markdown link destinations with Bun: %w: %s", err, failure.Stderr)
		}
		return nil, fmt.Errorf("read Markdown link destinations with Bun: %w", err)
	}
	var result []json.RawMessage
	if err := json.Unmarshal(out, &result); err != nil || len(result) != len(input) {
		return nil, errors.New("invalid Markdown link projection")
	}
	return result, nil
}
