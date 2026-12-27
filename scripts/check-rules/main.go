// Command check-rules checks a Product's docs-layout rules. It requires a link
// for each operator rule change; it cannot prove that the operator approved the
// exact text.
//
// Authority classes under CD-0055:
//
// Rule files, Domains, generated pages and operator rule changes are structural
// (D1): the committed loader's validation, parsed headers and byte comparison
// decide. Only a plain link repair that still reaches the same rule can waive
// approval.
//
// The operator-link format is a declared textual guard (D3):
//
//	invisible failure class    Unchanged prose silently points to a different
//	                           rule without triggering operator approval.
//	inexpressible in D1 today  Destinations still live in Markdown, not typed
//	                           rule references.
//	false-positive shape       Literal code and approved wording can contain
//	                           forbidden text. Stop and ask; do not reword
//	                           it or move its meaning elsewhere.
//	structural end-state       Typed rule references generate the links and
//	                           bind to stable rule IDs.
//
// The rule ID scan is a declared textual guard (D3):
//
//	invisible failure class    A citation of a retired or mistyped rule fails
//	                           nowhere, so its reader finds no rule.
//	inexpressible in D1 today  IDs in prose and comments are untyped text.
//	false-positive shape       Any standalone r- and six lowercase letters or
//	                           digits is read as a rule ID, citation or not.
//	structural end-state       Citations move to typed fields that the loader
//	                           resolves, as it resolves governing_law_ids.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/sharper-flow/concord/internal/rulefile"
	"github.com/sharper-flow/concord/internal/store"
)

const rulesDir = "docs/rules"

type rule struct {
	header   rulefile.Header
	front    []byte
	file     string
	folder   string
	body     string
	bodyLine int
}

type layout struct {
	registry *store.KnowledgeDomainRegistry
	rules    map[string]rule
}

func main() {
	if err := run(context.Background(), os.Stdout, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func git(ctx context.Context, repo string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...) //nolint:gosec // git is fixed, the refs pass as separate argv values, and no shell is invoked.
	cmd.Dir = repo
	cmd.Env = append(os.Environ(), "GIT_NO_REPLACE_OBJECTS=1", "GIT_NO_LAZY_FETCH=1")
	data, err := cmd.Output()
	if err != nil {
		var failure *exec.ExitError
		if errors.As(err, &failure) {
			return "", fmt.Errorf("git %s: %w: %s", args[0], err, failure.Stderr)
		}
		return "", err
	}
	return string(data), nil
}

func run(ctx context.Context, output io.Writer, args []string) error {
	flags := flag.NewFlagSet("check-rules", flag.ContinueOnError)
	repo := flags.String("root", ".", "repository root")
	write := flags.Bool("write", false, "write generated subject pages")
	base := flags.String("base", "", "base ref for approval checks")
	head := flags.String("head", "HEAD", "head ref for approval checks")
	bodyFile := flags.String("pr-body-file", "", "file containing the pull request body")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || (*base == "") != (*bodyFile == "") {
		return errors.New("use --base and --pr-body-file together; no positional arguments")
	}
	resolved, err := filepath.Abs(*repo)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintln(output, "Checking rule structure in the working tree")
	current, err := readLayout(ctx, resolved, "")
	if err != nil {
		return err
	}
	var findings []error
	if current.registry == nil {
		_, _ = fmt.Fprintln(output, "Old layout: docs/rules/subjects.json is absent")
	} else {
		findings = append(findings, checkGitlinks(ctx, resolved))
		findings = append(findings, checkDomains(current))
		findings = append(findings, checkPages(output, resolved, current, *write))
		findings = append(findings, checkReferences(ctx, resolved, current.rules))
	}
	if *base != "" {
		findings = append(findings, checkApprovals(ctx, output, resolved, *base, *head, *bodyFile, current))
	} else {
		findings = append(findings, checkOperatorLinks(current))
	}
	return errors.Join(findings...)
}

func readLayout(ctx context.Context, repo, commit string) (layout, error) {
	registry, contents, err := store.RuleLayout(ctx, repo, commit)
	if err != nil {
		var failure *store.Failure
		if errors.As(err, &failure) && failure.RecoveryAction != "" {
			return layout{}, fmt.Errorf("%w; %s", err, failure.RecoveryAction)
		}
		return layout{}, err
	}
	result := layout{registry: registry, rules: make(map[string]rule, len(contents))}
	for file, content := range contents {
		header, err := rulefile.Parse(content)
		if err != nil {
			return layout{}, fmt.Errorf("%s: %w", file, err)
		}
		front, body, _ := rulefile.Split(content)
		result.rules[header.ID] = rule{header, front, file, path.Base(path.Dir(file)), string(body), bytes.Count(content[:len(content)-len(body)], []byte{'\n'}) + 1}
	}
	return result, nil
}

func checkDomains(layout layout) error {
	homes := make(map[string]bool)
	for _, rule := range layout.rules {
		homes[rule.folder] = true
	}
	var findings []error
	for _, domain := range layout.registry.Domains {
		folder := domainFolder(layout, domain.DomainID)
		if !homes[folder] {
			findings = append(findings, fmt.Errorf("%s/subjects.json: Domain %q owns no rule; write its first rule under %s/%s (CD-0060 D4)", rulesDir, domain.DomainID, rulesDir, folder))
		}
		if domain.DomainID != layout.registry.RootDomainID && domain.ParentDomainID == "" {
			findings = append(findings, fmt.Errorf("%s/subjects.json: Domain %q lacks a parent; set parent_domain_id to a declared Domain (CD-0060 D2)", rulesDir, domain.DomainID))
		}
	}
	return errors.Join(findings...)
}

func domainFolder(layout layout, id string) string {
	if id == layout.registry.RootDomainID {
		return "whole-product"
	}
	return id
}

var ruleToken = regexp.MustCompile(`\br-[a-z0-9]{6}\b`)

// Every rule-shaped token in UTF-8 text is a reference. The only exceptions are
// the paths containing synthetic fixture IDs; no file extension is exempt.
func checkReferences(ctx context.Context, repo string, rules map[string]rule) error {
	list, err := git(ctx, repo, "ls-files", "--cached", "-z")
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(repo)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	var findings []error
	for _, file := range slices.Compact(strings.Split(list, "\x00")) {
		if file == "" || file == "internal/store/docs_rules_test.go" || file == "scripts/check-rules/main_test.go" {
			continue
		}
		info, err := root.Lstat(file)
		if errors.Is(err, fs.ErrNotExist) || (err == nil && !info.Mode().IsRegular()) {
			continue
		}
		if err != nil {
			return err
		}
		data, err := root.ReadFile(file)
		if err != nil {
			return err
		}
		if !utf8.Valid(data) || bytes.ContainsRune(data, 0) {
			continue
		}
		for num, line := range bytes.Split(data, []byte("\n")) {
			for _, match := range ruleToken.FindAll(line, -1) {
				if _, ok := rules[string(match)]; !ok {
					findings = append(findings, fmt.Errorf("%s:%d: undefined rule %s; correct or remove the reference", file, num+1, match))
				}
			}
		}
	}
	return errors.Join(findings...)
}

func checkGitlinks(ctx context.Context, repo string) error {
	entries, err := git(ctx, repo, "ls-files", "--stage", "-z", "--", rulesDir+"/")
	if err != nil {
		return err
	}
	for _, entry := range strings.Split(entries, "\x00") {
		meta, name, _ := strings.Cut(entry, "\t")
		if strings.HasPrefix(meta, "160000 ") {
			return fmt.Errorf("%s: submodules are not rule files; use a real Domain folder", name)
		}
	}
	return nil
}
