import type { Plugin } from "@opencode/plugin"
import type { ToolHooks } from "@opencode/plugin/promise/tool"
import { shellCheckRoles } from "./generated-primary-profiles"

// The host's permission rules decide on parts of a shell command, so this check
// judges the whole command text (CD-0149 D5). It is not a sandbox.

type Call = ToolHooks["execute.before"]
type Allowed = (typeof shellCheckRoles)[string]["allowed"]

// A brace group the shell leaves as text, such as HEAD@{1}. Lists and ranges expand.
const PLAIN_BRACES = /^\{[A-Za-z0-9_.@^~+:/-]*\}/

// readCommands returns the simple commands in text, each as its words, or why
// text does not read as plain commands.
function readCommands(text: string): string[][] | string {
  const commands: string[][] = []
  let words: string[] = []
  let word: string | undefined
  const endWord = () => {
    if (word !== undefined) words.push(word)
    word = undefined
  }
  const endCommand = () => {
    endWord()
    if (words.length) commands.push(words)
    words = []
  }
  for (let i = 0; i < text.length; i++) {
    const c = text[i]
    const next = text[i + 1]
    if (c === "'") {
      const end = text.indexOf("'", i + 1)
      if (end < 0) return "an unclosed quote"
      word = (word ?? "") + text.slice(i + 1, end)
      i = end
    } else if (c === '"') {
      word ??= ""
      for (i++; text[i] !== '"'; i++) {
        if (i >= text.length) return "an unclosed quote"
        if (text[i] === "$" || text[i] === "`") return `\`${text[i]}\` inside double quotes`
        if (text[i] === "\\" && '$`"\\\n'.includes(text[i + 1])) return "a backslash escape inside double quotes"
        word += text[i]
      }
    } else if (c === " " || c === "\t") {
      endWord()
    } else if (c === "\n" || c === ";" || c === "|" || c === "&") {
      if (c === "|" && next === "&") return "`|&`"
      if (c === "&" && next !== "&") return "a background `&`"
      if (c === next && (c === "|" || c === "&")) i++
      endCommand()
    } else if ("<>$`\\()".includes(c) || (c === "#" && word === undefined)) {
      return `an unquoted \`${c}\``
    } else if (c === "{" || c === "}") {
      const group = PLAIN_BRACES.exec(text.slice(i))?.[0]
      if (!group || group.includes("..")) return "an unquoted brace"
      word = (word ?? "") + group
      i += group.length - 1
    } else if ("*?[".includes(c) && (!word || word.startsWith("-"))) {
      return `an unquoted \`${c}\` that can expand to an option`
    } else {
      word = (word ?? "") + c
    }
  }
  endCommand()
  return commands
}

const listed = (words: string[], allowed: Allowed) =>
  allowed.some((prefix) => prefix.every((word, i) => words[i] === word))

// Git writes to a file under --output or an abbreviation of it.
const writesFile = (word: string) => {
  const name = word.split("=")[0]
  return name.length > 2 && "--output".startsWith(name)
}

// Why an allowed Git command does more than read.
function gitReason(words: string[]): string | undefined {
  if (words.some(writesFile)) return "Git's --output option"
  if (words.includes("--help")) return "Git's --help option, which starts a viewer"
  // Git starts another program to check a signature.
  const checksSignature = (word: string) => word.startsWith("--show-sig") || /%[-+ ]?G/.test(word)
    || (words[1] === "tag" && word.includes("signature"))
  if (words.some(checksSignature)) return "a Git signature check"
}

// gh starts a browser under --web, or -w alone or after its options that take no value.
const opensBrowser = (word: string) => /^--web(=|$)|^-[acdv]*w/.test(word)

function judge(commands: string[][], allowed: Allowed): string | undefined {
  for (const words of commands) {
    if (!listed(words, allowed)) return `\`${words[0]}\` does not start an allowed command`
    const reason = words[0] === "git" ? gitReason(words) : undefined
    if (reason) return reason
    if (words[0] === "gh" && words.some(opensBrowser)) return "gh's --web option"
  }
}

// The check asks about a lone unlisted command itself when its first word is one
// of these, is an assignment or holds whitespace. The host's rules judge any other.
const CHECK_ASKS = new Set([
  "cd", "chdir", "popd", "pushd", "push-location", "set-location",
  "declare", "typeset", "local", "export", "readonly", "unset", "unsetenv",
  "!", "repeat", "coproc", "time", "function",
])
const ASSIGNMENT = /^[A-Za-z_]\w*(\[.*\])?\+?=/s

const hostDecides = ([first]: string[]) => !CHECK_ASKS.has(first) && !ASSIGNMENT.test(first) && !/\s/.test(first)

// The input holding the command a call runs in a shell; undefined when it runs none.
function shellInput(call: Call): { command?: unknown } | undefined {
  const input = call.input as { command?: unknown; action?: { type?: unknown; command?: unknown } } | undefined
  if (call.tool === "shell") return input ?? {}
  // The scheduling tool has a second name when called at the top level.
  const schedules = call.tool === "automation_create" || call.tool === "automation.create"
  if (schedules && input?.action?.type === "shell") return input.action
}

export function createShellCheck(permission: Plugin.Context["permission"]) {
  return async (call: Call): Promise<void> => {
    if (!Object.hasOwn(shellCheckRoles, call.agent)) return
    const { mode, allowed } = shellCheckRoles[call.agent]
    const input = shellInput(call)
    if (!input) return
    const text = input.command
    if (typeof text !== "string") throw new Error("Concord shell check refused this call: it has no command text.")

    const commands = readCommands(text)
    if (mode === "ask" && typeof commands !== "string" && commands.length === 1
      && !listed(commands[0], allowed) && hostDecides(commands[0])) return
    const reason = typeof commands === "string" ? commands : judge(commands, allowed)
    if (reason === undefined) return

    if (mode === "refuse") {
      throw new Error(`Concord shell check refused this command: ${reason}. Write the read as one plain allowed command and quote patterns.`)
    }
    // The host matches this text against the agent's allow rules, so it must not
    // start with anything the command supplied.
    await permission.assert({
      sessionID: call.sessionID,
      agent: call.agent,
      action: "shell",
      resources: [`Concord shell check: ${reason}. Command: ${text}`],
    })
  }
}
