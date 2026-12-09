import { realpathSync } from "node:fs"
import { dirname, join } from "node:path"
import { pathToFileURL } from "node:url"

// The installer registers this file's real directory, never current/adapter/opencode.
// OpenCode loads a registered plugin when a location boots but resolves its path once per
// server process, so a location that boots after an upgrade re-points current gets no
// plugin. This entry resolves current once per data root and process, and every later
// location and reload of this module reuses the loaded adapter. Its core calls
// use the current installation. The cache lives on globalThis because a reload
// creates a new module instance.
const root = dirname(import.meta.dir)
const key = Symbol.for("concord.adapter-entry.modules")
const globals = globalThis as Record<symbol, unknown>
const modules = (globals[key] ??= new Map<string, Promise<{ default: unknown }>>()) as Map<string, Promise<{ default: unknown }>>
let release = modules.get(root)
if (!release) {
  const directory = realpathSync(join(root, "current"))
  release = import(pathToFileURL(join(directory, "adapter/opencode/index.ts")).href)
  modules.set(root, release)
}
export default (await release).default
