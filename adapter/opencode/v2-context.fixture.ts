import type { Plugin } from "@opencode/plugin"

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
