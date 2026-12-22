// Registers one prototype's tools the way the released adapter registers its own:
// as direct tools, refused for the helper roles that may not write work state.
import { spawn, spawnSync } from "node:child_process"

const program = `${import.meta.dirname}/../${process.env.CORE_DIRECTION_ROUTE}.py`

function run(name, args, context, directory) {
  return new Promise((resolve, reject) => {
    const child = spawn("python3", [program, "call", name], {
      cwd: directory, signal: context.signal, env: { ...process.env, CONCORD_SESSION: context.sessionID },
    })
    let output = ""
    let errors = ""
    child.stdout.on("data", (part) => { output += part })
    child.stderr.on("data", (part) => { errors += part })
    child.on("error", reject)
    child.on("close", (code) => code === 0 || code === 3
      ? resolve({ content: output.trim(), metadata: {} })
      : reject(new Error(`${name} failed: ${errors.trim().split("\n").at(-1)}`)))
    child.stdin.end(JSON.stringify(args))
  })
}

export default {
  id: "concord",
  async setup(ctx) {
    const listed = spawnSync("python3", [program, "schemas"], { encoding: "utf8" })
    if (listed.status !== 0) throw new Error(listed.stderr)
    const tools = JSON.parse(listed.stdout)
    await ctx.tool.transform((editor) => {
      for (const tool of tools) {
        editor.add({
          ...tool,
          options: { codemode: false },
          execute: async (args, context) => {
            if (tool.name === "concord_work_record" && context.agent !== "Concord") {
              throw new Error(`${tool.name} is refused for ${context.agent}: only the driving agent writes the work record`)
            }
            const session = await ctx.session.get({ sessionID: context.sessionID })
            return run(tool.name, args, context, session.location.directory)
          },
        })
      }
    })
  },
}
