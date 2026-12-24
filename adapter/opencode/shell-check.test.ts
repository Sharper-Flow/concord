import { expect, test } from "bun:test"
import type { Plugin } from "@opencode/plugin"
import { createShellCheck } from "./shell-check"

const UTILITIES = ["concord-explore", "concord-advisor"]
const PLANNER = "Concord-Planner"

type Request = { sessionID: string; agent: string; action: string; resources: readonly string[] }

function host(reply: () => Promise<void> = async () => {}) {
  const asked: string[] = []
  const requests: Request[] = []
  const check = createShellCheck({
    assert: async (request: Request) => {
      requests.push(request)
      asked.push(...request.resources)
      await reply()
    },
  } as unknown as Plugin.Context["permission"])
  const call = (agent: string, input: unknown, tool = "shell") =>
    check({ sessionID: "session", agent, tool, input } as unknown as Parameters<typeof check>[0])
  return { asked, requests, call }
}

async function expectRefusedAndAsked(command: string) {
  const { asked, call } = host()
  for (const agent of UTILITIES) {
    await expect(call(agent, { command })).rejects.toThrow("Concord shell check refused")
  }
  expect(asked).toEqual([])
  await call(PLANNER, { command })
  expect(asked).toHaveLength(1)
  expect(asked[0]).toStartWith("Concord shell check: ")
  expect(asked[0]).toEndWith(command)
}

test.each([
  "git status",
  "git log -1 --format='%an <%ae>'",
  "git show HEAD@{1}",
  "git show 'HEAD:a b.go'",
  'git log --grep "a\\.b"',
  "git diff --output-indicator-new=x",
  "git diff -- a",
  "git ls-files 'a/*.go'",
  "git ls-files a/*.go",
  "git log -1 x#3",
  "git log --grep signature",
])("an ordinary read passes: %s", async (command) => {
  const { asked, call } = host()
  for (const agent of [...UTILITIES, PLANNER]) await call(agent, { command })
  expect(asked).toEqual([])
})

test("allowed planner commands pass when chained", async () => {
  const { asked, call } = host()
  await call(PLANNER, { command: "git status && git log -1 | wc -l; gh pr view 1\nls || du -s ." })
  expect(asked).toEqual([])
})

test("a gh repository value holding a w is not read as --web", async () => {
  const { asked, call } = host()
  await call(PLANNER, { command: "gh pr view 1 -Rowner/repo" })
  expect(asked).toEqual([])
})

test.each([
  ["an unclosed single quote", "git log 'a"],
  ["an unclosed double quote", 'git log "a'],
  ["an input redirect", "git log <a"],
  ["an output redirect", "git log >a"],
  ["a variable", "git log $A"],
  ["a backtick", "git log `a`"],
  ["a backslash", "git log a\\ b"],
  ["an opening parenthesis", "git log (a"],
  ["a closing parenthesis", "git log a)"],
  ["a background &", "git log & git status"],
  ["|&", "git log |& git status"],
  ["a comment", "git log # a"],
  ["a brace list", "git log a{b,c}"],
  ["a brace range", "git log a{1..3}"],
  ["an unmatched opening brace", "git log a{"],
  ["an unmatched closing brace", "git log a}"],
  ["a leading *", "git ls-files *"],
  ["a leading ?", "git ls-files ?a"],
  ["a leading [", "git ls-files [a]"],
  ["a glob in an option", "git ls-files --a*"],
  ["a glob after an empty quoted string", "git ls-files ''*"],
  ["a variable in double quotes", 'git log "$A"'],
  ["a backtick in double quotes", 'git log "`a`"'],
  ["an escaped $ in double quotes", 'git log "\\$a"'],
  ["an escaped backtick in double quotes", 'git log "\\`a"'],
  ["an escaped quote", 'git log "a\\"b"'],
  ["an escaped backslash in double quotes", 'git log "a\\\\b"'],
  ["a line continuation in double quotes", 'git log "a\\\nb"'],
])("text with %s is not a plain command", async (_reason, command) => {
  await expectRefusedAndAsked(command)
})

test.each([
  "git status; rm a",
  "git log -1 && git commit -m a",
  "git status\ngit branch",
  "rm a; git status",
  "git diff --output=x",
  "git log --output x",
  "git show --ou=x",
  "git diff -- --output=x",
  "git log --grep -- --output=x",
])("an unlisted command or Git output option is stopped: %j", async (command) => {
  await expectRefusedAndAsked(command)
})

test.each([
  "git status --help",
  "git log --show-signature",
  "git show --show-sig",
  "git log --format='%G?'",
  "git log --format='%-GS'",
  "git log --format='%+GK'",
  "git log --format='% GF'",
  "git tag --list --format='%(signature)'",
  "git tag --list --sort=signature",
])("a Git command that would start another program is stopped: %s", async (command) => {
  await expectRefusedAndAsked(command)
})

test.each(["rm a", "git branch"])("a utility is refused one unlisted command: %s", async (command) => {
  const { asked, call } = host()
  for (const agent of UTILITIES) {
    await expect(call(agent, { command })).rejects.toThrow("Concord shell check refused")
  }
  expect(asked).toEqual([])
})

test.each(["gh pr view 1 --web", "gh issue list -w", "gh pr view 1 --web=true", "gh pr view 1 -cw"])("the planner is asked before gh opens a browser: %s", async (command) => {
  const { asked, call } = host()
  await call(PLANNER, { command })
  expect(asked).toHaveLength(1)
})

test.each([
  "rm a",
  "git commit -m a",
  "command git status",
  "builtin cd a",
  "-a",
  "git -C a status",
  "rg export src",
  "man du",
  "npm run export",
  "git grep time",
])("one unlisted planner command is left to the host's rules: %s", async (command) => {
  const { asked, call } = host()
  await call(PLANNER, { command })
  expect(asked).toEqual([])
})

test.each([
  "cd a",
  "chdir a",
  "popd",
  "pushd a",
  "push-location a",
  "set-location a",
  "declare A",
  "typeset A",
  "local A",
  "export A",
  "readonly A",
  "unset A",
  "unsetenv A",
  "! git status",
  "repeat 1 ls",
  "coproc ls",
  "time ls",
  "function a",
  "A=1",
  "A=1 ls",
  "'git status' x",
])("the check asks the planner itself about a lone command: %s", async (command) => {
  const { asked, call } = host()
  await call(PLANNER, { command })
  expect(asked).toHaveLength(1)
  expect(asked[0]).toStartWith("Concord shell check: ")
})

test("the planner's request names the call it asks about", async () => {
  const { requests, call } = host()
  await call(PLANNER, { command: "git status > a" })
  expect(requests).toEqual([expect.objectContaining({ sessionID: "session", agent: PLANNER, action: "shell" })])
})

test("a rejected request stops the call", async () => {
  const rejection = new Error("rejected")
  const { call } = host(async () => { throw rejection })
  await expect(call(PLANNER, { command: "git status > a" })).rejects.toBe(rejection)
})

test.each(["automation_create", "automation.create"])("a command scheduled through %s is checked", async (tool) => {
  const { asked, call } = host()
  const input = { action: { type: "shell", command: "git status > a" } }
  await expect(call("concord-explore", input, tool)).rejects.toThrow("Concord shell check refused")
  await call(PLANNER, input, tool)
  expect(asked).toHaveLength(1)
})

test.each([
  ["a shell call with no command", "shell", {}],
  ["a shell call with a non-string command", "shell", { command: 1 }],
  ["a scheduled shell call with no command", "automation_create", { action: { type: "shell" } }],
])("%s is refused", async (_name, tool, input) => {
  const { call } = host()
  for (const agent of [...UTILITIES, PLANNER]) {
    await expect(call(agent, input, tool)).rejects.toThrow("no command text")
  }
})

test("other tools, scheduled prompts and other agents are untouched", async () => {
  const { asked, call } = host()
  for (const agent of [...UTILITIES, PLANNER]) {
    await call(agent, { command: "rm a > b" }, "execute")
    await call(agent, { action: { type: "prompt", prompt: "rm a > b" } }, "automation_create")
  }
  await call("Concord", { command: "rm a > b" })
  await call("concord-implement", { command: "rm a > b" })
  expect(asked).toEqual([])
})
