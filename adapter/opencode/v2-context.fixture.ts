import type { Plugin } from "@opencode/plugin"
import { contractOnDemandEntries, contractToolExposure } from "./generated-contracts"

export function fakeV2Context(get: (input: { sessionID: string }) => Promise<any> = async () => ({ location: { directory: "/synthetic/project" } })) {
  const tools: any[] = []
  const namespaces: Array<{ name: string; description: string }> = []
  const hooks: Array<{ name: string; hook: any }> = []
  const context = {
    location: { directory: "/synthetic/project" },
    tool: {
      transform: async (transform: any) => transform({ add: (tool: any) => tools.push(tool), namespace: (value: (typeof namespaces)[number]) => namespaces.push(value) }),
      hook: async () => {},
    },
    session: { get, hook: async (name: string, hook: any) => { hooks.push({ name, hook }) } },
  } as unknown as Plugin.Context
  return { context, tools, hooks, namespaces }
}

export function invokeRegisteredConcordTool(
  tools: ReturnType<typeof fakeV2Context>["tools"],
  canonicalTool: string,
  request: { operation: string; input: Record<string, unknown> },
  context: Omit<Parameters<typeof import("./concord").product_view.execute>[1], "sessionDirectory">,
) {
  const { operation, input } = request
  const { action_id, ...actionInput } = input
  const entry = contractOnDemandEntries.find(candidate => candidate.tool === canonicalTool && candidate.operation === operation
    && (!("action_id" in candidate) || candidate.action_id === action_id))
  const direct = contractToolExposure[canonicalTool as keyof typeof contractToolExposure] === "direct"
  if (!entry && !direct) throw new Error(`No Concord entry for ${canonicalTool}.${operation}${action_id ? `/${action_id}` : ""}`)
  const name = entry?.name ?? canonicalTool
  const registered = tools.find(tool => tool.name === name)
  if (!registered) throw new Error(`Concord tool ${name} was not registered`)
  return registered.execute(entry ? ("action_id" in entry ? actionInput : input) : { request }, context)
}
