package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sharper-flow/concord/internal/gittest"
	"github.com/sharper-flow/concord/internal/rulefile"
	"github.com/sharper-flow/concord/internal/testenv"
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
	dir := testenv.ScrubEnv()
	code := m.Run()
	os.Exit(testenv.Cleanup(dir, code))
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
	page := f.text("docs/rules/whole-product/README.md")
	local, inherited, found := strings.Cut(page, "## Rules from other Domains")
	if !found || !strings.Contains(local, "](./operator.md)") || !strings.Contains(local, "](./owner.md)") {
		t.Fatalf("subject page does not list both home rules before the cross-Domain section:\n%s", page)
	}
	if !strings.Contains(inherited, "](../product:reviews/check.md)") {
		t.Fatalf("cross-Domain section does not link to the review rule:\n%s", inherited)
	}
	index := f.text("docs/rules/README.md")
	if !strings.Contains(index, "](./whole-product/README.md)") || !strings.Contains(index, "](./product:reviews/README.md)") {
		t.Fatalf("index does not link to both Domain pages:\n%s", index)
	}
	f.remove("docs/rules/whole-product/README.md")
	out, err := f.run()
	if err == nil || !strings.Contains(out, page) {
		t.Fatalf("missing page did not print complete remediation: %v\n%s", err, out)
	}
	f.mustRun("--write")
	f.mustRun()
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
		{name: "code span needs approval", want: "body changed", before: func(f fixture) {
			f.put(operator, f.text(operator)+"\nRead `[review](../product:reviews/check.md)`.\n")
		}, edit: renameReviewTarget},
		{name: "backtick fence needs approval", want: "body changed", before: func(f fixture) {
			f.put(operator, f.text(operator)+"\n```markdown\n[review](../product:reviews/check.md)\n```\n")
		}, edit: renameReviewTarget},
		{name: "tilde fence needs approval", want: "body changed", before: func(f fixture) {
			f.put(operator, f.text(operator)+"\n~~~markdown\n[review](../product:reviews/check.md)\n~~~\n")
		}, edit: renameReviewTarget},
		{name: "indented code needs approval", want: "body changed", before: func(f fixture) {
			f.put(operator, f.text(operator)+"\n    [review](../product:reviews/check.md)\n")
		}, edit: renameReviewTarget},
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

func TestOperatorRuleLinkForms(t *testing.T) {
	const target = "../product:reviews/check.md"
	const form = "this rule needs the operator's approval to change. Use [label](relative/path.md) only in the body and <name> for placeholders. No web addresses, email-like text, //, backslashes, HTML tags, comments or entities, or Mermaid diagrams. If the approved wording needs another form, stop and ask; do not reword it or move its meaning elsewhere."
	for _, tc := range []struct {
		name, text string
		refuse     bool
	}{
		{"escaped punctuation", `[a](../product:reviews/check\.md)`, true},
		{"entity", `[a](../product:reviews/check&#46;md)`, true},
		{"named entity", `[a](../product:reviews/check&period;md)`, true},
		{"parentheses", `[a](../product:reviews/check(1).md)`, true},
		{"root relative", `[a](/docs/rules/product:reviews/check.md)`, true},
		{"scheme relative", `[a](//example.org/docs/rules/check.md)`, true},
		{"other scheme", `[a](http://example.org)`, true},
		{"mailto", `[a](mailto:help@example.org)`, true},
		{"definition", "[Note]: " + target, true},
		{"definition with inline link", "[Note]: [a](" + target + ")", true},
		{"nested definition label", "[[Note]: a](" + target + ")", true},
		{"full reference", "[a][Note]", true},
		{"collapsed reference", "[a][]", true},
		{"escaped reference label", "[a\\]]: " + target, true},
		{"multiline reference label", "[a\nb]: " + target, true},
		{"nested label", "[a [b]](" + target + ")", true},
		{"escaped label", "[a\\!b](" + target + ")", true},
		{"escaped opening bracket", "\\[a](" + target + ")", true},
		{"multiline label", "[a\nb](" + target + ")", true},
		{"title", `[a](` + target + ` "title")`, true},
		{"angle destination", "[a](<" + target + ">)", true},
		{"percent encoding", "[a](../product:reviews/%63heck.md)", true},
		{"HTTPS with repeated slash", "[a](https://example.org/docs//../rules/a/b.md)", true},
		{"relative with repeated slash", "[a](../docs//../rules/a/b.md)", true},
		{"escaped HTTPS colon", `https\://github.com/docs/rules/a/b.md`, true},
		{"escaped HTTPS slash", `https:\//github.com/docs/rules/a/b.md`, true},
		{"escaped www period", `www\.example.org`, true},
		{"web address hidden in label", "[https://github.com/docs/rules/a/b.md `](a.md)`", true},
		{"web address across code", "`x [a`](https://github.com/docs/x)/../rules/a/b.md", true},
		{"relative link hidden in label", "[relative/path.md `](a.md)`", true},
		{"relative link across code", "`x [a`](docs/x)/../rules/a/b.md", true},
		{"paired label ticks straddle code", "`x [a `code`](a.md) tail`", true},
		{"adjacent code delimiters", "[a `one``two`](a.md)", true},
		{"literal backslash", `Use C:\file as an example.`, true},
		{"standalone entity", "Read &amp; write.", true},
		{"leaves repository", "[a](../../../../outside.md)", true},
		{"HTML block", "<div>\n[a](" + target + ")\n</div>", true},
		{"destination without label", "](" + target + ")", true},
		{"raw HTML", `<a href="../product:reviews/check.md">a</a>`, true},
		{"HTML image", `<img src="../product:reviews/check.md">`, true},
		{"autolink", "<https://example.org>", true},
		{"email autolink", "<help@example.org>", true},
		{"bare HTTPS", "https://example.org", true},
		{"bare www", "www.example.org", true},
		{"bare email", "help@example.org", true},
		{"image with title", `![a](` + target + ` "title")`, true},
		{"unsupported in code", "`[a](<" + target + ">)`", true},
		{"Mermaid href in quoted list", "> - ````{.MeRmAiD}\n>   graph TD\n>   click A href \"https:/github.com/example/docs/rules/a/b.md\"\n>   ````", true},
		{"Mermaid tilde fence", "  ~~~~~mermaid\n  graph TD\n  click A \"/docs/rules/a/b.md\"\n  ~~~~~", true},
		{"ordinary click instruction", `click the "Save" button`, false},
		{"ordinary code fence", "```go\nfmt.Println(1)\n```", false},
		{"ordinary prose", "- [ ] [the words]\n- [x] done\nUse `docs/rules/<folder>/<name>.md`.", false},
		{"relative link", "[a](" + target + ")", false},
		{"relative link and anchor", "[a](" + target + "#anchor)", false},
		{"local anchor", "[a](#anchor)", false},
		{"relative image", "![a](" + target + ")", false},
		{"HTTPS link", "[a](https://example.org/path#anchor)", true},
		{"spaced brackets", "[words] (text)", false},
		{"bare placeholder", "Use <path_name-2>.", false},
		{"paired code in label", "[read `example`](a.md)", false},
		{"separate code span", "Use `example`, then [read `more`](a.md).", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := repository(t)
			f.seed()
			f.put(child, ruleText("r-law002", "Review changes", "current", "agent", `,"also-binds":["product-root:product"]`, tc.text))
			f.mustRun()
			f.put(operator, ruleText("r-law001", "Keep operator approval", "lasting", "operator", "", tc.text))
			_, err := f.run()
			line := 5
			if strings.HasPrefix(tc.name, "multiline ") {
				line = 6
			}
			if tc.name == "HTML block" {
				line = 7 // The bare opener is allowed; the closing tag is not.
			}
			diagnostic := fmt.Sprintf("%s:%d: %s", operator, line, form)
			if (tc.refuse && (err == nil || !strings.Contains(err.Error(), diagnostic))) || (!tc.refuse && err != nil) {
				t.Fatalf("operator check = %v, want %q: %v", err, diagnostic, tc.refuse)
			}
		})
	}
}

func TestOperatorRuleHeaderLinkForms(t *testing.T) {
	for _, tc := range []struct {
		name, title, mark string
		refuse            bool
	}{
		{"plain address", `"Read https://github.com/example/docs/rules/a/b.md"`, "operator", true},
		{"www address", `"Read www.example.org"`, "operator", true},
		{"escaped address", `"Read https:\u002f\u002fgithub.com/example/docs/rules/a/b.md"`, "operator", true},
		{"decoded newline still points to the source line", `"Read this\nand https:\u002f\u002fexample.org"`, "operator", true},
		{"link-shaped text", `"Read [the rule](a.md)"`, "operator", true},
		{"ordinary title and JSON quotation", `"Keep \"exact wording\" and [context] together"`, "operator", false},
		{"agent title", `"Read https://github.com/example/docs/rules/a/b.md"`, "agent", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := repository(t)
			f.seed()
			f.put(operator, fmt.Sprintf("---\n{\n  \"id\": \"r-law001\",\n  \"title\": %s,\n  \"kind\": \"current\",\n  \"change-by\": %q\n}\n---\n\nKeep the review.\n", tc.title, tc.mark))
			_, err := f.run("--write")
			const diagnostic = "docs/rules/whole-product/operator.md:4: this rule needs the operator's approval to change"
			if (tc.refuse && (err == nil || !strings.Contains(err.Error(), diagnostic))) || (!tc.refuse && err != nil) {
				t.Fatalf("header check = %v, want line 4 refusal: %v", err, tc.refuse)
			}
		})
	}
}

func TestOperatorRuleAlsoBindsLinkForm(t *testing.T) {
	f := repository(t)
	f.seed()
	f.put(subjects, strings.ReplaceAll(registry, "product:reviews", "www.example.org"))
	f.move(child, "docs/rules/www.example.org/check.md")
	f.remove("docs/rules/product:reviews")
	f.put(operator, "---\n{\n  \"id\": \"r-law001\",\n  \"title\": \"Keep operator approval\",\n  \"kind\": \"lasting\",\n  \"change-by\": \"operator\",\n  \"also-binds\": [\n    \"www.example.org\"\n  ]\n}\n---\n\nPreserve review.\n")
	_, err := f.run("--write")
	if err == nil || !strings.Contains(err.Error(), operator+":8: this rule needs the operator's approval to change") {
		t.Fatalf("also-binds check = %v, want line 8 refusal", err)
	}
}

func TestOperatorRuleLinkApprovalBoundary(t *testing.T) {
	const bad = "[review](<../product:reviews/check.md>)"
	const good = "[review](../product:reviews/check.md)"
	const diagnostic = "Use [label](relative/path.md)"
	for _, tc := range []struct {
		name, baseMark, headMark, headBody, want string
	}{
		{"repaired form", "operator", "operator", good, "body changed"},
		{"invalid promoted rule", "agent", "operator", bad, diagnostic},
		{"invalid new rule", "", "operator", bad, diagnostic},
		{"valid promoted rule", "agent", "operator", good, "change-by changed from agent to operator"},
		{"demoted rule", "operator", "agent", bad, "change-by changed from operator to agent"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := repository(t)
			f.seed()
			put := func(mark, body string) {
				f.put(operator, ruleText("r-law001", "Keep operator approval", "current", mark, "", body))
			}
			if tc.baseMark == "" {
				f.remove(operator)
			} else {
				put(tc.baseMark, good)
			}
			f.mustRun("--write")
			if tc.baseMark != "" {
				put(tc.baseMark, bad)
			}
			base := f.commit()
			put(tc.headMark, good)
			f.mustRun("--write")
			put(tc.headMark, tc.headBody)
			head := f.commit()
			// Valid working files must not hide an invalid committed --head,
			// even when a PR body supplies the operator's approval.
			put(tc.headMark, good)
			var body string
			if tc.want == diagnostic {
				body = "Operator-approved: r-law001 https://example.invalid/approval\n"
			}
			f.put("pr-body", body)
			_, err := f.run("--base", base, "--head", head, "--pr-body-file", filepath.Join(f.root, "pr-body"))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("wanted %q; got %v", tc.want, err)
			}
		})
	}
}

func TestOperatorRuleLinkDiagnostics(t *testing.T) {
	f := repository(t)
	f.seed()
	valid := f.text(operator)
	base := f.commit()
	invalid := valid + "\nRead https://example.org.\n"
	f.put(operator, invalid)
	badHead := f.commit()
	f.put("pr-body", "")
	for _, tc := range []struct {
		name, head, working string
	}{
		{"both snapshots", badHead, invalid},
		{"committed head only", badHead, valid},
		{"working tree only", base, invalid},
		{"without base", "", invalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f.put(operator, tc.working)
			var args []string
			if tc.head != "" {
				args = []string{"--base", base, "--head", tc.head, "--pr-body-file", filepath.Join(f.root, "pr-body")}
			}
			_, err := f.run(args...)
			const prefix = "docs/rules/whole-product/operator.md:7: this rule needs the operator's approval to change"
			if err == nil || strings.Count(err.Error(), prefix) != 1 {
				t.Fatalf("want one format diagnostic; got %v", err)
			}
		})
	}
}

func TestOperatorRuleApprovalBodies(t *testing.T) {
	const destination = "../product:reviews/check.md"
	const renamed = "../product:reviews/new.md"
	const link = "[review](" + destination + ")"
	const relocated = "[review](" + renamed + ")"
	const nul = "[review](\x00r-law002\x00)"
	const retarget = "an unchanged link reaches a different rule or none"
	const changed = "body changed"
	for _, tc := range []struct {
		name, old, updated, want string
		oldPathReused            bool
	}{
		{"real repair", "Read " + link, "Read " + relocated, "", false},
		{"invalid slash run cannot waive repair", "Read " + strings.ReplaceAll(link, "/check.md", "//check.md"), "Read " + relocated, changed, false},
		{"anchor repair", "Read [review](" + destination + "#anchor)", "Read [review](" + renamed + "#anchor)", "", false},
		{"anchor target taken over", "Read [review](" + destination + "#anchor)", "", retarget, true},
		{"image target taken over", "Read !" + link, "", retarget, true},
		{"code span elsewhere", "Read `review` and " + link, "", retarget, true},
		{"link in parentheses", "Read (" + link + ").", "", retarget, true},
		{"indented list link", "- Read\n  " + link, "", retarget, true},
		{"missing target", "Read `review` and " + link, "", retarget, false},
		{"NUL replaces link", "Read " + link, "Read " + nul, changed, false},
		{"link replaces NUL", "Read " + nul, "Read " + relocated, changed, false},
		{"unchanged NUL body retargets link", "\x00 Read " + link, "", retarget, true},
		{"bullet list code", "-     " + link, "-     " + relocated, changed, false},
		{"ordered list code", "1.      " + link, "1.      " + relocated, changed, false},
		{"nested bullet code", "- -     " + link, "- -     " + relocated, changed, false},
		{"nested ordered code", "- 1.     " + link, "- 1.     " + relocated, changed, false},
		{"tab before link", "Read\t " + link, "Read\t " + relocated, changed, false},
		{"repair with unchanged code span", "Read `review` and " + link, "Read `review` and " + relocated, changed, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			updated := tc.updated
			if updated == "" {
				updated = tc.old
			}
			before := approvalBodyLayout(tc.old, child)
			after := approvalBodyLayout(updated, "docs/rules/product:reviews/new.md")
			if tc.oldPathReused {
				after.rules["r-law004"] = rule{file: child}
			}
			want := tc.want
			if want != "" {
				want = operator + ": " + want
			}
			if got := operatorChanges(before, after)["r-law001"]; got != want {
				t.Fatalf("approval finding = %q, want %q", got, want)
			}
		})
	}
}

func approvalBodyLayout(body, target string) layout {
	return layout{rules: map[string]rule{
		"r-law001": {header: rulefile.Header{ChangeBy: "operator"}, file: operator, folder: "product:reviews", body: body},
		"r-law002": {file: target},
	}}
}

func renameReviewTarget(f fixture) {
	f.move(child, "docs/rules/product:reviews/new.md")
	f.put(operator, strings.ReplaceAll(f.text(operator), "check.md", "new.md"))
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
