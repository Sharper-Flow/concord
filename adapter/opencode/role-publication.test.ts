// Canonical permissions select a tool's direct definition or every on-demand entry.
import { expect, test } from "bun:test"
import fs from "node:fs"
import path from "node:path"
import { contractOperations, contractToolExposure, hostToolSchemas } from "./generated-contracts"
import { expandedPublishedRequestSchema } from "./generated-contract-tests"
import { guardPrimaryRole, PrimaryRoleRefusal } from "./primary-role"
import { roleDeniedConcordTools } from "./generated-primary-profiles"

const adapter = await import("./concord")

// The complete registered catalog: the request tools and host tools.
const CATALOG = [...new Set(contractOperations.map((operation: any) => operation.tool)), ...Object.keys(hostToolSchemas)].sort()
const utilities = JSON.parse(
  fs.readFileSync(path.resolve(import.meta.dir, "../../contracts/agent-utilities.v1.json"), "utf8"),
) as { utilities: Array<{ id: string; allowed_tools: string[] }> }
const UTILITY_AGENTS = utilities.utilities.map((utility) => `concord-${utility.id}`)
const READS = ["concord_product_view", "concord_work_browse", "concord_work_trace", "concord_domain"]

const direct = [adapter.product_view, adapter.work_browse, adapter.work_trace, adapter.domain]
const registeredBytes = new Map(direct.map(tool => [tool.name,
  Buffer.byteLength(tool.description, "utf8") + Buffer.byteLength(JSON.stringify(tool.input), "utf8")
]))
const namespaceBytes = Buffer.byteLength(adapter.concordNamespace.description, "utf8")

function projectedBytes(role: string): { allowed: string[]; bytes: number } {
  const denied = new Set<string>(roleDeniedConcordTools[role].tools)
  const allowed = CATALOG.filter(tool => !denied.has(tool))
  const reads = allowed.filter(tool => registeredBytes.has(tool))
  return { allowed, bytes: reads.reduce((total, tool) => total + registeredBytes.get(tool)!, 0)
    + (reads.length < allowed.length ? namespaceBytes : 0) }
}

test("every registered role's denial set stays inside the complete catalog", () => {
  const deniedUnion = new Set<string>()
  for (const [role, entry] of Object.entries(roleDeniedConcordTools)) {
    expect(entry.boundary, role).toBeString()
    for (const tool of entry.tools) {
      expect(CATALOG.includes(tool), `${role} denies unregistered tool ${tool}`).toBe(true)
      deniedUnion.add(tool)
    }
  }
  // The union covers the whole catalog.
  expect([...deniedUnion].sort(), "the generated denials no longer cover the registered catalog").toEqual(CATALOG)
})

test("the authored registries carry exactly the generated role population and grants", () => {
  const profiles = JSON.parse(
    fs.readFileSync(path.resolve(import.meta.dir, "../../contracts/agent-primary-profiles.v1.json"), "utf8"),
  ) as { profiles: Array<{ id: string; denied_concord_tools: string[] }> }
  const population = [...profiles.profiles.map((profile) => profile.id), ...UTILITY_AGENTS].sort()
  expect(Object.keys(roleDeniedConcordTools).sort(), "the generated role map and the authored registries disagree").toEqual(population)
  for (const profile of profiles.profiles) {
    expect([...roleDeniedConcordTools[profile.id].tools].sort(), profile.id).toEqual([...profile.denied_concord_tools].sort())
  }
  for (const utility of utilities.utilities) {
    const granted = utility.allowed_tools.filter((tool) => CATALOG.includes(tool))
    expect(granted, `${utility.id} grants registered Concord tools`).toEqual([])
  }
})

test("standing tool load excludes the mutation input schemas", () => {
  const published = JSON.parse(fs.readFileSync(path.resolve(import.meta.dir,
    "../../contracts/agent-tool-publication-bytes.v1.json"), "utf8"))
  expect(published.tools).toEqual(Object.fromEntries(registeredBytes))
  expect(published.on_demand_namespace_bytes).toBe(namespaceBytes)
  const readBudget = { allowed: [...READS].sort(), bytes: [...registeredBytes.values()].reduce((a, b) => a + b, 0) }
  expect(projectedBytes("Concord")).toEqual({ allowed: CATALOG, bytes: readBudget.bytes + namespaceBytes })
  for (const role of Object.keys(roleDeniedConcordTools).filter(role => role !== "Concord")) {
    expect(projectedBytes(role), role).toEqual(UTILITY_AGENTS.includes(role) ? { allowed: [], bytes: 0 } : readBudget)
  }
})

test("grants select whole tools and never trim a published schema", () => {
  for (const tool of READS) {
    const expanded: any = expandedPublishedRequestSchema(adapter.registeredInputSchema(tool))
    const operations = contractOperations.filter((operation: any) => operation.tool === tool)
    expect(expanded.oneOf, tool).toHaveLength(operations.length)
  }
  for (const entry of adapter.onDemandToolEntries()) {
    expect((contractToolExposure as Record<string, string>)[entry.options.permission]).toBe("on_demand")
    expect(registeredBytes.has(entry.options.permission)).toBe(false)
  }
})

test("every generated denial still refuses with the typed role refusal", async () => {
  for (const [role, entry] of Object.entries(roleDeniedConcordTools)) {
    for (const toolID of entry.tools) {
      const calls: unknown[] = []
      const guarded = guardPrimaryRole(toolID, { description: "stub", args: {}, execute: async (args: unknown, _context: unknown) => { calls.push(args); return "ran" } })
      await expect(guarded.execute({ request: {} }, { agent: role })).rejects.toBeInstanceOf(PrimaryRoleRefusal)
      expect(calls, `${role} executed denied tool ${toolID}`).toEqual([])
    }
  }
})
