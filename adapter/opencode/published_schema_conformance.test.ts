import { test, expect } from "bun:test"
import { readFileSync } from "node:fs"
import { contractOnDemandEntries, contractOperations, payloadSchemas, workflowActionPublicVariants } from "./generated-contracts"
import { expandedPublishedRequestSchema, validateGeneratedPayload } from "./generated-contract-tests"
import { validateAgainstSchema } from "./core-runtime"

const adapter = await import("./concord")

// The published schema is the only contract a calling agent reads before the
// first call. This conformance suite proves, per operation, that the schema
// the host publishes admits the same minimal calls the generated fixture
// corpus proves the core admits, and refuses the fields the core refuses.
// Direct inputs use self-contained compact schemas. Code Mode entries present
// one closed input without the direct request wrapper.
const fixtures = JSON.parse(readFileSync(new URL("../../contracts/agent-tool-surface.fixtures.json", import.meta.url), "utf8")) as {
  fixtures: { input_schema: string; input_valid: Record<string, unknown> }[]
}

const publishedSchemas = new Map<string, unknown>()
function publishedSchema(toolName: string): any {
  if (!publishedSchemas.has(toolName)) publishedSchemas.set(toolName, adapter.publishedRequestSchema(toolName))
  return publishedSchemas.get(toolName)
}

const finalRoots = new Map<string, unknown>()
async function finalRoot(toolName: string): Promise<any> {
  if (!finalRoots.has(toolName)) {
    finalRoots.set(toolName, adapter.registeredInputSchema(toolName))
  }
  return finalRoots.get(toolName)
}

const entries = adapter.onDemandToolEntries()
const findEntry = (tool: string, name: unknown) =>
  entries.find(entry => entry.options.permission === tool && entry.name === name)

function actionVariantInput(actionId: string): any {
  const entry = findEntry("concord_work_transition", actionId)
  if (!entry) throw new Error(`no Code Mode entry for ${actionId}`)
  return entry.input
}

function entryCall(toolName: string, call: any) {
  const action = call.operation === "workflow_action"
  const entry = findEntry(toolName, action ? call.input?.action_id : call.operation)
  const input = action && call.input && typeof call.input === "object"
    ? Object.fromEntries(Object.entries(call.input).filter(([key]) => key !== "action_id"))
    : call.input
  return { entry, input }
}

function operationInput(schema: any, operation: string): any {
  const expanded: any = expandedPublishedRequestSchema(schema)
  const branch = expanded.oneOf.find(
    (candidate: any) => candidate.properties.operation.const === operation && candidate.properties.input.properties.action_id === undefined,
  )
  if (branch === undefined) throw new Error(`published schema carries no closed ${operation} branch`)
  return branch.properties.input
}

test("published removal handoff matches Unicode nonblank semantics", async () => {
  const fixture = fixtures.fixtures.find((entry) => entry.input_schema === "work_transition_remove_input")
  if (!fixture) throw new Error("missing removal fixture")
  const schema = findEntry("concord_work_transition", "remove")!.input
  const whitespace = "\u0009\u000a\u000b\u000c\u000d \u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000"
  for (const section of ["findings", "remaining_scope", "blockers", "artifacts", "renewal_conditions"]) {
    for (const value of [...whitespace, whitespace]) {
      const input: any = structuredClone(fixture.input_valid)
      input.handoff[section] = [value]
      expect(validateAgainstSchema(schema, input, [])).toBe(false)
    }
    for (const value of ["\u200b", "\ufeff", "\u180e", "\u001c", " \u3000first\nsecond\t"]) {
      const input: any = structuredClone(fixture.input_valid)
      input.handoff[section] = [value]
      const failures: string[] = []
      expect(validateAgainstSchema(schema, input, failures), `${section} ${JSON.stringify(value)}: ${failures.join("; ")}`).toBe(true)
    }
  }
})

test("the published schema refuses the forbidden field of every operation", () => {
  const bySchema = new Map(contractOperations.map((operation: any) => [operation.input_schema.replace("#/schemas/", ""), operation]))
  for (const fixture of fixtures.fixtures) {
    const operation = bySchema.get(fixture.input_schema)
    if (operation === undefined) throw new Error(`fixture schema ${fixture.input_schema} names no contract operation`)
    const operationName = operation.id.split(".")[1]
    const { entry } = entryCall(operation.tool, { operation: operationName, input: fixture.input_valid })
    const branch = entry?.input as any ?? operationInput(publishedSchema(operation.tool), operationName)
    const properties = Object.keys(branch.properties)
    const forbidden = properties.includes("forbidden_probe") ? "forbidden_probe" : "zz_forbidden_probe"
    // The core-admitted minimal call plus one field the branch does not name:
    // the closed per-operation branch refuses it, the way the core's closed
    // admission refuses an undeclared field.
    const input: Record<string, unknown> = structuredClone(fixture.input_valid)
    input[forbidden] = true
    const { ok: admitted, failures } = compactVerdict(operation.tool, { operation: operationName, input })
    expect(admitted, `${operation.id} admitted the forbidden field ${forbidden}`).toBe(false)
    const refusal = failures.join("; ")
    expect(refusal.includes(forbidden) || refusal.includes("exactly one is required"), `${operation.id}: ${refusal}`).toBe(true)
  }
})

test("the published workflow_action variants state each action's exact required set", () => {
  for (const { action_id: actionId } of workflowActionPublicVariants) {
    const input = actionVariantInput(actionId)
    for (const field of ["work_id", "expected_version", "idempotency_key"]) {
      expect(input.required, `${actionId} must require ${field}`).toContain(field)
    }
    expect(input.properties.requested_budget_seconds, actionId).toBeObject()
    for (const field of ["action_id", "selected_choice", "decision_context_digest"]) {
      expect(input.properties[field]).toBeUndefined()
      expect(input.required).not.toContain(field)
    }
    for (const retired of ['"budget"', "max_bytes", "max_items", "max_millis"]) {
      expect(JSON.stringify(input)).not.toContain(retired)
    }
  }
  expect(actionVariantInput("approve_contract").required).toEqual(["work_id", "expected_version", "idempotency_key"])
})

test("field-free workflow actions teach their empty payload and step note", () => {
  for (const actionId of ["checkpoint_execution", "frame_research", "record_conclusion", "record_finding", "start_execution"]) {
    const input = actionVariantInput(actionId)
    expect(input.properties.fields.description).toContain("complete_step.fields.note")
    expect(input.properties.fields.maxProperties).toBe(32)
    const minimal = { work_id: "work-test", expected_version: 1, idempotency_key: "idem-test" }
    expect(validateAgainstSchema(input, minimal, []), actionId).toBe(true)
    expect(validateAgainstSchema(input, { ...minimal, fields: {} }, []), actionId).toBe(true)
    expect(validateAgainstSchema(input, { ...minimal, fields: { note: "prose" } }, []), actionId).toBe(false)
  }
  const premise = actionVariantInput("confirm_premise")
  expect(premise.properties.fields).toBeUndefined()
})

test("evidence entries teach the locator rule on the locator and the subject rules on fields", () => {
  for (const action of ["bind_evidence", "record_report"]) {
    const properties = actionVariantInput(action).properties
    const locator = properties.evidence.items.properties.locator.description
    for (const rule of ["immutable subject", "same value in every evidence entry", "2 to 128 UTF-8 bytes", "no whitespace", "Do not put a result summary here"]) {
      expect(locator, action).toContain(rule)
    }
    const fields = properties.fields
    expect(fields.description, action).toContain("every evidence entry must name the same locator")
    for (const name of ["immutable_subject_ref", "evidence_ref"]) {
      if (action === "bind_evidence") {
        expect(fields.properties[name].description, name).toContain("immutable_subject_ref, or evidence_ref when it is absent")
        expect(fields.properties[name].description, name).toContain("must equal every evidence[].locator")
        expect(fields.properties[name].description, name).toContain("Omit both fields")
      } else {
        expect(fields.properties[name].description, name).toContain("Does not select the bound subject")
        expect(fields.properties[name].description, name).toContain("immutable_subject_ref takes precedence over evidence_ref")
        expect(fields.properties[name].description, name).toContain("its value equals the bound subject, the call's evidence kind also contributes")
      }
    }
  }
})

// Multibyte parity, both directions, at the published boundary. The
// store counts string bounds in UTF-8 bytes; the published code-point
// minLength/maxLength are derived from the byte bounds (maxLength = byte
// maximum, minLength = ceil(byte minimum / 4)) so they never refuse a
// core-admitted string, and x-maxBytes/x-minBytes carry the enforcing byte
// bounds this adapter's schema validator applies. These cases run through
// the same validateAgainstSchema the request conformance suite uses.
test("published string bounds admit and refuse with the core in both directions on multibyte boundaries", () => {
  const variant = actionVariantInput("record_diagnosis")
  const reproduction = variant.properties.fields.properties.reproduction
  expect(reproduction).toBeObject()
  expect(reproduction["x-maxBytes"]).toBe(4096)
  expect(reproduction["x-minBytes"]).toBe(2)
  expect(reproduction.minLength).toBe(1)
  expect(reproduction.maxLength).toBe(4096)
  const diagnosisInput = (value: string) => ({
    work_id: "work-multibyte-parity",
    expected_version: 4,
    idempotency_key: "idem-multibyte-parity",
    fields: {
      reproduction: value,
      root_cause: "é",
      note: "Recorded.",
    },
  })
  // One code point of two bytes: the core byte floor admits it, so the
  // published bounds must admit it too; the same holds for the ASCII
  // maximum the byte ceiling admits.
  const failures: string[] = []
  expect(validateAgainstSchema(variant, diagnosisInput("é"), failures), failures.join("; ")).toBe(true)
  expect(validateAgainstSchema(variant, diagnosisInput("v".repeat(4096)), failures), failures.join("; ")).toBe(true)
  // One byte under the two-byte floor: the core refuses it and
  // x-minBytes refuses it, though the derived code-point minLength is 1.
  // The entry reports the enforcing byte constraint at the failing field.
  expect(validateAgainstSchema(variant, diagnosisInput("v"), failures), failures.join("; ")).toBe(false)
  const branchFailures: string[] = []
  expect(validateAgainstSchema(variant, diagnosisInput("v"), branchFailures), branchFailures.join("; ")).toBe(false)
  expect(branchFailures.join("; ")).toContain("carries 1 UTF-8 bytes against a minimum of 2")
  // The other direction at the max bound: 4096 code points of two-byte
  // characters are 8192 bytes — the core refuses them and the byte bound
  // refuses them, where the code-point-equal maxLength admits them.
  expect(validateAgainstSchema(variant, diagnosisInput("é".repeat(4096)), failures), failures.join("; ")).toBe(false)
  branchFailures.length = 0
  expect(validateAgainstSchema(variant, diagnosisInput("é".repeat(4096)), branchFailures), branchFailures.join("; ")).toBe(false)
  expect(branchFailures.join("; ")).toContain("carries 8192 UTF-8 bytes against a limit of 4096")
})

// authoredInput is the authored schema document for one operation input,
// used as the independent oracle surface.
function authoredInput(name: string): any {
  return (payloadSchemas as Record<string, any>)[name]
}

// inlinedProperty resolves one authored property one level, merging sibling
// keywords the way publication does.
function inlinedProperty(schema: any): any {
  if (schema === null || typeof schema !== "object" || typeof schema.$ref !== "string") return schema
  return mergeRefSiblings((payloadSchemas as Record<string, any>)[schema.$ref.replace("#/$defs/", "")], schema)
}

function mergeRefSiblings(target: any, node: any): any {
  if (target === undefined) throw new Error(`authored property names the unknown reference ${node.$ref}`)
  const merged: Record<string, unknown> = { ...target }
  // Generated examples travel in the target's description on publication.
  // A sibling description can override that annotation without changing a
  // validation constraint, so it must not inherit a second examples carrier.
  if (typeof target.description === "string" && target.description.includes("Accepted shape:")) delete merged.examples
  for (const [key, value] of Object.entries(node)) {
    if (key === "$ref") continue
    if (key === "required" && Array.isArray(value) && Array.isArray(merged.required)) {
      merged.required = [...new Set([...(merged.required as unknown[]), ...value])]
    } else if (key === "properties" && typeof value === "object" && value !== null && !Array.isArray(value) && typeof merged.properties === "object" && merged.properties !== null) {
      merged.properties = { ...(merged.properties as Record<string, unknown>), ...(value as Record<string, unknown>) }
    } else {
      merged[key] = value
    }
  }
  return merged
}

// deepInline resolves every authored reference, so the structural comparison
// below compares like with like: the published form is fully inlined.
function deepInline(value: any, resolving = new Set<string>()): any {
  if (Array.isArray(value)) return value.map((item) => deepInline(item, resolving))
  if (value === null || typeof value !== "object") return value
  if (typeof value.$ref === "string") {
    const name = value.$ref.replace("#/$defs/", "")
    if (resolving.has(name)) return {}
    resolving.add(name)
    try {
      return deepInline(mergeRefSiblings((payloadSchemas as Record<string, any>)[name], value), resolving)
    } finally {
      resolving.delete(name)
    }
  }
  const out: Record<string, unknown> = {}
  for (const [key, child] of Object.entries(value)) out[key] = deepInline(child, resolving)
  return out
}

// expectStructureLossless compares the authored schema subtree with the
// effective published one. Union keywords are compared branch by branch, so
// the constraint keywords each authored branch carries must survive
// factoring's hoist-and-inherit round trip; scalar keywords, descriptions,
// and bounds must be equal everywhere.
function expectStructureLossless(authored: any, actual: any, label: string): void {
  const inlined = deepInline(authored)
  for (const [keyword, value] of Object.entries(inlined)) {
    if (keyword === "description" || keyword === "examples") continue
    if (keyword === "properties") {
      for (const [name, property] of Object.entries(value as Record<string, unknown>)) {
        expectStructureLossless(property, (actual?.properties as Record<string, unknown> | undefined)?.[name], `${label}.${name}`)
      }
      continue
    }
    if (keyword === "items") {
      expectStructureLossless(value, actual?.items, `${label}[]`)
      continue
    }
    if (keyword === "oneOf" || keyword === "anyOf") {
      const branches = value as unknown[]
      const actualBranches = actual?.[keyword]
      expect(Array.isArray(actualBranches), `${label} carries ${keyword}`).toBe(true)
      expect(actualBranches ?? [], `${label} ${keyword} branch count`).toHaveLength(branches.length)
      for (const [index, branch] of branches.entries()) {
        const expectedBranch = inlined.required?.length
          ? { ...(branch as any), required: [...new Set([...inlined.required, ...((branch as any).required ?? [])])] }
          : branch
        expectStructureLossless(expectedBranch, (actualBranches as unknown[])[index], `${label} ${keyword}[${index}]`)
      }
      continue
    }
    if (keyword === "not" || keyword === "if" || keyword === "then" || keyword === "else" || keyword === "allOf") {
      expect(actual?.[keyword] !== undefined, `${label} keeps ${keyword}`).toBe(true)
      continue
    }
    if (keyword === "required") {
      // JSON Schema required is an unordered set; factoring may move the
      // fields every branch shares to the union parent, and the expansion
      // unions them back, so the sets must match, not their orders.
      const actualRequired = Array.isArray(actual?.[keyword]) ? actual?.[keyword] : []
      expect([...(actualRequired as string[])].sort(), `${label} keeps required`).toEqual([...(value as string[])].sort())
      continue
    }
    expect(actual?.[keyword], `${label} keeps ${keyword}`).toEqual(value)
  }
}

// sample mirrors the fixture generator's own sampler
// (scripts/generate-agent-contracts.py sample()), so the minimal calls the
// oracle builds come from the same source the fixtures come from, not from a
// handwritten payload list.
function sample(schemaNode: any): unknown {
  const schema = inlinedProperty(schemaNode)
  if ("const" in schema) return schema.const
  if (schema.oneOf || schema.anyOf) {
    const { oneOf, anyOf, ...base } = schema
    return sample(mergeRefSiblings(base, inlinedProperty((oneOf ?? anyOf)[0])))
  }
  if (schema.allOf) {
    const { allOf, ...rest } = schema
    let result = sample(rest) ?? {}
    for (const branch of allOf) result = { ...(result as Record<string, unknown>), ...(sample(branch) as Record<string, unknown> ?? {}) }
    return result
  }
  if (schema.enum) return schema.enum[0]
  const types = Array.isArray(schema.type) ? schema.type : schema.type ? [schema.type] : []
  const kind = types.filter((candidate: string) => candidate !== "null")[0]
  if (kind === "object") {
    const result: Record<string, unknown> = {}
    for (const key of schema.required ?? []) result[key] = sample(schema.properties?.[key] ?? {})
    if ((schema.minProperties ?? 0) > Object.keys(result).length) {
      for (const [pattern, value] of Object.entries(schema.patternProperties ?? {})) {
        result[sample({ type: "string", pattern }) as string] = sample(value)
      }
    }
    return result
  }
  if (kind === "array") return (schema.minItems ?? 0) > 0 ? [sample(schema.items ?? {})] : []
  if (kind === "string") {
    if (schema.format === "date-time") return "2026-08-08T00:00:00Z"
    const pattern: string = schema.pattern ?? ""
    if (pattern) {
      const candidates = ["sha256:" + "0".repeat(64), "0".repeat(40), "fence:prod-pause", "msg:" + "0".repeat(32),
        "https://example.test/pull/1", "2026-08-08T00:00:00Z", "owner:fixture", "case:fixture", "control:fixture",
        "predicate:fixture", "finding:1:0", "TestFixture", "id-1"]
      const value = candidates.find((candidate) => new RegExp(pattern).test(candidate))
      if (value === undefined) throw new Error(`no sample candidate satisfies ${pattern}`)
      return value
    }
    return "id-1"
  }
  if (kind === "integer" || kind === "number") return schema.minimum ?? 1
  if (kind === "boolean") return false
  return null
}

test("union helpers preserve both parent and branch required fields", () => {
  for (const keyword of ["oneOf", "anyOf"]) {
    const authored: any = {
      type: "object",
      properties: {
        case_id: { type: "string" },
        control_ids: { type: "array", minItems: 1, items: { type: "string" } },
      },
      required: ["case_id"],
      [keyword]: [{ required: ["control_ids"] }],
    }
    const value = sample(authored)
    expect(value).toEqual({ case_id: "id-1", control_ids: ["id-1"] })
    expect(validateAgainstSchema(authored, value, [])).toBe(true)
    const expanded = structuredClone(authored)
    expanded[keyword][0].required = ["case_id", "control_ids"]
    expectStructureLossless(authored, expanded, keyword)
    for (const missing of authored[keyword][0].required.concat(authored.required)) {
      const broken = structuredClone(expanded)
      broken[keyword][0].required = broken[keyword][0].required.filter((key: string) => key !== missing)
      expect(() => expectStructureLossless(authored, broken, `${keyword} missing ${missing}`)).toThrow()
    }
  }
})

// wrongValues names values of a genuinely different type than the declared
// one, so a nullable or multi-typed field never reports a false wrong-type
// refusal.
function wrongValues(property: any): unknown[] {
  const schema = inlinedProperty(property)
  const types = new Set(Array.isArray(schema.type) ? schema.type : schema.type ? [schema.type] : [])
  const matches = (value: unknown): boolean => {
    if (value === null) return types.has("null")
    if (typeof value === "boolean") return types.has("boolean")
    if (typeof value === "number") return types.has("number") || types.has("integer")
    if (typeof value === "string") return types.has("string")
    if (Array.isArray(value)) return types.has("array")
    return types.has("object")
  }
  return [null, false, 0, "", [], {}].filter((value) => !matches(value))
}

type Verdict = { ok: boolean; failures: string[] }

function compactVerdict(toolName: string, call: { operation: string; input: unknown }): Verdict {
  const failures: string[] = []
  if (entries.some(entry => entry.options.permission === toolName)) {
    const { entry, input } = entryCall(toolName, call)
    return { ok: entry !== undefined && validateAgainstSchema(entry.input, input, failures), failures }
  }
  return { ok: validateAgainstSchema(publishedSchema(toolName), call, failures), failures }
}

async function rootVerdict(toolName: string, call: { operation: string; input: unknown }): Promise<Verdict> {
  if (entries.some(entry => entry.options.permission === toolName)) return compactVerdict(toolName, call)
  const failures: string[] = []
  return { ok: validateAgainstSchema(await finalRoot(toolName), { request: call }, failures), failures }
}

function authoredVerdict(inputSchema: string, input: unknown): Verdict {
  return { ok: validateGeneratedPayload(inputSchema, input), failures: [] }
}

// expectParity asserts the authored oracle and both published surfaces give
// the same verdict, naming the losing surface when they diverge.
async function expectParity(toolName: string, inputSchema: string, call: { operation: string; input: unknown }, label: string): Promise<void> {
  const authored = authoredVerdict(inputSchema, call.input)
  const compact = compactVerdict(toolName, call)
  const root = await rootVerdict(toolName, call)
  expect(compact.ok, `${label}: compact published request ${compact.ok ? "admitted" : `refused: ${compact.failures.join("; ")}`} where the authored contract ${authored.ok ? "admits" : "refuses"}`)
    .toBe(authored.ok)
  expect(root.ok, `${label}: registered root ${root.ok ? "admitted" : `refused: ${root.failures.join("; ")}`} where the authored contract ${authored.ok ? "admits" : "refuses"}`)
    .toBe(authored.ok)
}

// refuseEverywhere asserts the closed published surfaces refuse a payload
// outright: missing requireds and forbidden fields have no admitting branch.
async function refuseEverywhere(toolName: string, call: { operation: string; input: unknown }, label: string): Promise<void> {
  const compact = compactVerdict(toolName, call)
  const root = await rootVerdict(toolName, call)
  expect(compact.ok, `${label}: compact published request admitted`).toBe(false)
  expect(root.ok, `${label}: registered root admitted`).toBe(false)
}

// boundedStringPath finds the first declared string ceiling in a schema
// tree and names its payload path, so each action's battery proves one bound
// is enforced after publication. Steps are property names; `items` becomes a
// first-element step.
function boundedStringPath(node: unknown, path: string[] = [], seen = new Set<unknown>()): { path: string[]; maxLength: number } | null {
  if (node === null || typeof node !== "object" || seen.has(node)) return null
  seen.add(node)
  if (Array.isArray(node)) {
    for (const item of node) {
      const found = boundedStringPath(item, path, seen)
      if (found) return found
    }
    return null
  }
  const schema = node as Record<string, unknown>
  if (typeof schema.maxLength === "number" && (schema.type === "string" || (Array.isArray(schema.type) && schema.type.includes("string")))) {
    return { path, maxLength: schema.maxLength }
  }
  for (const [key, value] of Object.entries(schema)) {
    if (key === "properties" && value !== null && typeof value === "object") {
      for (const [name, property] of Object.entries(value as Record<string, unknown>)) {
        const found = boundedStringPath(property, [...path, name], seen)
        if (found) return found
      }
      continue
    }
    if (key === "items") {
      const found = boundedStringPath(value, [...path, "[0]"], seen)
      if (found) return found
      continue
    }
    if (["oneOf", "anyOf", "allOf"].includes(key) && Array.isArray(value)) {
      for (const branch of value) {
        const found = boundedStringPath(branch, path, seen)
        if (found) return found
      }
      continue
    }
    if (key === "description" || key === "enum" || key === "const") continue
    const found = boundedStringPath(value, path, seen)
    if (found) return found
  }
  return null
}

function stepValue(holder: unknown, step: string): unknown {
  const index = /^\[(\d+)\]$/.exec(step)
  if (index) return (holder as unknown[])[Number(index[1])]
  return (holder as Record<string, unknown>)[step]
}

function payloadAt(payload: unknown, path: string[]): Record<string, unknown> | null {
  let holder: unknown = payload
  for (const step of path.slice(0, -1)) {
    if (holder === null || typeof holder !== "object") return null
    holder = stepValue(holder, step)
  }
  if (holder === null || typeof holder !== "object" || Array.isArray(holder)) return null
  return holder as Record<string, unknown>
}

function canonicalEntryInput(entry: typeof entries[number]): any {
  const action = workflowActionPublicVariants.find(variant => variant.action_id === entry.name)
  const op = contractOperations.find(op => op.tool === entry.options.permission &&
    op.id.endsWith(action ? ".workflow_action" : `.${entry.name}`))!
  return deepInline(authoredInput(action?.schema ?? op.input_schema.split("/").at(-1)!))
}

function authoredDescription(description: string | undefined): string {
  return (description ?? "").split(/(?:^| +)(?:Accepted shape|Bounds): /, 1)[0].trim()
}

test("every Code Mode entry exposes authored root guidance inside its published input", () => {
  expect(entries).toHaveLength(contractOnDemandEntries.length)
  for (const entry of entries) {
    const authored = canonicalEntryInput(entry)
    const root = authoredDescription(authored.description)
    if (root) {
      const descriptions = Object.values(entry.input.properties as Record<string, { description?: string }>).map(
        property => property.description ?? "",
      )
      expect(descriptions.filter(description => description.includes(root)), entry.name).toHaveLength(1)
    }
  }
  for (const entry of entries) {
    const action = workflowActionPublicVariants.some(variant => variant.action_id === entry.name)
    expect(entry.description, entry.name).toBe(action
      ? `Runs ${entry.options.permission}.workflow_action ${entry.name}.`
      : `Runs ${entry.options.permission}.${entry.name}.`)
  }
})

test("Code Mode budget parameters retain the authored guidance behind their reference", () => {
  const expected = authoredDescription(authoredInput("requested_budget_seconds").description)
  expect(expected).not.toBe("")
  for (const entry of entries) {
    const budget = (entry.input.properties as Record<string, { description?: string }>).requested_budget_seconds
    if (budget) expect(budget.description ?? "", entry.name).toContain(expected)
  }
})

test("every Code Mode entry preserves authored admission, rules and UTF-8 bounds", () => {
  function compare(expected: any, actual: any, label: string): void {
    const { description: authored, examples: _examples, ...constraints } = expected
    const { description: annotation = "", ...observed } = actual
    const prefix = authoredDescription(authored)
    if (prefix) expect(annotation, label).toContain(prefix)
    for (const [keyword, value] of Object.entries(constraints)) {
      if (keyword === "x-minBytes") expect(annotation, label).toContain(`At least ${value} UTF-8 bytes.`)
      if (keyword === "x-maxBytes") expect(annotation, label).toContain(`At most ${value} UTF-8 bytes.`)
      if (keyword === "minProperties") expect(annotation, label).toContain(`At least ${value} properties.`)
      if (keyword === "maxProperties") expect(annotation, label).toContain(`At most ${value} properties.`)
      if (keyword === "x-maxArrayBytes") expect(annotation, label).toContain(`At most ${value} UTF-8 bytes when encoded as a JSON array.`)
      if (keyword === "properties") {
        expect(Object.keys(observed.properties).sort(), label).toEqual(Object.keys(value as object).sort())
        for (const [field, child] of Object.entries(value as object)) compare(child, observed.properties[field], `${label}.${field}`)
      } else if (["allOf", "anyOf", "oneOf"].includes(keyword)) {
        expect(observed[keyword], label).toHaveLength((value as object[]).length)
        for (const [index, child] of (value as object[]).entries()) compare(child, observed[keyword][index], `${label}.${keyword}[${index}]`)
      } else if (value && typeof value === "object" && !Array.isArray(value)) {
        compare(value, observed[keyword], `${label}.${keyword}`)
      } else {
        expect(observed[keyword], `${label}.${keyword}`).toEqual(value)
      }
    }
    expect(Object.keys(observed).sort(), label).toEqual(Object.keys(constraints).sort())
  }
  for (const entry of entries) {
    const authored = canonicalEntryInput(entry)
    delete authored.description
    if (workflowActionPublicVariants.some(variant => variant.action_id === entry.name)) {
      delete authored.properties.action_id
      authored.required = authored.required.filter((field: string) => field !== "action_id")
    }
    compare(authored, entry.input, entry.name)
  }
})

// OpenCode emits these keywords as JSDoc, not as part of the input type.
const signatureCommentKeywords = [
  "description", "deprecated", "default", "format", "minimum", "maximum", "exclusiveMinimum",
  "exclusiveMaximum", "multipleOf", "minLength", "maxLength", "pattern", "minItems", "maxItems", "uniqueItems",
]
const signatureBoundsInDescription = ["minProperties", "maxProperties", "x-minBytes", "x-maxBytes", "x-maxArrayBytes"]
const signatureCompositions = ["oneOf", "anyOf", "allOf"]

test("Code Mode signatures do not leave rules in comments", () => {
  function commentFree(schema: any, label: string): void {
    for (const key of signatureCommentKeywords) expect(schema, label).not.toHaveProperty(key)
    expect(schema.type, label).not.toBe("integer")
    for (const [name, field] of Object.entries(schema.properties ?? {})) commentFree(field, `${label}.${name}`)
    for (const key of signatureCompositions) {
      for (const [index, branch] of (schema[key] ?? []).entries()) commentFree(branch, `${label}.${key}[${index}]`)
    }
    for (const key of ["items", "additionalProperties"]) {
      if (typeof schema[key] === "object") commentFree(schema[key], `${label}.${key}`)
    }
  }
  for (const entry of entries) {
    const display = entry.options.codemode?.input
    expect(display, `${entry.name} has a Code Mode input override`).toBeObject()
    commentFree(display, entry.name)
  }
})

test("Code Mode signatures preserve fields and put every input rule in an adjacent optional never property", () => {
  const checkRules = (schema: any, rule: string, label: string): void => {
    const generatedCount = signatureBoundsInDescription.filter(key => typeof schema[key] === "number").length
    let authored = schema.description ?? ""
    for (let i = 0; i < generatedCount; i++) {
      expect(authored, label).toMatch(/(?:^| )At (?:least|most) \d+ (?:properties|UTF-8 bytes(?: when encoded as a JSON array)?)\.$/)
      authored = authored.replace(/(?:^| )At (?:least|most) \d+ (?:properties|UTF-8 bytes(?: when encoded as a JSON array)?)\.$/, "")
    }
    if (authored) expect(rule, label).toContain(authored)
    if (schema.type === "integer") expect(rule, label).toContain("Integer.")
    if (schema.pattern) {
      const noWhitespace = "^[^\\x09-\\x0d \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]+$"
      expect(rule, label).toContain(schema.pattern === noWhitespace ? "No whitespace." : schema.pattern)
    }
    for (const [low, high, unit] of [
      ["minimum", "maximum", ""], ["minLength", "maxLength", " characters"], ["minItems", "maxItems", " items"],
      ["minProperties", "maxProperties", " properties"], ["x-minBytes", "x-maxBytes", " UTF-8 bytes"],
    ]) {
      const lower = schema[low]
      const upper = schema[high]
      if (lower !== undefined && upper !== undefined) expect(rule, label).toContain(`[${lower},${upper}]${unit}.`)
      else if (lower !== undefined) expect(rule, label).toContain(`≥${lower}${unit}.`)
      else if (upper !== undefined) expect(rule, label).toContain(`≤${upper}${unit}.`)
    }
    for (const [keyword, wording] of [
      ["exclusiveMinimum", "Greater than %."], ["exclusiveMaximum", "Less than %."],
      ["multipleOf", "Multiple of %."],
      ["x-maxArrayBytes", "At most % UTF-8 bytes when encoded as a JSON array."],
    ]) {
      if (schema[keyword] !== undefined) expect(rule, label).toContain(wording.replace("%", String(schema[keyword])))
    }
    if (schema.uniqueItems) expect(rule, label).toContain("Unique items.")
    if (schema.deprecated) expect(rule, label).toContain("Deprecated.")
    if (schema.format !== undefined) expect(rule, label).toContain(`Format: ${schema.format}.`)
    if (schema.default !== undefined) expect(rule, label).toContain(`Default: ${JSON.stringify(schema.default)}.`)
  }

  function hasRules(schema: any): boolean {
    return schema.type === "integer" ||
      [...signatureCommentKeywords, ...signatureBoundsInDescription].some(key => Object.hasOwn(schema, key)) ||
      ["items", "additionalProperties"].some(key => schema[key] && typeof schema[key] === "object" && hasRules(schema[key])) ||
      signatureCompositions.some(key => (schema[key] ?? []).some(hasRules))
  }

  function preserve(source: any, display: any, label: string, guide = ""): void {
    const { properties, items, additionalProperties, oneOf, anyOf, allOf, ...same } = source
    const { properties: shown, items: shownItems, additionalProperties: shownAdditional, oneOf: shownOne,
      anyOf: shownAny, allOf: shownAll, ...actual } = display
    for (const key of [...signatureCommentKeywords, ...signatureBoundsInDescription]) delete same[key]
    if (same.type === "integer") same.type = "number"
    expect(actual, label).toEqual(same)
    checkRules(source, guide, label)
    const nextNames = Object.keys(shown ?? {})
    let cursor = 0
    for (const [name, child] of Object.entries(properties ?? {})) {
      const fieldLabel = `${label}.${name}`
      expect(nextNames[cursor++], fieldLabel).toBe(name)
      let rule = ""
      if (hasRules(child)) {
        rule = nextNames[cursor++]
        expect(rule, fieldLabel).toStartWith(`${name}: `)
        expect(shown[rule], fieldLabel).toEqual({ enum: [] })
        expect(display.required ?? [], fieldLabel).not.toContain(rule)
      }
      preserve(child, shown[name], fieldLabel, rule)
    }
    expect(cursor, label).toBe(nextNames.length)
    for (const [child, shownChild, heading] of [
      [items, shownItems, "Each item"],
      [additionalProperties, shownAdditional, Object.keys(properties ?? {}).length ? "Each additional value" : "Each value"],
    ] as const) {
      if (child && typeof child === "object") {
        if (hasRules(child)) expect(guide, label).toContain(heading)
        preserve(child, shownChild, `${label}.${heading}`, guide)
      } else expect(shownChild, label).toBe(child)
    }
    for (const [branches, shownBranches, keyword] of [
      [oneOf, shownOne, "oneOf"], [anyOf, shownAny, "anyOf"], [allOf, shownAll, "allOf"],
    ] as const) {
      expect(shownBranches?.length, label).toBe(branches?.length)
      for (const [i, branch] of (branches ?? []).entries()) {
        if (hasRules(branch)) expect(guide, label).toContain(`${keyword} branch ${i + 1}:`)
        preserve(branch, shownBranches[i], `${label}.${keyword}[${i}]`, guide)
      }
    }
  }

  for (const entry of entries) {
    const display = entry.options.codemode?.input ?? entry.input
    preserve(entry.input, display, entry.name)
  }
})

test("Code Mode input signatures have typed fields within the host depth limit", () => {
  function renderable(schema: any, label: string, depth = 0): void {
    expect(depth, label).toBeLessThanOrEqual(8)
    expect(schema, label).not.toHaveProperty("$ref")
    expect(schema, label).not.toHaveProperty("$defs")
    expect(schema.type || schema.properties || schema.oneOf || schema.anyOf || schema.enum || Object.hasOwn(schema, "const"), label).toBeTruthy()
    for (const [field, child] of Object.entries(schema.properties ?? {})) renderable(child, `${label}.${field}`, depth + 1)
    for (const union of signatureCompositions) for (const branch of schema[union] ?? []) {
      if (branch.required?.length) expect(branch.properties, label).toBeObject()
      renderable(branch, `${label}.${union}`, depth + 1)
    }
    if (schema.items) renderable(schema.items, `${label}[]`, depth + 1)
    if (typeof schema.additionalProperties === "object") renderable(schema.additionalProperties, `${label}.*`, depth + 1)
  }
  for (const entry of entries) {
    renderable(entry.input, entry.name)
    renderable(entry.options.codemode.input, `${entry.name} display`)
  }
})

test("every workflow action admits its minimal call and refuses the broken ones on both published surfaces", async () => {
  const toolName = "concord_work_transition"
  const inputSchema = "work_transition_action_public_input"
  for (const variant of workflowActionPublicVariants) {
    const authored = authoredInput(variant.schema)
    const minimal: Record<string, unknown> = {}
    for (const key of authored.required ?? []) minimal[key] = sample(authored.properties[key])
    const call = { operation: "workflow_action", input: minimal }
    // The sampled minimal call must be a real core-admitted call; a sampling
    // gap is a failure of this test, not a silent pass.
    expect(authoredVerdict(inputSchema, minimal).ok, `${variant.action_id} sampled minimal call is core-admitted`).toBe(true)
    await expectParity(toolName, inputSchema, call, `${variant.action_id} minimal call`)
    // Missing requireds: each published surface refuses what the authored
    // closed variant refuses.
    for (const field of authored.required ?? []) {
      const broken: Record<string, unknown> = { ...minimal }
      delete broken[field]
      await refuseEverywhere(toolName, { operation: "workflow_action", input: broken }, `${variant.action_id} missing ${field}`)
    }
    // Wrong types: one wrong replacement per required field, and the
    // published verdict must equal the authored verdict on each.
    let index = 0
    for (const field of Object.keys(minimal)) {
      for (const wrong of wrongValues(authored.properties[field])) {
        const broken: Record<string, unknown> = { ...minimal, [field]: wrong }
        await expectParity(toolName, inputSchema, { operation: "workflow_action", input: broken }, `${variant.action_id} wrong-type ${field} ${JSON.stringify(wrong)}`)
        index++
        if (index > 24) break
      }
      if (index > 24) break
    }
    // Forbidden fields: the closed variant refuses an undeclared sibling.
    await refuseEverywhere(toolName, { operation: "workflow_action", input: { ...minimal, zz_forbidden_probe: true } }, `${variant.action_id} forbidden field`)
    // Bounds: one declared string ceiling must still refuse the over-long
    // value on both surfaces, at a payload position the minimal call
    // actually carries.
    const bound = boundedStringPath(authored.properties.fields)
    if (bound) {
      const oversized = structuredClone(minimal)
      const holder = payloadAt(oversized.fields, bound.path)
      const finalStep = bound.path[bound.path.length - 1]
      if (holder && finalStep !== undefined && typeof stepValue(holder, finalStep) === "string") {
        holder[finalStep] = "v".repeat(bound.maxLength + 1)
        await expectParity(toolName, inputSchema, { operation: "workflow_action", input: oversized }, `${variant.action_id} oversized bound probe`)
      }
    }
  }
})

test("every operation's minimal call and forbidden field agree across the authored contract, the compact request, and the registered root", async () => {
  const bySchema = new Map(contractOperations.map((operation: any) => [operation.input_schema.replace("#/schemas/", ""), operation]))
  for (const fixture of fixtures.fixtures) {
    const operation = bySchema.get(fixture.input_schema)
    if (operation === undefined) throw new Error(`fixture schema ${fixture.input_schema} names no contract operation`)
    const operationName = operation.id.slice(operation.id.indexOf(".") + 1)
    const call = { operation: operationName, input: fixture.input_valid }
    // The fixture is the generated core-admitted call; the authored oracle
    // must admit it before it can judge publication.
    expect(authoredVerdict(fixture.input_schema, fixture.input_valid).ok, `${operation.id} fixture is core-admitted`).toBe(true)
    await expectParity(operation.tool, fixture.input_schema, call, `${operation.id} fixture call`)
    // Missing requireds, per published surface, against the effective
    // branch's required set.
    const input = operationName === "workflow_action"
      ? actionVariantInput(String(fixture.input_valid.action_id))
      : (entryCall(operation.tool, call).entry?.input as any) ?? operationInput(publishedSchema(operation.tool), operationName)
    for (const field of input.required ?? []) {
      const broken: Record<string, unknown> = structuredClone(fixture.input_valid)
      delete broken[field]
      await refuseEverywhere(operation.tool, { operation: operationName, input: broken }, `${operation.id} missing ${field}`)
    }
    // The forbidden field refuses on the registered root too.
    const root = await rootVerdict(operation.tool, { operation: operationName, input: { ...fixture.input_valid, zz_forbidden_probe: true } })
    expect(root.ok, `${operation.id}: registered root admitted the forbidden field`).toBe(false)
  }
})

// The contract interior is closed at the core boundary: an undeclared field
// inside contract earns a typed refusal there. Both published surfaces must
// agree, or the schema an agent reads before its first call would admit a
// revision the core refuses. The every-operation battery above proves the
// contract-omitted call and top-level closure; this case carries a full
// contract and probes inside it.
test("revise_intent contract revisions keep their closed shape on both published surfaces", async () => {
  const toolName = "concord_work_define"
  const inputSchema = "work_define_revise_input"
  const authored = authoredInput(inputSchema)
  const minimal: Record<string, unknown> = {}
  for (const key of authored.required ?? []) minimal[key] = sample(authored.properties[key])
  const revision = { ...minimal, contract: sample(authored.properties.contract) }
  expect(authoredVerdict(inputSchema, revision).ok, "sampled contract revision is core-admitted").toBe(true)
  await expectParity(toolName, inputSchema, { operation: "revise_intent", input: revision }, "revise_intent full contract")
  const forbidden = structuredClone(revision)
  ;(forbidden.contract as Record<string, unknown>).zz_forbidden_probe = true
  expect(authoredVerdict(inputSchema, forbidden).ok, "authored contract refuses the undeclared field").toBe(false)
  await expectParity(toolName, inputSchema, { operation: "revise_intent", input: forbidden }, "revise_intent contract forbidden field")
})

test("nested oneOf selectors keep their exactly-one exclusions on both published surfaces", async () => {
  // product_view resolve: product_id and project_id are exclusive.
  const resolveInput = { operation: "resolve", input: { product_id: "prod-1", project_id: "proj-1" } }
  await refuseEverywhere("concord_product_view", resolveInput, "resolve product/project exclusivity")
  for (const operation of ["outside_repair", "outside_repair_reconcile"]) {
    await refuseEverywhere("concord_work_transition", { operation, input: {} }, "retired outside-repair operation")
  }
})

test("published references refuse missing, external, and cyclic definitions", () => {
  const schema = structuredClone(publishedSchema("concord_work_browse"))
  // A reference naming a definition the document does not carry is a
  // publication fault: the traversal throws, and the host validator fails
  // closed for the same document.
  const usedRefs = new Set<string>()
  const collect = (value: unknown) => {
    if (Array.isArray(value)) return value.forEach(collect)
    if (value !== null && typeof value === "object") {
      for (const [key, child] of Object.entries(value)) {
        if (key === "$ref" && typeof child === "string" && child.startsWith("#/$defs/")) usedRefs.add(child.slice("#/$defs/".length))
        else collect(child)
      }
    }
  }
  collect(schema)
  expect(usedRefs.size).toBeGreaterThan(0)
  const missing = structuredClone(schema)
  delete missing.$defs[[...usedRefs][0]]
  expect(() => expandedPublishedRequestSchema(missing)).toThrow(/resolves no local definition/)
  // The host validator fails closed on an unresolvable reference: a document
  // whose reference names no definition refuses every value instead of
  // admitting one.
  const failures: string[] = []
  expect(validateAgainstSchema({ $defs: {}, $ref: "#/$defs/d0" }, { any: "value" }, failures)).toBe(false)
  // An external reference is not publication.
  expect(() => expandedPublishedRequestSchema({ type: "object", oneOf: [{ $ref: "https://external.example/schema" }] })).toThrow(/non-local reference/)
  // A cyclic reference chain never resolves.
  expect(() => expandedPublishedRequestSchema({
    $defs: { d0: { $ref: "#/$defs/d1" }, d1: { $ref: "#/$defs/d0" } },
    type: "object",
    oneOf: [{ $ref: "#/$defs/d0" }],
  })).toThrow(/cyclic/)
  expect(() => expandedPublishedRequestSchema({
    $defs: { d0: { type: "object", properties: { nested: { $ref: "#/$defs/d0" } } } },
    type: "object",
    oneOf: [{ $ref: "#/$defs/d0" }],
  })).toThrow(/cyclic/)
})
