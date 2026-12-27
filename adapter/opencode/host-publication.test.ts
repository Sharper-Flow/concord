import { test, expect } from "bun:test"
import { contractOperations } from "./generated-contracts"
import { expandedPublishedRequestSchema } from "./generated-contract-tests"
import { validateAgainstSchema } from "./core-runtime"

const adapter = await import("./concord")

const tools: Record<string, any> = {
  concord_product_view: adapter.product_view, concord_work_browse: adapter.work_browse,
  concord_work_trace: adapter.work_trace, concord_domain: adapter.domain,
}
const requestSchema = (toolName: string) => {
  const input = tools[toolName].input
  return { ...input.properties.request, $defs: input.$defs }
}

test("registered input publishes compact request constraints", () => {
  const schema: any = adapter.work_browse.input
  expect(schema.required).toEqual(["request"])
  expect(schema.properties.request.properties.operation.enum).toContain("list")
  expect(Object.keys(schema.$defs).every(name => /^d\d+$/.test(name))).toBe(true)
  expect(validateAgainstSchema(schema, { request: { operation: "list", input: { product_id: "concord" } } }, [])).toBe(true)
  expect(validateAgainstSchema(schema, { operation: "list", input: { product_id: "concord" } }, [])).toBe(false)
})

test("published request schemas are compact and safe for host publication", () => {
  for (const toolName of Object.keys(tools)) {
    const schema = requestSchema(toolName) as any
    expect(schema).toMatchObject({
      type: "object",
      required: ["operation", "input"],
      properties: {
        operation: { type: "string" },
        input: { type: "object" },
      },
    })
    // The compact document is self-contained: every reference is local, and
    // the expansion resolves the whole document or throws.
    expect(schema.$defs, toolName).toBeObject()
    expect(() => expandedPublishedRequestSchema(schema), toolName).not.toThrow()
    expect(JSON.stringify(schema), toolName).not.toContain('"allOf"')
    const branches = schema.oneOf
    const toolOperations = contractOperations.filter((operation: any) => operation.tool === toolName)
    expect(branches, toolName).toHaveLength(toolOperations.length)
    expect(schema.properties.operation.enum).toEqual(
      contractOperations.filter((operation: any) => operation.tool === toolName).map((operation: any) => operation.id.split(".")[1]),
    )
    // Factoring inherits constraints; it never opens a branch.
    const expanded: any = expandedPublishedRequestSchema(schema)
    expect(expanded.oneOf, toolName).toHaveLength(toolOperations.length)
    for (const branch of expanded.oneOf) {
      expect(branch, toolName).toMatchObject({
        type: "object",
        additionalProperties: false,
        properties: { input: { type: "object", additionalProperties: false } },
      })
      expect(Array.isArray(branch.required), toolName).toBe(true)
    }
  }
})

test("the approve_contract entry validates closed legislative subject fields", () => {
  const { input } = adapter.onDemandToolEntries().find(entry => entry.name === "approve_contract")!
  const fields = (input.properties as any).fields
  expect(fields).toMatchObject({ type: "object", additionalProperties: false })
  expect(fields).not.toHaveProperty("oneOf")
  expect(fields).not.toHaveProperty("anyOf")
  expect(fields.properties.legislative_subjects.maxItems).toBe(800)
  expect(fields.properties.architecture_binding.description).toContain("required for change, fix, and removal")
  expect(fields.properties.spec_mandate.items).toMatchObject({ minLength: 2, maxLength: 128 })
  const subject = "spec:one"
  const args = { work_id: "work-conformance", expected_version: 2, idempotency_key: "approval-1",
    fields: { legislative_subjects: [subject] } }
  expect(validateAgainstSchema(input, args, [])).toBe(true)
  expect(validateAgainstSchema(input, { ...args, fields: { legislative_subjects: [subject, subject] } }, [])).toBe(false)
})

test("registered inputs have isolated local definition tables", () => {
  const first = structuredClone(adapter.work_browse.input) as any
  const transition = adapter.work_trace.input as any
  const snapshot = JSON.stringify(transition)
  delete first.$defs[Object.keys(first.$defs)[0]]
  expect(JSON.stringify(transition)).toBe(snapshot)
  expect(() => expandedPublishedRequestSchema(adapter.work_browse.input)).not.toThrow()
  expect(() => expandedPublishedRequestSchema(transition)).not.toThrow()
})
