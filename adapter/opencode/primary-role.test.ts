// Registered primary and utility roles retain their declared tool boundaries.
import { beforeAll, describe, expect, test } from "bun:test"
import ConcordAdapterPlugin from "./concord-plugin"
import { guardPrimaryRole, PrimaryRoleRefusal } from "./primary-role"
import { roleDeniedConcordTools } from "./generated-primary-profiles"
import { fakeV2Context } from "./v2-context.fixture"


const MUTATING = ["concord_work_define", "concord_work_relate", "concord_work_transition"]
const READS = ["concord_product_view", "concord_work_browse", "concord_work_trace", "concord_domain"]
const WORKFLOW_CATALOG = [...MUTATING, ...READS].sort()
const CATALOG = WORKFLOW_CATALOG
const utilityRegistry = await Bun.file(new URL("../../contracts/agent-utilities.v1.json", import.meta.url)).json() as { utilities: { id: string }[] }
const UTILITY_AGENTS = utilityRegistry.utilities.map((utility) => `concord-${utility.id}`)

let registered: string[] = []
const host = fakeV2Context()

function context(agent: unknown) {
  return { sessionID: "ses_role", messageID: "msg_role", agent, signal: new AbortController().signal } as any
}

function recording() {
  const calls: unknown[] = []
  return { calls, definition: { description: "stub", args: {}, execute: async (args: unknown, _context: unknown) => { calls.push(args); return "ran" } } }
}

beforeAll(async () => {
  await ConcordAdapterPlugin.setup(host.context)
  registered = host.tools.map(tool => tool.name).sort()
})

describe("primary role guard", () => {
  test("the registration is exactly the declared tool catalog", () => {
    expect(registered).toEqual(CATALOG)
  })

  test("a utility refusal names the tool, the role, and the utility boundary", async () => {
    const guarded = guardPrimaryRole("concord_work_transition", recording().definition)
    const refusal = await guarded.execute({}, context("concord-explore")).catch((error: unknown) => error)
    expect(refusal).toBeInstanceOf(PrimaryRoleRefusal)
    const message = String((refusal as Error).message)
    expect(message).toContain("concord_work_transition")
    expect(message).toContain("concord-explore")
    expect(message).toContain("declared tool set")
    expect(message).toContain("records nothing")
  })

  test("Concord keeps every registered Concord tool", async () => {
    for (const toolID of registered) {
      const { calls, definition } = recording()
      expect(await guardPrimaryRole(toolID, definition).execute({ id: toolID }, context("Concord"))).toBe("ran")
      expect(calls).toEqual([{ id: toolID }])
    }
  })

  for (const agent of ["Concord-Master", "Concord-Planner"]) test(`${agent} is refused every work-state writer and keeps the reads`, async () => {
    for (const toolID of MUTATING) {
      const { calls, definition } = recording()
      const refusal = await guardPrimaryRole(toolID, definition).execute({ request: {} }, context(agent)).catch((error: unknown) => error)
      expect(refusal).toBeInstanceOf(PrimaryRoleRefusal)
      const message = String((refusal as Error).message)
      expect(message).toContain(`${toolID} is refused for ${agent}`)
      expect(message).toContain("writes work state")
      expect(message).toContain("records nothing")
      expect(calls).toEqual([])
    }
    for (const toolID of READS) {
      const { calls, definition } = recording()
      expect(await guardPrimaryRole(toolID, definition).execute({ id: toolID }, context(agent))).toBe("ran")
      expect(calls).toEqual([{ id: toolID }])
    }
  })

  test("every utility is refused every workflow tool before transport", async () => {
    for (const agent of UTILITY_AGENTS) {
      for (const toolID of WORKFLOW_CATALOG) {
        const { calls, definition } = recording()
        const guarded = guardPrimaryRole(toolID, definition)
        await expect(guarded.execute({ request: {} }, context(agent))).rejects.toBeInstanceOf(PrimaryRoleRefusal)
        expect(calls).toEqual([])
      }
    }
  })

  for (const agent of ["concord-review", "concord-verify", "concord-implement", "concord-research", "concord-design"]) test(`${agent} keeps law reads and refuses every workflow write before transport`, async () => {
    for (const toolID of MUTATING) {
      const { calls, definition } = recording()
      await expect(guardPrimaryRole(toolID, definition).execute({}, context(agent))).rejects.toBeInstanceOf(PrimaryRoleRefusal)
      expect(calls).toEqual([])
    }
    for (const toolID of READS) {
      const { calls, definition } = recording()
      expect(await guardPrimaryRole(toolID, definition).execute({}, context(agent))).toBe("ran")
      expect(calls).toEqual([{}])
    }
  })

  test("a step with no agent identity is refused every registered tool", async () => {
    for (const agent of [undefined, "", 7]) {
      for (const toolID of CATALOG) {
        const { calls, definition } = recording()
        await expect(guardPrimaryRole(toolID, definition).execute({}, context(agent))).rejects.toBeInstanceOf(PrimaryRoleRefusal)
        expect(calls).toEqual([])
      }
    }
  })

  test("unknown host agents, including the retired primary names, keep established pass-through behavior", async () => {
    for (const agent of ["concord-coordinator", "concord-operator", "concord-repair", "concord-1", "concord-2", "build"]) {
      for (const toolID of registered) {
        const { calls, definition } = recording()
        expect(await guardPrimaryRole(toolID, definition).execute({ agent }, context(agent))).toBe("ran")
        expect(calls).toEqual([{ agent }])
      }
    }
    expect(Object.hasOwn(roleDeniedConcordTools, "concord-repair")).toBe(false)
    // The retired names are no longer registered roles: a stale installed
    // definition gets no registry denial and no registry entry.
    expect(Object.hasOwn(roleDeniedConcordTools, "concord-coordinator")).toBe(false)
    expect(Object.hasOwn(roleDeniedConcordTools, "concord-operator")).toBe(false)
  })

  test("the guard reads one generated registry covering exactly the registered roles", () => {
    const agents = Object.keys(roleDeniedConcordTools).sort()
    expect(agents).toEqual(["Concord-Master", "Concord", "Concord-Planner", "concord-review", "concord-verify", "concord-implement", "concord-research", "concord-design", ...UTILITY_AGENTS].sort())
    // The optional primaries can coordinate or plan but cannot write work state.
    for (const agent of ["Concord-Master", "Concord-Planner"]) {
      expect([...roleDeniedConcordTools[agent].tools].sort()).toEqual(MUTATING)
      expect(roleDeniedConcordTools[agent].boundary.length).toBeGreaterThan(0)
    }
    expect(roleDeniedConcordTools["Concord"].tools).toEqual([])
    expect(roleDeniedConcordTools["Concord"].boundary).toBe("")
    for (const agent of UTILITY_AGENTS) {
      expect([...roleDeniedConcordTools[agent].tools].sort()).toEqual(CATALOG)
      expect(roleDeniedConcordTools[agent].boundary.length).toBeGreaterThan(0)
    }
  })

  test("the plugin registers every Concord tool behind the guard", async () => {
    for (const toolID of WORKFLOW_CATALOG) {
      const definition = host.tools.find(tool => tool.name === toolID)
      await expect(definition.execute({ request: { operation: "lifecycle", input: {} } }, context("concord-explore"))).rejects.toBeInstanceOf(PrimaryRoleRefusal)
    }
  })
})
