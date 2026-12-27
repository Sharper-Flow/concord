package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sharper-flow/concord/internal/gittest"
)

const (
	subjects = "docs/rules/subjects.json"
	operator = "docs/rules/whole-product/operator.md"
	fallback = "docs/rules/whole-product/owner.md"
	child    = "docs/rules/product:reviews/check.md"
	registry = `{"schema_version":"1.0","product_key":"product","root_domain_id":"product-root:product","domains":[{"domain_id":"product-root:product","name":"Product","purpose":"Own product constraints.","status":"current","architecture_relations":[]},{"domain_id":"product:reviews","name":"Reviews","purpose":"Own review constraints.","status":"current","parent_domain_id":"product-root:product","architecture_relations":[]}]}`
)

func TestMain(m *testing.M) {
	if err := gittest.ScrubRepositoryEnvironment(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	gittest.DisableBackgroundMaintenance()
	os.Exit(m.Run())
}

func ruleText(id, title, kind, owner, extra, body string) string {
	return fmt.Sprintf("---\n{\"id\":%q,\"title\":%q,\"kind\":%q,\"change-by\":%q%s}\n---\n\n%s\n",
		id, title, kind, owner, extra, body)
}

type fixture struct {
	t    *testing.T
	root string
}

func repository(t *testing.T) fixture {
	t.Helper()
	f := fixture{t, t.TempDir()}
	f.git("init", "-q")
	return f
}

func (f fixture) git(args ...string) {
	f.t.Helper()
	if _, err := git(f.t.Context(), f.root, args...); err != nil {
		f.t.Fatal(err)
	}
}

func (f fixture) put(name, text string) {
	f.t.Helper()
	filename := filepath.Join(f.root, name)
	if err := os.MkdirAll(filepath.Dir(filename), 0755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(filename, []byte(text), 0644); err != nil {
		f.t.Fatal(err)
	}
}

func (f fixture) text(name string) string {
	f.t.Helper()
	data, err := os.ReadFile(filepath.Join(f.root, name))
	if err != nil {
		f.t.Fatal(err)
	}
	return string(data)
}

func (f fixture) remove(name string) {
	f.t.Helper()
	if err := os.RemoveAll(filepath.Join(f.root, name)); err != nil {
		f.t.Fatal(err)
	}
}

func (f fixture) move(from, to string) {
	f.t.Helper()
	f.put(to, f.text(from))
	f.remove(from)
}

func (f fixture) seed() {
	f.t.Helper()
	f.put(subjects, registry)
	f.put(operator, ruleText("r-law001", "Keep operator approval", "lasting", "operator", "", "Preserve review."))
	f.put(child, ruleText("r-law002", "Review changes", "current", "agent", `,"also-binds":["product-root:product"]`, "Read the diff."))
	f.put(fallback, ruleText("r-law003", "Keep a root owner", "current", "agent", "", "Name the owner."))
	f.mustRun("--write")
}

func (f fixture) mustRun(args ...string) string {
	f.t.Helper()
	out, err := f.run(args...)
	if err != nil {
		f.t.Fatalf("%v: %v\n%s", args, err, out)
	}
	return out
}

func (f fixture) run(args ...string) (string, error) {
	f.t.Helper()
	var out bytes.Buffer
	err := run(f.t.Context(), &out, append([]string{"--root", f.root}, args...))
	return out.String(), err
}

func (f fixture) commit() string {
	f.t.Helper()
	f.git("add", "-A")
	f.git("-c", "user.name=Rule Fixture", "-c", "user.email=rules@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "fixture")
	oid, err := git(f.t.Context(), f.root, "rev-parse", "HEAD")
	if err != nil {
		f.t.Fatal(err)
	}
	return strings.TrimSpace(oid)
}

func TestRuleStructure(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		change     func(fixture)
	}{
		{"broken header", operator, func(f fixture) { f.put(operator, "no header") }},
		{"duplicate id", "duplicate stable ID r-law002", func(f fixture) { f.put(operator, strings.ReplaceAll(f.text(operator), "r-law001", "r-law002")) }},
		{"unknown folder", "docs/rules/unknown/rule.md", func(f fixture) { f.put("docs/rules/unknown/rule.md", f.text(child)) }},
		{"stray file", "docs/rules/extra.txt", func(f fixture) { f.put("docs/rules/extra.txt", "text") }},
		{"submodule", "docs/rules/product:reviews: submodules are not rule files", func(f fixture) {
			f.git("update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat("1", 40)+",docs/rules/product:reviews")
		}},
		{"mix", "mixes law layouts", func(f fixture) { f.put(".concord/law/specs/old.md", "old layout") }},
		{"registry", subjects, func(f fixture) { f.put(subjects, "{}") }},
		{"dead citation", "package_test.go:2: undefined rule r-dead01", func(f fixture) {
			f.put("package_test.go", "package example\n// r-dead01\n")
			f.git("add", "package_test.go")
		}},
		{"stale page", "docs/rules/README.md: missing or stale", func(f fixture) { f.put("docs/rules/README.md", "stale") }},
		{"missing page", "docs/rules/product:reviews/README.md: missing or stale", func(f fixture) { f.remove("docs/rules/product:reviews/README.md") }},
		{"empty Domain", `Domain "product:reviews" owns no rule`, func(f fixture) { f.remove(child) }},
		{"empty root", `Domain "product-root:product" owns no rule`, func(f fixture) { f.remove(operator); f.remove(fallback) }},
		{"missing parent", `Domain "product:reviews" lacks a parent`, func(f fixture) {
			f.put(subjects, strings.Replace(registry, `"parent_domain_id":"product-root:product",`, "", 1))
		}},
		{"unknown also-binds", "unknown Domain", func(f fixture) { f.put(child, strings.Replace(f.text(child), "product-root:product", "fictional", 1)) }},
		{"home also-binds", "repeat the home", func(f fixture) {
			f.put(child, strings.Replace(f.text(child), "product-root:product", "product:reviews", 1))
		}},
		{"root parent", "root must be current and parentless", func(f fixture) {
			f.put(subjects, strings.Replace(registry, `"name":"Product"`, `"name":"Product","parent_domain_id":"product:reviews"`, 1))
		}},
		{"self relation", "target is invalid or self-referential", func(f fixture) {
			f.put(subjects, strings.Replace(registry, `"architecture_relations":[]`, `"architecture_relations":[{"kind":"depends_on","target_domain_id":"product-root:product","governing_law_ids":["r-law001"]}]`, 1))
		}},
		{"unknown relation target", "target is dangling", func(f fixture) {
			f.put(subjects, strings.Replace(registry, `"architecture_relations":[]`, `"architecture_relations":[{"kind":"depends_on","target_domain_id":"product:absent","governing_law_ids":["r-law001"]}]`, 1))
		}},
		{"unknown governing rule", "not a current accepted rule", func(f fixture) {
			f.put(subjects, strings.Replace(registry, `"architecture_relations":[]`, `"architecture_relations":[{"kind":"depends_on","target_domain_id":"product:reviews","governing_law_ids":["r-miss01"]}]`, 1))
		}},
		{"malformed parent", "parent is dangling", func(f fixture) {
			f.put(subjects, strings.Replace(registry, `"parent_domain_id":"product-root:product"`, `"parent_domain_id":"product:absent"`, 1))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := repository(t)
			f.seed()
			tc.change(f)
			if _, err := f.run(); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("wanted %q; got %v", tc.want, err)
			}
		})
	}
}

func TestGeneratedRulePages(t *testing.T) {
	f := repository(t)
	f.seed()
	root := "<!-- DO NOT EDIT: generated by scripts/check-rules. -->\n\n# Rules by Domain\n\n- [Product](./whole-product/README.md) — Own product constraints.\n\n- [Reviews](./product:reviews/README.md) — Own review constraints.\n"
	page := "<!-- DO NOT EDIT: generated by scripts/check-rules. -->\n\n# Product\n\nOwn product constraints.\n\n## Rules\n\n- [Keep a root owner](./owner.md) — `r-law003`, current, change by agent\n\n- [Keep operator approval](./operator.md) — `r-law001`, lasting, change by operator\n\n## Rules from other Domains\n\n- [Review changes](../product:reviews/check.md) — `r-law002`, current, change by agent\n"
	if got := f.text("docs/rules/README.md"); got != root {
		t.Fatalf("index = %q, want %q", got, root)
	}
	if got := f.text("docs/rules/whole-product/README.md"); got != page {
		t.Fatalf("subject = %q, want %q", got, page)
	}
	f.remove("docs/rules/whole-product/README.md")
	out, err := f.run()
	if err == nil || !strings.Contains(out, page) {
		t.Fatalf("missing page did not print complete remediation: %v\n%s", err, out)
	}
	f.mustRun("--write")
	f.mustRun()
}

func TestLayoutValidatorHandoff(t *testing.T) {
	f := repository(t)
	f.put(".concord/law/old.md", "old layout")
	if out := f.mustRun(); !strings.Contains(out, "Old layout") {
		t.Fatalf("old layout message: %s", out)
	}
	f.remove(".concord")
	f.seed()
	f.mustRun()
	checker := exec.CommandContext(t.Context(), "go", "run", "./scripts/check-rules", "--root", f.root)
	checker.Dir = "../.."
	if output, err := checker.CombinedOutput(); err != nil {
		t.Fatalf("nested Go checker: %v\n%s", err, output)
	}

	script, err := filepath.Abs("../check-domain-registry.py")
	if err != nil {
		t.Fatal(err)
	}
	checked := exec.CommandContext(t.Context(), "python3", script, "--root", f.root)
	output, err := checked.CombinedOutput()
	if err != nil || !strings.Contains(string(output), "scripts/check-rules owns the Domain checks") {
		t.Fatalf("nested Domain checker: %v\n%s", err, output)
	}
}

func TestOperatorRuleApproval(t *testing.T) {
	const approved = "Operator-approved: r-law001 https://example.invalid/approval\n"
	const wanted = "add `Operator-approved: r-law001 <https link>`"
	for _, tc := range []struct {
		name, body, want, wantLog string
		oldBase                   bool
		before                    func(fixture)
		edit                      func(fixture)
	}{
		{name: "delete lasting rule", want: "retired", edit: func(f fixture) { f.remove(operator) }},
		{name: "operator body edit", want: "body changed", edit: func(f fixture) { f.put(operator, strings.ReplaceAll(f.text(operator), "Preserve", "Require")) }},
		{name: "approved change", body: "<!--\n" + approved + "-->\n",
			wantLog: `Accepted approval: r-law001 "` + operator + `" https://example.invalid/approval` + "\n", edit: func(f fixture) { f.put(operator, strings.ReplaceAll(f.text(operator), "Preserve", "Require")) }},
		{name: "header only", want: "title changed", edit: func(f fixture) {
			f.put(operator, strings.ReplaceAll(f.text(operator), "Keep operator approval", "Retain operator approval"))
		}},
		{name: "downgrade", want: "change-by changed from operator to agent", edit: func(f fixture) {
			f.put(operator, strings.NewReplacer(`"lasting"`, `"current"`, `"operator"`, `"agent"`).Replace(f.text(operator)))
		}},
		{name: "upgrade", want: "change-by changed from agent to operator", before: func(f fixture) {
			f.put(operator, strings.NewReplacer(`"lasting"`, `"current"`, `"operator"`, `"agent"`).Replace(f.text(operator)))
		}, edit: func(f fixture) { f.put(operator, strings.ReplaceAll(f.text(operator), `"agent"`, `"operator"`)) }},
		{name: "Domain move", want: "moved to another Domain", edit: func(f fixture) { f.move(operator, "docs/rules/product:reviews/operator.md") }},
		{name: "old base", want: "added", oldBase: true, edit: func(f fixture) { f.remove(".concord"); f.seed() }},
		{name: "old head", want: "retired", edit: func(f fixture) { f.remove("docs"); f.put(".concord/law/old.md", "old layout") }},
		{name: "stale approval", body: approved, want: "stale Operator-approved line", edit: func(f fixture) { f.move(operator, "docs/rules/whole-product/new.md") }},
		{name: "file rename", edit: func(f fixture) { f.move(operator, "docs/rules/whole-product/new.md") }},
		{name: "agent rule edit", edit: func(f fixture) { f.put(child, strings.ReplaceAll(f.text(child), "Read", "Summarize")) }},
		{name: "link repair", before: func(f fixture) { f.put(operator, f.text(operator)+"\nRead [review](../product:reviews/check.md).\n") }, edit: func(f fixture) {
			f.move(child, "docs/rules/product:reviews/new.md")
			f.put(operator, strings.ReplaceAll(f.text(operator), "check.md", "new.md"))
		}},
		{name: "reference link repair needs approval", want: "body changed", before: func(f fixture) {
			f.put(operator, f.text(operator)+"\nRead [review][check].\n\n[check]: ../product:reviews/check.md\n")
		}, edit: func(f fixture) {
			f.move(child, "docs/rules/product:reviews/new.md")
			f.put(operator, strings.ReplaceAll(f.text(operator), "check.md", "new.md"))
		}},
		{name: "fragment change needs approval", want: "body changed", before: func(f fixture) {
			f.put(operator, f.text(operator)+"\nRead [rule](./owner.md#owner).\n")
		}, edit: func(f fixture) {
			f.put(operator, strings.ReplaceAll(f.text(operator), "#owner", "#another"))
		}},
		{name: "link text change needs approval", want: "body changed", before: func(f fixture) {
			f.put(operator, f.text(operator)+"\nRead [owner](./owner.md).\n")
		}, edit: func(f fixture) {
			f.put(operator, strings.ReplaceAll(f.text(operator), "[owner]", "[different text]"))
		}},
		{name: "body with NUL cannot waive approval", want: "body changed", before: func(f fixture) {
			f.put(operator, f.text(operator)+"\nRead [review](../product:reviews/check.md).\x00\n")
		}, edit: func(f fixture) {
			f.move(child, "docs/rules/product:reviews/new.md")
			f.put(operator, strings.ReplaceAll(f.text(operator), "check.md", "new.md"))
		}},
		{name: "entity-encoded destination needs approval", want: "body changed", before: func(f fixture) {
			f.put(operator, f.text(operator)+"\nRead [review](../product:reviews/check.md).\n")
		}, edit: func(f fixture) {
			f.move(child, "docs/rules/product:reviews/&copy;.md")
			f.put(operator, strings.ReplaceAll(f.text(operator), "check.md", "&copy;.md"))
		}},
		{name: "same path retargeted to another rule", want: "an unchanged link reaches a different rule", before: func(f fixture) {
			f.put(operator, f.text(operator)+"\nRead [review](../product:reviews/check.md).\n")
		}, edit: func(f fixture) {
			f.move(child, "docs/rules/product:reviews/new.md")
			f.put(child, ruleText("r-law004", "Review exceptions", "current", "agent", "", "Review exceptions."))
		}},
		{name: "changed destination rule", want: "body changed", before: func(f fixture) { f.put(operator, f.text(operator)+"\nRead [rule](./owner.md).\n") }, edit: func(f fixture) {
			f.put(operator, strings.ReplaceAll(f.text(operator), "./owner.md", "../product:reviews/check.md"))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := repository(t)
			if tc.oldBase {
				f.put(".concord/law/old.md", "old layout")
			} else {
				f.seed()
			}
			if tc.before != nil {
				tc.before(f)
			}
			f.mustRun("--write")
			base := f.commit()
			tc.edit(f)
			f.mustRun("--write")
			f.commit()
			f.put("pr-body", tc.body)
			out, err := f.run("--base", base, "--pr-body-file", filepath.Join(f.root, "pr-body"))
			if tc.wantLog != "" && !strings.Contains(out, tc.wantLog) {
				t.Fatalf("wanted log line %q in %q", tc.wantLog, out)
			}
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else {
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("wanted %q; got %v", tc.want, err)
				}
				if tc.body == "" && (!strings.Contains(err.Error(), wanted) || !strings.Contains(err.Error(), "/operator.md: ")) {
					t.Fatalf("missing the rule file or exact approval instruction: %v", err)
				}
			}
		})
	}
}

func TestOldLayoutIgnoresApprovalText(t *testing.T) {
	f := repository(t)
	f.put(".concord/law/old.md", "old layout")
	base := f.commit()
	f.put(".concord/law/old.md", "changed old layout")
	f.commit()
	f.put("pr-body", "Operator-approved: the plan, in review\n")
	f.mustRun("--base", base, "--pr-body-file", filepath.Join(f.root, "pr-body"))
}

func TestApprovalIgnoresChangesOnlyOnTheBase(t *testing.T) {
	f := repository(t)
	f.seed()
	fork := f.commit()
	f.put(operator, strings.ReplaceAll(f.text(operator), "Preserve", "Require"))
	base := f.commit()
	f.git("checkout", "-q", "--detach", fork)
	f.put(fallback, strings.ReplaceAll(f.text(fallback), "Name", "Record"))
	head := f.commit()
	f.put("pr-body", "")
	f.mustRun("--base", base, "--head", head, "--pr-body-file", filepath.Join(f.root, "pr-body"))
}

func TestQueueApprovalBase(t *testing.T) {
	f := repository(t)
	f.seed()
	f.commit()

	// The earlier queue entry enacted its own operator rule change. The event
	// base points at that entry, so its approval must not be asked of this PR.
	f.put(operator, strings.ReplaceAll(f.text(operator), "Preserve", "Require"))
	f.mustRun("--write")
	base := f.commit()
	f.put(fallback, strings.ReplaceAll(f.text(fallback), "Name", "Record"))
	head := f.commit()
	f.put("pr-body", "")
	f.mustRun("--base", base, "--head", head, "--pr-body-file", filepath.Join(f.root, "pr-body"))
}
