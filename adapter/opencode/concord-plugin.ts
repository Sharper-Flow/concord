import type { Plugin } from "@opencode/plugin"
import { concordNamespace, domain, onDemandToolEntries, product_view, work_browse, work_trace } from "./concord"
import { contractToolExposure } from "./generated-contracts"
import { createAgentSwitchNotice } from "./agent-switch-hook"
import { guardPrimaryRole } from "./primary-role"
import { createShellCheck } from "./shell-check"

const directDefinitions = new Map([product_view, work_browse, work_trace, domain].map((definition) => [definition.name, definition]))

export default {
  id: "concord",
  async setup(ctx) {
    const agentSwitch = createAgentSwitchNotice()
    await ctx.tool.transform((editor) => {
      const direct = Object.entries(contractToolExposure).flatMap(([name, exposure]) => {
        if (exposure !== "direct") return []
        const definition = directDefinitions.get(name)
        if (!definition) throw new Error(`No direct Concord definition for ${name}`)
        return [{ definition, permission: name }]
      })
      const entries = onDemandToolEntries().map((definition) => ({ definition, permission: definition.options.permission }))
      if (entries.length) editor.namespace(concordNamespace)
      for (const { definition, permission } of [...direct, ...entries]) {
        const guarded = guardPrimaryRole(permission, definition)
        editor.add({
          ...definition,
          input: structuredClone(definition.input),
          execute: (args, context) => guarded.execute(args, {
            sessionID: context.sessionID,
            agent: context.agent,
            messageID: context.messageID,
            signal: context.signal,
            sessionDirectory: async () => (await ctx.session.get({ sessionID: context.sessionID })).location.directory,
          }),
        })
      }
    })
    await ctx.session.hook("context", agentSwitch.context)
    await ctx.tool.hook("execute.before", createShellCheck(ctx.permission))
  },
} satisfies Plugin.Plugin
