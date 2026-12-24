import { expect, test } from "bun:test"
import plugin from "./concord-plugin"
import { contractOperations } from "./generated-contracts"
import { fakeV2Context } from "./v2-context.fixture"

test("the OpenCode entry exposes a v2 plugin object", () => {
  expect(typeof plugin).toBe("object")
  expect(typeof (plugin as any).setup).toBe("function")
})

test("setup registers the catalog through the v2 tool editor", async () => {
  const tools: Array<any> = []
  const hooks: string[] = []
  const toolHooks: Array<{ name: string; hook: any }> = []
  await plugin.setup({
    location: { directory: "/synthetic/project" },
    tool: {
      transform: async (transform: any) => transform({ add: (tool: any) => tools.push(tool) }),
      hook: async (name: string, hook: any) => { toolHooks.push({ name, hook }) },
    },
    session: { hook: async (name: string) => { hooks.push(name) } },
  } as any)

  expect(tools.map((tool) => tool.name).sort()).toEqual([...new Set(contractOperations.map((operation) => operation.tool))].sort())
  expect(tools).toHaveLength(7)
  for (const tool of tools) {
    expect(tool.options).toEqual({ codemode: false })
    expect(tool.namespace).toBeUndefined()
    expect(tool.input.required).toEqual(["request"])
    expect(typeof tool.execute).toBe("function")
  }
  expect(hooks).toEqual(["context"])
  expect(toolHooks.map((hook) => hook.name)).toEqual(["execute.before"])
  await expect(toolHooks[0].hook({ agent: "concord-explore", tool: "shell", input: { command: "git status > a" } }))
    .rejects.toThrow("Concord shell check refused")
})

test("repeated setup registers independent tools", async () => {
  const first = fakeV2Context()
  const second = fakeV2Context()
  await Promise.all([plugin.setup(first.context), plugin.setup(second.context)])
  expect(first.tools).toHaveLength(7)
  expect(second.tools).toHaveLength(7)
  expect(first.tools.map(tool => tool.name)).toEqual(second.tools.map(tool => tool.name))
  expect(first.tools[0]).not.toBe(second.tools[0])
  const original = [...second.tools[0].input.required]
  first.tools[0].input.required.push("contaminated")
  expect(second.tools[0].input.required).toEqual(original)
})

test("agent notices do not leak between plugin setups", async () => {
  const first = fakeV2Context()
  const second = fakeV2Context()
  await plugin.setup(first.context)
  await plugin.setup(second.context)
  const one: any = { sessionID: "same-session", agent: "first", system: [] }
  const two: any = { sessionID: "same-session", agent: "second", system: [] }
  first.hooks[0].hook(one)
  second.hooks[0].hook(two)
  expect(two.system).toEqual([])
})

test("the context hook announces each agent switch once per session", async () => {
  let contextHook: any
  await plugin.setup({
    location: { directory: "/synthetic/project" },
    tool: { transform: async (transform: any) => transform({ add: () => {} }), hook: async () => {} },
    session: { hook: async (_name: string, hook: any) => { contextHook = hook } },
  } as any)
  const send = (sessionID: string, agent: string) => {
    const system: Array<{ type: "text"; text: string }> = [{ type: "text", text: "base" }]
    contextHook({ sessionID, agent, system })
    return system
  }
  expect(send("v2-switch", "first")).toHaveLength(1)
  expect(send("v2-other", "second")).toHaveLength(1)
  const switched = send("v2-switch", "second")
  expect(switched).toHaveLength(2)
  expect(switched[1].text).toContain("`first` to `second`")
  expect(send("v2-switch", "second")).toHaveLength(1)
  expect(send("v2-switch", "first")).toHaveLength(2)
})
