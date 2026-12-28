import { test, expect, beforeEach, afterEach } from "bun:test"
import { chmod, mkdtemp as createDirectory, rm } from "node:fs/promises"
import { join } from "node:path"
import { tmpdir } from "node:os"
import { createHash } from "node:crypto"
import { contractOnDemandEntries, contractOperations, manifestDigest, maxEnvelopeBytes, payloadSchemas } from "./generated-contracts"
import { configureCoreBinary } from "./core-runtime"
import { validateGeneratedEnvelope, envelopeFailurePath, expandedPublishedRequestSchema } from "./generated-contract-tests"
import { mutationProjectionFixture } from "./mutation-projection.fixture"
const testDirectories: string[] = []
async function mkdtemp(prefix: string): Promise<string> {
  const directory = await createDirectory(prefix)
  testDirectories.push(directory)
  return directory
}


const source = await Bun.file(new URL("./concord.ts", import.meta.url)).text()
const primaryConductSource = await Bun.file(new URL("../../.concord/roles/primary-conduct.md", import.meta.url)).text()
const continuationSource = await Bun.file(new URL("../../.concord/instructions/continuation.md", import.meta.url)).text()
const recordsSource = (await Bun.file(new URL("../../.concord/instructions/records.md", import.meta.url)).text()).replace(/\s+/g, " ")
const voiceSource = (await Bun.file(new URL("../../.concord/instructions/voice.md", import.meta.url)).text()).replace(/\s+/g, " ")
const handoffWritingSource = (await Bun.file(new URL("../../skills/concord-handoff-writing/SKILL.md", import.meta.url)).text()).replace(/\s+/g, " ")
// The tests run against a fake runner, so bind the transport to a nominal
// core path instead of the unstamped repository placeholder.
configureCoreBinary("concord")

const adapter = await import("./concord")

const outerSelectedProductID = process.env.CONCORD_SELECTED_PRODUCT_ID
let sessionDirectory: () => Promise<string>
beforeEach(async () => {
  configureCoreBinary("concord")
  sessionDirectory = async () => "/worktree"
  delete process.env.CONCORD_SELECTED_PRODUCT_ID
})
afterEach(async () => {
  if (outerSelectedProductID === undefined) delete process.env.CONCORD_SELECTED_PRODUCT_ID
  else process.env.CONCORD_SELECTED_PRODUCT_ID = outerSelectedProductID
  await Promise.all(testDirectories.splice(0).map(directory => rm(directory, { recursive: true, force: true })))
})
const hostCall = (operation: string, input: Record<string, unknown>) => ({ request: { operation, input } })

test("published tool arguments expose a host-safe request shape", async () => {
  const tools = {
    concord_product_view: adapter.product_view,
    concord_work_browse: adapter.work_browse,
    concord_work_trace: adapter.work_trace,
    concord_domain: adapter.domain,
  } as const
  for (const [toolName, exportedTool] of Object.entries(tools)) {
    const registration: any = exportedTool.input
    expect(registration.required, toolName).toEqual(["request"])
    expect(exportedTool.options.codemode, toolName).toBe(false)
    const published = { ...registration.properties.request, $defs: registration.$defs } as any
    const expected = contractOperations.filter((item: any) => item.tool === toolName).map((item: any) => item.id.split(".")[1])
    expect(published.properties.operation.enum, toolName).toEqual(expected)
    // The published input is compact: the request parent keeps its
    // type, required set, and closure, and the document carries its own
    // local reference table that the expansion resolves.
    expect(published.properties.input.type, toolName).toBe("object")
    expect(published.$defs, toolName).toBeObject()
    expect(() => expandedPublishedRequestSchema(published), toolName).not.toThrow()
    expect(published.oneOf, toolName).toHaveLength(expected.length)
    const branches = (expandedPublishedRequestSchema(published) as any).oneOf
    expect(branches.map((branch: any) => branch.properties.operation.const), toolName).toEqual(expected)
    for (const branch of branches) {
      expect(branch.type, toolName).toBe("object")
      expect(branch.additionalProperties, toolName).toBe(false)
      expect(branch.properties.input.type, toolName).toBe("object")
      expect(branch.properties.input.additionalProperties, toolName).toBe(false)
      // required is the authored set exactly: an operation that requires
      // nothing publishes no required array — publication no longer merges
      // sibling requireds into a fabricated one.
      expect(branch.properties.input.required === undefined || Array.isArray(branch.properties.input.required), toolName).toBe(true)
      expect(Object.keys(branch.properties.input.properties).length, toolName).toBeGreaterThan(0)
    }
    expect(JSON.stringify(published), toolName).not.toContain("~standard")
    expect(JSON.stringify(published), toolName).not.toContain('"def"')
    expect(JSON.stringify(published), toolName).not.toContain("#/properties/request/definitions/")
    // Publication emits closed authored shapes, never the shared allOf or
    // if-then conditional form: the core keeps consuming that form, and a
    // published input carrying allOf or if is the merge fault back again.
    // Authored bounded unions (outcome_payload variants, the resolve
    // product/project selector oneOf) survive as-is.
    expect(JSON.stringify(published), toolName).not.toContain('"allOf"')
    for (const branch of branches) {
      const inputJson = JSON.stringify(branch.properties.input)
      expect(inputJson, toolName).not.toContain('"allOf"')
      expect(inputJson, toolName).not.toContain('"if"')
    }
  }
})

const entries = adapter.onDemandToolEntries()
function mutationEntry(name: string) {
  const entry = entries.find(item => item.name === name)
  if (!entry) throw new Error(`missing Concord entry ${name}`)
  return entry
}

function mutationCall({ request }: ReturnType<typeof hostCall>, context: ReturnType<typeof contextFor>) {
  if (request.operation !== "workflow_action") return mutationEntry(request.operation).execute(request.input, context)
  const { action_id, ...input } = request.input
  return mutationEntry(String(action_id)).execute(input, context)
}

test("work define publishes the record-only issue identity contract", () => {
  const input = mutationEntry("issue_link_record").input as any
  expect(input.required).toEqual(["work_id", "human_key", "remote_issue_uuid", "url", "idempotency_key"])
  expect(input.additionalProperties).toBe(false)
  expect(Object.keys(input.properties).sort()).toEqual(["human_key", "idempotency_key", "remote_issue_uuid", "requested_budget_seconds", "url", "work_id"])
  const validation = ({ description: _description, examples: _examples, ...schema }: Record<string, unknown>) => schema
  for (const name of ["human_key", "url"] as const) {
    expect(validation(input.properties[name])).toEqual(validation(payloadSchemas.work_define_issue_link_record_input.properties[name]))
  }
})

for (const scenario of ["success", "invalid input", "version conflict", "unknown effect"]) {
  test(`Code Mode entry preserves the canonical transport and envelope for ${scenario}`, async () => {
    const tool = "concord_work_transition"
    const operation = "workflow_action"
    const input = { work_id: "work-1", expected_version: 2, idempotency_key: "idem-entry", action_id: "start_execution" }
    const success = { changed_refs: [], next_valid_intents: [] }
    const answer = scenario === "success" ? coreEnvelope(tool, operation, "ok", { ...success, result: success })
      : scenario === "unknown effect" ? { exitCode: 0, stdout: "{", stderr: "" }
      : coreEnvelope(tool, operation, "error", { error: {
        kind: scenario === "invalid input" ? "invalid_input" : "version_conflict",
        retry_safe: false, effect_state: "none", message: "Synthetic core refusal",
        recovery_action: { kind: scenario === "invalid input" ? "correct_request" : "reread_entities" },
        ...(scenario === "version conflict" ? { current_versions: [{ entity_kind: "work", id: "work-1", version: "3" }] } : {}),
      } })
    const run = async (invoke: () => Promise<unknown>) => {
      const calls: unknown[] = []
      adapter.configureConcordAdapter({ runner: runnerWithContext((_argv: string[], stdin: string) => {
        calls.push(JSON.parse(stdin))
        return answer
      }) })
      return { result: await invoke(), calls }
    }
    const expected = await run(() => adapter.invokeConcordOperation(tool, { operation, input }, contextFor()))
    const { action_id: name, ...args } = input
    const actual = await run(async () => {
      const result = await mutationEntry(name).execute(args, contextFor())
      const envelope = JSON.parse(result.content)
      const { tool, operation, outcome, error } = envelope
      expect(result.metadata).toEqual({ tool, operation, outcome, ...(error ? { error: {
        kind: error.kind, message: error.message, effect_state: error.effect_state,
      } } : {}) })
      return envelope
    })
    expect(actual).toEqual(expected)
    expect(actual.calls[0]).toMatchObject({ tool, operation, input, call_envelope: {
      request_id: "session-1-message-1", session_ref: "session-1", agent_ref: "agent-1",
      directory: "/worktree", manifest_digest: manifestDigest,
    } })
    expect(validateGeneratedEnvelope(actual.result)).toBe(true)
    const classified = actual.result as any
    if (scenario === "success") expect(classified.outcome).toBe("ok")
    else expect(classified.error.kind).toBe({
      "invalid input": "invalid_input", "version conflict": "version_conflict", "unknown effect": "operation_conflict",
    }[scenario])
  })
}

test("an entry replays the canonical mutation without changing the key or result", async () => {
  const tool = "concord_work_transition"
  const operation = "workflow_action"
  const args = { work_id: "work-1", expected_version: 2, idempotency_key: "idem-replay" }
  const input = { ...args, action_id: "start_execution" }
  const result = { changed_refs: [], next_valid_intents: [] }
  const original = coreEnvelope(tool, operation, "ok", { ...result, result })
  const calls: unknown[] = []
  adapter.configureConcordAdapter({ runner: { async run(argv, stdin) {
    if (argv[1] === "project-resolve") return { exitCode: 0, stdout: JSON.stringify(contextResponse()), stderr: "" }
    const { tool, operation, input } = JSON.parse(stdin)
    calls.push({ tool, operation, input })
    return { exitCode: 0, stdout: JSON.stringify(original), stderr: "" }
  } } })

  const direct = await adapter.invokeConcordOperation(tool, { operation, input }, contextFor())
  const expected = { tool, operation, input }
  expect(direct).toEqual(original)
  const entry = mutationEntry("start_execution")
  for (const messageID of ["first-entry", "replayed-entry"]) {
    const hostResult = await entry.execute(args, { ...contextFor(), messageID })
    expect(hostResult.content).toBe(JSON.stringify(original))
  }
  expect(calls).toEqual([expected, expected, expected])
})

test("an action entry refuses a supplied selector without spawning the core", async () => {
  let starts = 0
  adapter.configureConcordAdapter({ runner: { run: async () => {
    starts++
    throw new Error("must not start")
  } } })
  const { content, metadata } = await mutationEntry("record_review").execute({ action_id: "complete" }, contextFor())
  const envelope = JSON.parse(content)
  expect(validateGeneratedEnvelope(envelope)).toBe(true)
  expect(envelope).toMatchObject({
    tool: "concord_work_transition", operation: "workflow_action", outcome: "error",
    error: { kind: "invalid_input", effect_state: "none" },
  })
  expect(metadata).toEqual({
    tool: envelope.tool, operation: envelope.operation, outcome: envelope.outcome,
    error: { kind: envelope.error.kind, effect_state: envelope.error.effect_state, message: envelope.error.message },
  })
  expect(starts).toBe(0)
})

test("issue link record forwards the recorded key UUID and URL unchanged", async () => {
  const input = {
    work_id: "work-1",
    human_key: "EX-3",
    remote_issue_uuid: "cccccccc-0000-0000-0000-000000000003",
    url: "https://linear.app/example/issue/EX-3",
    idempotency_key: "link-record-1",
  }
  const invokes: any[] = []
  adapter.configureConcordAdapter({ runner: runnerWithContext((_argv: string[], stdin: string) => {
    invokes.push(JSON.parse(stdin))
    return coreEnvelope("concord_work_define", "issue_link_record", "ok", {
      changed_refs: [], next_valid_intents: [],
      result: { changed_refs: [], next_valid_intents: [] },
    })
  }) })
  const result: any = await rawHostResult(mutationEntry("issue_link_record").execute(input, contextFor()))
  expect(validateGeneratedEnvelope(result), JSON.stringify(result)).toBe(true)
  expect(result.outcome).toBe("ok")
  expect(result.origin).toBe("core")
  expect(invokes).toHaveLength(1)
  expect(invokes[0]).toMatchObject({ tool: "concord_work_define", operation: "issue_link_record", input })
})

test("published tool schemas type every enum node", () => {
  // Moonshot's flavored tool-schema validator refuses enum nodes without an
  // explicit type, so the published surface must type each one.
  const untyped: string[] = []
  const walk = (value: unknown, path: string, seen: Set<unknown>) => {
    if (typeof value !== "object" || value === null || seen.has(value)) return
    seen.add(value)
    if (Array.isArray(value)) {
      value.forEach((item, index) => walk(item, `${path}[${index}]`, seen))
      return
    }
    for (const [key, item] of Object.entries(value)) {
      if (key === "enum" && !("type" in (value as Record<string, unknown>))) untyped.push(path)
      walk(item, `${path}.${key}`, seen)
    }
  }
  for (const toolName of ["concord_product_view", "concord_work_browse", "concord_work_trace", "concord_work_define", "concord_domain", "concord_work_transition", "concord_work_relate"]) {
    if (entries.some(entry => entry.options.permission === toolName)) continue
    walk(adapter.publishedRequestSchema(toolName), toolName, new Set())
  }
  for (const entry of entries) walk(entry.input, entry.name, new Set())
  expect(untyped).toEqual([])
})

test("every direct tool and Code Mode entry returns one serialized Concord envelope", async () => {
  const direct = [adapter.product_view, adapter.work_browse, adapter.work_trace, adapter.domain]
    .map(tool => {
      const operation = contractOperations.find(candidate => candidate.tool === tool.name)!.id.split(".")[1]
      return { toolName: tool.name, operation, call: () => tool.execute(hostCall(operation, {}), contextFor()) }
    })
  const mutations = contractOnDemandEntries.map(({ tool: toolName, operation, name }) => ({
    toolName, operation, call: () => mutationEntry(name).execute({}, contextFor()),
  }))
  for (const { toolName, operation, call } of [...direct, ...mutations]) {
    const error = { kind: "internal_error", retry_safe: false, recovery_action: { kind: "contact_operator" }, effect_state: "none" }
    const core = coreEnvelope(toolName, operation, "error", { error })
    expect(validateGeneratedEnvelope(core), `${toolName} core fixture`).toBe(true)
    adapter.configureConcordAdapter({ runner: runnerWithContext(core) })
    const hostResult = await call()
    expect(hostResult.metadata).toEqual({
      tool: toolName, operation, outcome: "error", error: { kind: error.kind, effect_state: error.effect_state },
    })
    expect(typeof hostResult.content).toBe("string")
    expect(hostResult).not.toHaveProperty("output")
    const envelope = JSON.parse(hostResult.content)
    expect(hostResult.content).toBe(JSON.stringify(envelope))
    expect(validateGeneratedEnvelope(envelope), `${toolName} returned invalid envelope: ${hostResult.content}`).toBe(true)
    expect(envelope.tool).toBe(toolName)
    expect(envelope.operation).toBe(operation)
  }
})

test("request-wrapped tools refuse a missing request wrapper before any host effect", async () => {
  const tools = { product_view: adapter.product_view, work_browse: adapter.work_browse, work_trace: adapter.work_trace, domain: adapter.domain }
  let calls = 0
  adapter.configureConcordAdapter({ runner: { run: async () => { calls++; throw new Error("must not run") } } })
  for (const [name, exportedTool] of Object.entries(tools)) {
    const toolName = `concord_${name}`
    const operation = contractOperations.find((candidate) => candidate.tool === toolName)!.id.split(".")[1]
    for (const args of [{ operation, input: {} }, { operation, request: null }, { operation, request: [] }, {}, { request: null }, { request: [] }, { request: "invalid" }, { operation: "unknown" }, { operation: "x".repeat(65536) }, { operation: 1 }]) {
      const result: any = await exportedTool.execute(args as any, contextFor())
      const envelope = JSON.parse(result.content)
      expect(envelope.error).toMatchObject({ kind: "invalid_input", effect_state: "none", retry_safe: false, recovery_action: { kind: "correct_request" } })
      expect(envelope.error.message).toContain("request wrapper")
      const { kind, message, effect_state } = envelope.error
      expect(result.metadata).toEqual({ tool: envelope.tool, operation: envelope.operation, outcome: envelope.outcome, error: { kind, message, effect_state } })
      expect(envelope.tool).toBe(toolName)
      expect(envelope.operation).toBe("operation" in args && args.operation === operation ? operation : "")
      expect(validateGeneratedEnvelope(envelope), result.content).toBe(true)
      if (envelope.operation === "") {
        expect(validateGeneratedEnvelope({ ...envelope, origin: "core" })).toBe(false)
      }
      for (const error of [{ kind: "transport_failure", recovery_action: { kind: "contact_operator" } }, { adapter_reason: "missing_binary" }, { effect_state: "possible" }, { retry_safe: true }, { recovery_action: { kind: "retry_same_request" } }]) {
        expect(validateGeneratedEnvelope({ ...envelope, error: { ...envelope.error, ...error } })).toBe(false)
      }
    }
  }
  expect(calls).toBe(0)
})

for (const [name, args, expected] of [
  ["absent", { operation: "resolve", input: { secret: "private-value" } }, 'Missing request wrapper; top-level keys received: "operation", "input".'],
  ["string", { request: '{"secret":"private-value"}' }, "Invalid request wrapper: received string."],
  ["array", { request: ["private-value"] }, "Invalid request wrapper: received array."],
  ["empty arguments", {}, "Missing request wrapper; no top-level keys received."],
  ["null", { request: null }, "Invalid request wrapper: received null."],
  ["number", { request: 42 }, "Invalid request wrapper: received number."],
  ["512-byte key listing", { ["a".repeat(500)]: 1, last: 2 }, `Missing request wrapper; top-level keys received: "${"a".repeat(500)}", "last".`],
  ["513-byte key listing", { ["a".repeat(501)]: 1, last: 2 }, `Missing request wrapper; top-level keys received: "${"a".repeat(501)}", additional keys omitted.`],
] as const) {
  test(`request wrapper refusal identifies ${name} without argument values`, async () => {
    adapter.configureConcordAdapter({ runner: { run: async () => { throw new Error("must not run") } } })
    const result = await adapter.product_view.execute(args, contextFor())
    const envelope = JSON.parse(result.content)
    expect(envelope.error).toMatchObject({ kind: "invalid_input", adapter_reason: "invalid_request_wrapper", effect_state: "none", retry_safe: false, recovery_action: { kind: "correct_request" } })
    expect(envelope.error.message).toBe(`${expected} Correct the request and submit {request: {operation, input}}; unchanged replay is not a correction.`)
    expect(envelope.error.message).not.toContain("private-value")
    expect(validateGeneratedEnvelope(envelope)).toBe(true)
  })
}

for (const [toolName, exportedTool, operations] of [
  ["concord_product_view", adapter.product_view, "resolve, snapshot"],
] as const) {
  for (const [label, request, fault] of [
    ["omitted", { input: { secret: "private-value" } }, "is missing"],
    ["undefined", { operation: undefined, input: {} }, "is missing"],
    ["empty", { operation: "", input: {} }, "is empty"],
    ["numeric", { operation: 42, input: {} }, "received number"],
    ["null", { operation: null, input: {} }, "received null"],
    ["array", { operation: [], input: {} }, "received array"],
    ["unknown", { operation: "private-value", input: {} }, `is not an operation of ${toolName}`],
  ] as const) {
    test(`${toolName} refuses ${label} request.operation before transport`, async () => {
      let calls = 0
      adapter.configureConcordAdapter({ runner: { run: async () => { calls++; throw new Error("must not run") } } })
      const result = await exportedTool.execute({ request }, contextFor())
      const envelope = JSON.parse(result.content)
      expect(envelope).toMatchObject({ origin: "adapter", operation: "", error: { kind: "invalid_input", adapter_reason: "invalid_request_wrapper", effect_state: "none", retry_safe: false, recovery_action: { kind: "correct_request" } } })
      expect(envelope.error.message).toBe(`Invalid request wrapper: request.operation ${fault}. Admitted operations: ${operations}. Correct the request and submit {request: {operation, input}}; unchanged replay is not a correction.`)
      expect(envelope.error.message).not.toContain("private-value")
      expect(validateGeneratedEnvelope(envelope)).toBe(true)
      expect(calls).toBe(0)
    })
  }
}

async function coordinatorDouble() {
  const root = await mkdtemp(join(tmpdir(), "concord-wrapper-parity-"))
  const coordinator = new URL("./evals/coordinator", import.meta.url).pathname
  const production = new URL("./concord.ts", import.meta.url).pathname
  const script = `import sys
sys.dont_write_bytecode = True
from pathlib import Path
sys.path.insert(0, sys.argv[1])
import run
root = Path(sys.argv[2])
for relative, content in run.double_sources(root, {}, sdk_tool="unused", production_concord=Path(sys.argv[3])).items():
    path = root / relative
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(content)
`
  const generated = Bun.spawnSync(["python3", "-c", script, coordinator, root, production])
  expect(generated.exitCode, generated.stderr.toString()).toBe(0)
  return import(join(root, ".opencode/plugins/coordinator/concord.ts"))
}

test("coordinator recording double matches production wrapper diagnostics", async () => {
  const double = await coordinatorDouble()
  const cases: unknown[] = [null, "not-an-object", [], { operation: "resume", input: {} }, {}, { request: null }, { request: 2 }, { request: "private-value" }, { request: [] }, { ["a".repeat(500)]: 1, last: 2 }, { ["a".repeat(501)]: 1, last: 2 }, { request: { input: {} } }, { request: { operation: undefined, input: {} } }, { request: { operation: "", input: {} } }, { request: { operation: 1, input: {} } }, { request: { operation: null, input: {} } }, { request: { operation: [], input: {} } }, { request: { operation: "private-value", input: {} } }]
  for (const args of cases) {
    const actual = JSON.parse((await double.work_trace.execute(args, contextFor())).content)
    const expected = JSON.parse((await adapter.work_trace.execute(args, contextFor())).content)
    expect({ message: actual.error.message, kind: actual.error.kind, adapter_reason: actual.error.adapter_reason }, JSON.stringify(args)).toEqual({ message: expected.error.message, kind: expected.error.kind, adapter_reason: expected.error.adapter_reason })
  }
})

for (const [name, args] of [
  ["string input", "invalid"],
  ["array input", []],
] as const) {
  test(`coordinator double and production differ for ${name}`, async () => {
    const double = await coordinatorDouble()
    const actual = JSON.parse((await double.mutationEntries.find((entry: any) => entry.name === "record_review").execute(args, contextFor())).content)
    expect(actual.error.message).toBe("Missing or invalid request input: submit the entry's input object.")
    const observations = []
    for (const message of ["synthetic host failure one", "synthetic host failure two"]) {
      adapter.configureConcordAdapter({ runner: { run: async () => { throw new Error(message) } } })
      const expected = JSON.parse((await mutationEntry("record_review").execute(args, contextFor())).content)
      observations.push({ message: expected.error.message, kind: expected.error.kind, adapter_reason: expected.error.adapter_reason })
      expect({ message: actual.error.message, kind: actual.error.kind, adapter_reason: actual.error.adapter_reason }).not.toEqual(observations.at(-1))
    }
    expect(observations.map(item => item.message)).toEqual(["Error: synthetic host failure one", "Error: synthetic host failure two"])
  })
}

test("record_delivery sends commit evidence through the entry", async () => {
  const input = {
    work_id: "work-1", expected_version: 1, action_id: "record_delivery", idempotency_key: "delivery-1",
    fields: { delivery_artifact: "artifact:example", delivery_state: "asserted" },
    evidence: [{ kind: "commit", authority: "github", locator_kind: "pull_request", locator: "https://github.com/example/project/pull/1", version: "0123456789abcdef0123456789abcdef01234567" }],
  }
  let invoked = false
  adapter.configureConcordAdapter({ runner: runnerWithContext(() => {
    invoked = true
    return coreEnvelope("concord_work_transition", "workflow_action", "error", {
      error: { kind: "internal_error", retry_safe: false, recovery_action: { kind: "contact_operator" }, effect_state: "none" },
    })
  }) })
  const result = await mutationCall(hostCall("workflow_action", input), contextFor())
  const envelope = JSON.parse(result.content)
  expect(envelope.error?.adapter_reason).not.toBe("invalid_request_wrapper")
  expect(invoked).toBe(true)
  expect(envelope.origin).toBe("core")
})

test("oversize core results become bounded ToolResult error envelopes", async () => {
  const oversized = coreEnvelope("concord_product_view", "resolve", "error", {
    warnings: [{ kind: "diagnostic", details: { message: "x".repeat(52_000) } }],
    error: { kind: "internal_error", retry_safe: false, recovery_action: { kind: "contact_operator" }, effect_state: "none" },
  })
  expect(validateGeneratedEnvelope(oversized)).toBe(true)
  expect(Buffer.byteLength(JSON.stringify(oversized))).toBeGreaterThan(51_200)
  adapter.configureConcordAdapter({ runner: runnerWithContext(oversized) })
  const hostResult = await adapter.product_view.execute(hostCall("resolve", {}), contextFor())
  expect(typeof hostResult.content).toBe("string")
  expect(hostResult).not.toHaveProperty("output")
  expect(hostResult.metadata).not.toHaveProperty("truncated")
  expect(Buffer.byteLength(hostResult.content)).toBeLessThanOrEqual(51_200)
  const envelope = JSON.parse(hostResult.content)
  expect(validateGeneratedEnvelope(envelope)).toBe(true)
  expect(envelope.error.kind).toBe("malformed_response")
  expect(envelope.error.adapter_reason).toBe("malformed_core_response")
})

test("transport boundaries stay fail-closed", () => {
  expect(source).toContain("concordBinaryPath(), \"invoke\"")
  expect(source).toContain("malformed_core_response")
  expect(source).toContain("operation_conflict")
  expect(source).not.toContain("console.log")
})

test("project context is resolved before invoke", async () => {
  const previous = process.env.CONCORD_SELECTED_PRODUCT_ID
  process.env.CONCORD_SELECTED_PRODUCT_ID = "product-launcher-51"
  const requests: any[] = []
  try {
    await runProduct({ async run(_argv: string[], input: string) {
      requests.push(JSON.parse(input))
      return requests.length === 1
        ? { exitCode: 0, stdout: JSON.stringify(contextResponse()), stderr: "" }
        : { exitCode: 1, stdout: "", stderr: "invoke not needed" }
    } })
  } finally {
    if (previous === undefined) delete process.env.CONCORD_SELECTED_PRODUCT_ID
    else process.env.CONCORD_SELECTED_PRODUCT_ID = previous
  }
  expect(requests[0]).toEqual({ directory: "/worktree", worktree: "/worktree" })
  expect(requests[1].call_envelope.ambient_project_id).toBe("project-1")
  expect(requests[1].call_envelope.selected_product_id).toBe("product-launcher-51")
})

test("project resolution and envelopes use the live session directory", async () => {
  const requests: any[] = []
  sessionDirectory = async () => "/moved"
  adapter.configureConcordAdapter({ runner: {
    async run(_argv: string[], input: string) {
      requests.push(JSON.parse(input))
      if (requests.length === 1) return { exitCode: 0, stdout: JSON.stringify(contextResponse()), stderr: "" }
      return { exitCode: 0, stdout: JSON.stringify(coreEnvelope("concord_product_view", "resolve", "ok", { result: { product_id: "product-1", projects: [], stage: "prototype" } })), stderr: "" }
    },
  } })
  const result: any = await rawHostResult(adapter.product_view.execute(hostCall("resolve", {}), { ...contextFor(), directory: "/stale", worktree: "/stale" }))
  expect(result.outcome).toBe("ok")
  expect(requests[0]).toEqual({ directory: "/moved", worktree: "/moved" })
  expect(requests[1].call_envelope.directory).toBe("/moved")
  expect(requests[1].call_envelope.worktree).toBe("/moved")
  expect(JSON.stringify(requests[1])).not.toContain("/stale")
})

test("an unreadable session directory refuses before core transport", async () => {
  sessionDirectory = async () => { throw new Error("directory unreadable") }
  let calls = 0
  adapter.configureConcordAdapter({ runner: { async run() { calls++; throw new Error("core transport must not run") } } })
  const result: any = await rawHostResult(adapter.product_view.execute(hostCall("resolve", {}), contextFor()))
  expect(result.outcome).toBe("error")
  expect(result.error.kind).toBe("transport_failure")
  expect(result.error.adapter_reason).toBe("session_directory_unreadable")
  expect(calls).toBe(0)
})

test("single core response rejects invalid trailing content", async () => {
  for (const suffix of [" garbage", "\n{}"] as const) {
    let calls = 0
    const result: any = await runProduct({ async run() {
      calls++
      if (calls === 1) return { exitCode: 0, stdout: JSON.stringify(contextResponse()), stderr: "" }
      return { exitCode: 0, stdout: `{"schema_version":"1.0"}${suffix}`, stderr: "" }
    } })
    assertAdapterEnvelope(result)
    expect(result.error.kind).toBe("malformed_response")
    expect(result.error.adapter_reason).toBe("malformed_core_response")
  }
})

// A core response whose manifest digest differs from the adapter's generated
// contract is version skew: the adapter files on disk were replaced by a newer
// release while this session still runs the old module. It is deterministic,
// so it must be typed and name the remedy, not fold into malformed_core_response.
const foreignDigest = (envelope: Record<string, unknown>) => ({ ...envelope, manifest_digest: "sha256:" + "0".repeat(63) + "1" })

test("a read answered by a newer core contract is typed as version skew", async () => {
  const runner = runnerWithContext((_argv: string[]) => foreignDigest(coreEnvelope("concord_product_view", "resolve", "ok", { result: { product_id: "product-1", projects: [], stage: "prototype" } })))
  const result: any = await runProduct(runner)
  assertAdapterEnvelope(result)
  expect(result.error.kind).toBe("transport_failure")
  expect(result.error.adapter_reason).toBe("manifest_mismatch")
  expect(result.error.effect_state).toBe("none")
  expect(result.error.recovery_action.kind).toBe("contact_operator")
  expect(result.error.message).toContain("restart")
  expect(result.error.message).toContain("sha256:" + "0".repeat(63) + "1")
  expect(result.error.message).toContain(manifestDigest)
  expect(runner.calls()).toBe(2)
})

test("a mutation answered by a newer core contract refuses without retry", async () => {
  const runner = runnerWithContext(foreignDigest(coreEnvelope("concord_work_define", "capture", "ok", { changed_refs: [] })))
  adapter.configureConcordAdapter({ runner })
  const result: any = await rawHostResult(mutationCall(hostCall("capture", { title: "t", kind: "task", project_ids: ["p"], human_key: "ZZ-1", remote_issue_uuid: "u", url: "https://linear.app/example/issue/ZZ-1", idempotency_key: "k" }), contextFor()))
  assertAdapterEnvelope(result)
  expect(result.error.kind).toBe("transport_failure")
  expect(result.error.adapter_reason).toBe("manifest_mismatch")
  expect(result.error.effect_state).toBe("none")
  expect(result.error.recovery_action.kind).toBe("contact_operator")
  expect(result.error.message).toContain("restart")
  expect(result.error.message).toContain("sha256:" + "0".repeat(63) + "1")
  expect(result.error.message).toContain(manifestDigest)
  expect(runner.calls()).toBe(2)
})

test("a same-generation malformed response is still malformed_core_response", async () => {
  const result: any = await runProduct(runnerWithContext(coreEnvelope("concord_product_view", "resolve", "ok", { result: { unexpected: true } })))
  assertAdapterEnvelope(result)
  expect(result.error.kind).toBe("malformed_response")
  expect(result.error.adapter_reason).toBe("malformed_core_response")
  // A read cannot have written, so its failure never reports a possible
  // effect and never sends the caller to reconcile a write.
  expect(result.error.effect_state).toBe("none")
  expect(result.error.recovery_action.kind).toBe("retry_same_request")
})

// A read failure on a mutation-bearing tool must never report a possible
// effect or a reconcile recovery.
test("a failed domain list read never reports a possible effect", async () => {
  adapter.configureConcordAdapter({ runner: runnerWithContext({ exitCode: 1, stdout: "", stderr: "core marshal failure" }) })
  const result: any = await rawHostResult(adapter.domain.execute(hostCall("list", { product_id: "product-1" }), contextFor()))
  assertAdapterEnvelope(result)
  expect(result.error.kind).toBe("transport_failure")
  expect(result.error.adapter_reason).toBe("io_failure")
  expect(result.error.effect_state).toBe("none")
  expect(result.error.recovery_action.kind).toBe("retry_same_request")
})

test("typed CLI input refusals report invalid_input and no effect", async () => {
  for (const call of [() => mutationEntry("capture").execute({}, contextFor()),
    () => adapter.domain.execute(hostCall("list", {}), contextFor())]) {
    adapter.configureConcordAdapter({ runner: runnerWithContext({ exitCode: 64, stdout: "", stderr: "concord invoke: missing required field input" }) })
    const result: any = await rawHostResult(call())
    assertAdapterEnvelope(result)
    expect(result.error).toMatchObject({ kind: "invalid_input", effect_state: "none", retry_safe: false, recovery_action: { kind: "correct_request" } })
    expect(result.error.message).toContain("missing required field input")
  }
})

test("validation text without the typed CLI signal cannot erase a possible effect", async () => {
  for (const response of [{ exitCode: 1, stdout: "", stderr: "missing required field input" }, ...["not-json", "\n", " \t"].map((stdout) => ({ exitCode: 64, stdout, stderr: "missing required field input" }))]) {
    adapter.configureConcordAdapter({ runner: runnerWithContext(response) })
    const result: any = await rawHostResult(mutationCall(hostCall("capture", {}), contextFor()))
    expect(result.error.effect_state).toBe("possible")
    expect(result.error.kind).not.toBe("invalid_input")
  }
})

test("unknown-effect mutation errors do not expose failed response data", async () => {
  const committed = coreEnvelope("concord_work_transition", "lifecycle", "ok", {
    result: { changed_refs: [], next_valid_intents: [] },
    changed_refs: [], next_valid_intents: [], work_id: "work-1", unexpected_field: true,
  })
  const invalidResponse: any = await runTransition(runnerWithContext(committed))
  expect(invalidResponse.error.kind).toBe("operation_conflict")
  expect(invalidResponse.error.effect_state).toBe("possible")
  expect(invalidResponse.error.details.salvaged).toMatchObject({ work_id: "work-1", changed_refs: [] })

  const malformedResponse: any = await runTransition(runnerWithContext({ exitCode: 0, stdout: "not-json", stderr: "" }))
  expect(malformedResponse.error.kind).toBe("operation_conflict")
  expect(malformedResponse.error.effect_state).toBe("possible")
  expect(malformedResponse.error.details.reconcile_attempted).toBe(true)
})

// The #694/#701 drift shape: a member the envelope law does not declare,
// nested inside a schema branch. The refusal names the member, so the operator
// reads which field failed instead of bisecting the envelope by hand.
test("a contract-failing mutation names the offending member", async () => {
  const drifted = coreEnvelope("concord_work_transition", "lifecycle", "ok", {
    result: { changed_refs: [], next_valid_intents: [] },
    changed_refs: [], next_valid_intents: [],
    resolved_scope: { product_id: "product-1", project_ids: ["project-1"], scope_version: "v1", work_ids: [], product_ids: ["product-1"] },
  })
  expect(validateGeneratedEnvelope(drifted)).toBe(false)
  expect(envelopeFailurePath(drifted)).toBe("resolved_scope")
  const result: any = await runTransition(runnerWithContext(drifted))
  assertAdapterEnvelope(result)
  expect(result.error.kind).toBe("operation_conflict")
  expect(result.error.adapter_reason).toBe("unknown_effect")
  expect(result.error.effect_state).toBe("possible")
  expect(result.error.message).toContain("member resolved_scope failed the generated envelope contract")
})

test("strict response failures salvage bounded entity identifiers", async () => {
  const committed = coreEnvelope("concord_work_transition", "lifecycle", "ok", {
    result: { changed_refs: [], next_valid_intents: [] },
    changed_refs: [{ entity_kind: "work", id: "work-1", version: "2" }],
    next_valid_intents: [], work_id: "work-1", worktree_path: "/worktrees/work-1", unexpected_field: true,
  })
  const result: any = await runTransition(runnerWithContext(committed))
  assertAdapterEnvelope(result)
  expect(result.error.details.salvaged).toEqual({
    work_id: "work-1",
    changed_refs: [{ entity_kind: "work", id: "work-1", version: "2" }],
  })
  expect(result.outcome).toBe("error")
})

test("possible mutation failures reconcile by the request work ID", async () => {
  const committed = coreEnvelope("concord_work_transition", "lifecycle", "ok", {
    result: { changed_refs: [], next_valid_intents: [] },
    changed_refs: [], next_valid_intents: [], work_id: "work-1", unexpected_field: true,
  })
  const readback = coreEnvelope("concord_work_browse", "list", "ok", {
    result: { items: [{ id: "work-1", kind: "task", title: "Task", lifecycle: "completed", version: 3 }] },
  })
  let calls = 0
  let reconciliationInput: any
  const result: any = await runTransition({ async run(_argv: string[], input: string) {
    calls++
    if (calls === 1 || calls === 3) return { exitCode: 0, stdout: JSON.stringify(contextResponse()), stderr: "" }
    if (calls === 4) reconciliationInput = JSON.parse(input).input
    return { exitCode: 0, stdout: JSON.stringify(calls === 2 ? committed : readback), stderr: "" }
  } })
  expect(calls).toBe(4)
  expect(reconciliationInput.work_ids).toEqual(["work-1"])
  expect(result.error.details.reconciled).toEqual({ found: true, lifecycle: "completed", version: 3 })
})

test("malformed mutation successes use the same reconciliation wrapper", async () => {
  const invalid = coreEnvelope("concord_work_transition", "lifecycle", "ok", {
    result: { changed_refs: [], next_valid_intents: [] },
    changed_refs: [], next_valid_intents: [], unexpected_field: true,
  })
  const readback = coreEnvelope("concord_work_browse", "list", "ok", {
    result: { items: [] },
  })
  let calls = 0
  const result: any = await runTransition({ async run() {
    calls++
    if (calls === 1 || calls === 3) return { exitCode: 0, stdout: JSON.stringify(contextResponse()), stderr: "" }
    return { exitCode: 0, stdout: JSON.stringify(calls === 2 ? invalid : readback), stderr: "" }
  } })
  expect(calls).toBe(4)
  expect(result.error.details.reconciled).toEqual({ found: false, lifecycle: null, version: null })
})

test("transport failures reconcile the request work ID", async () => {
  const readback = coreEnvelope("concord_work_browse", "list", "ok", {
    result: { items: [{ id: "work-1", kind: "task", title: "Task", lifecycle: "in_progress", version: 2 }] },
  })
  let calls = 0
  const result: any = await runTransition({ async run() {
    calls++
    if (calls === 1 || calls === 3) return { exitCode: 0, stdout: JSON.stringify(contextResponse()), stderr: "" }
    return calls === 2 ? { exitCode: 1, stdout: "", stderr: "broken pipe" } : { exitCode: 0, stdout: JSON.stringify(readback), stderr: "" }
  } })
  expect(calls).toBe(4)
  expect(result.error.details.reconciled).toEqual({ found: true, lifecycle: "in_progress", version: 2 })
  expect(result.error.details.salvaged).toBeUndefined()
})

test("runner exceptions reconcile the request work ID", async () => {
  const readback = coreEnvelope("concord_work_browse", "list", "ok", { result: { items: [] } })
  let calls = 0
  const result: any = await runTransition({ async run() {
    calls++
    if (calls === 1 || calls === 3) return { exitCode: 0, stdout: JSON.stringify(contextResponse()), stderr: "" }
    if (calls === 2) throw new Error("runner failed during mutation")
    return { exitCode: 0, stdout: JSON.stringify(readback), stderr: "" }
  } })
  expect(calls).toBe(4)
  expect(result.error.effect_state).toBe("possible")
  expect(result.error.recovery_action.kind).toBe("reconcile_operation")
  expect(result.error.details.reconciled).toEqual({ found: false, lifecycle: null, version: null })
})

// A mutation's core child can commit its transaction before an abort, a
// timeout, or a crash kills it, so a runner failure after the invoke started
// reports a possible effect and reconciles the request work ID. A missing
// binary started nothing and keeps the no-effect refusal.
test("mutation runner failures after the invoke started report a possible effect", async () => {
  const readback = coreEnvelope("concord_work_browse", "list", "ok", {
    result: { items: [{ id: "work-1", kind: "task", title: "Task", lifecycle: "completed", version: 3 }] },
  })
  const failures: Array<[string, () => unknown]> = [
    ["timeout", () => Object.assign(new Error("core invocation timed out"), { name: "TimeoutError" })],
    ["cancelled", () => Object.assign(new Error("aborted"), { name: "AbortError" })],
    ["spawn_failure", () => new Error("core child died")],
  ]
  for (const [label, failure] of failures) {
    let calls = 0
    const result: any = await runTransition({ async run() {
      calls++
      if (calls === 1 || calls === 3) return { exitCode: 0, stdout: JSON.stringify(contextResponse()), stderr: "" }
      if (calls === 2) throw failure()
      return { exitCode: 0, stdout: JSON.stringify(readback), stderr: "" }
    } })
    assertAdapterEnvelope(result)
    expect(result.error.kind, label).toBe("operation_conflict")
    expect(result.error.adapter_reason, label).toBe("unknown_effect")
    expect(result.error.effect_state, label).toBe("possible")
    expect(result.error.recovery_action.kind, label).toBe("reconcile_operation")
    expect(result.error.details.reconciled, label).toEqual({ found: true, lifecycle: "completed", version: 3 })
  }

  let calls = 0
  const missing: any = await runTransition({ async run() {
    calls++
    if (calls === 1) return { exitCode: 0, stdout: JSON.stringify(contextResponse()), stderr: "" }
    throw Object.assign(new Error("spawn concord ENOENT"), { code: "ENOENT" })
  } })
  assertAdapterEnvelope(missing)
  expect(calls).toBe(2)
  expect(missing.error.adapter_reason).toBe("missing_binary")
  expect(missing.error.effect_state).toBe("none")
})

// ENOENT is the spawn's own failure: the binary never resolved and no child
// started, so the refusal keeps effect none whatever the abort signal's
// state.
test("an aborted signal does not mask a missing binary on a mutation", async () => {
  const controller = new AbortController()
  controller.abort()
  let calls = 0
  adapter.configureConcordAdapter({ runner: { async run() {
    calls++
    if (calls === 1) return { exitCode: 0, stdout: JSON.stringify(contextResponse()), stderr: "" }
    throw Object.assign(new Error("spawn concord ENOENT"), { code: "ENOENT" })
  } } })
  const missing: any = await rawHostResult(mutationCall(
    hostCall("lifecycle", { work_id: "work-1", expected_version: 2, target: "completed", reason: "done", idempotency_key: "idem-1" }),
    contextFor(controller),
  ))
  assertAdapterEnvelope(missing)
  expect(calls).toBe(2)
  expect(missing.error.kind).toBe("transport_failure")
  expect(missing.error.adapter_reason).toBe("missing_binary")
  expect(missing.error.effect_state).toBe("none")
  expect(missing.error.recovery_action.kind).toBe("contact_operator")
  expect(missing.error.details?.reconciled).toBeUndefined()
})

// A read's thrown runner failure keeps the no-effect refusal: the child's
// death names the transport event, and a read cannot have written, so the
// refusal never reports a possible effect and never reconciles.
test("a read's thrown runner failure at the invoke keeps the no-effect refusal", async () => {
  let calls = 0
  const result: any = await runProduct({ async run() {
    calls++
    if (calls === 1) return { exitCode: 0, stdout: JSON.stringify(contextResponse()), stderr: "" }
    throw Object.assign(new Error("aborted"), { name: "AbortError" })
  } })
  assertAdapterEnvelope(result)
  expect(result.error.kind).toBe("cancelled")
  expect(result.error.adapter_reason).toBe("cancelled_no_effect")
  expect(result.error.effect_state).toBe("none")
  expect(result.error.recovery_action.kind).toBe("retry_same_request")
  expect(result.error.details?.reconciled).toBeUndefined()
})

test("oversized mutation envelopes reconcile the request work ID", async () => {
  const oversized = coreEnvelope("concord_work_transition", "lifecycle", "ok", {
    result: { changed_refs: [], next_valid_intents: [] }, changed_refs: [], next_valid_intents: [],
    warnings: [{ kind: "diagnostic", details: { message: "x".repeat(52_000) } }],
  })
  expect(validateGeneratedEnvelope(oversized)).toBe(true)
  const readback = coreEnvelope("concord_work_browse", "list", "ok", { result: { items: [] } })
  let calls = 0
  const result: any = await runTransition({ async run() {
    calls++
    if (calls === 1 || calls === 3) return { exitCode: 0, stdout: JSON.stringify(contextResponse()), stderr: "" }
    return { exitCode: 0, stdout: JSON.stringify(calls === 2 ? oversized : readback), stderr: "" }
  } })
  expect(calls).toBe(4)
  expect(result.error.kind).toBe("operation_conflict")
  expect(result.error.details.reconciled).toEqual({ found: false, lifecycle: null, version: null })
})

const contextResponse = (main_worktree = true, product_ids = ["product-1"]) => ({ project_id: "project-1", product_ids, scope_version: "1", main_worktree })
const contextFor = (controller = new AbortController()): any => ({ sessionID: "session-1", messageID: "message-1", agent: "agent-1", signal: controller.signal, sessionDirectory })
const rawHostResult = async (result: Promise<{ content: string; metadata: Record<string, unknown> }>) => {
  const value = await result
  expect(typeof value.content).toBe("string")
  expect(value).not.toHaveProperty("output")
  expect(value.metadata).not.toHaveProperty("truncated")
  return JSON.parse(value.content)
}
const assertAdapterEnvelope = (value: any) => {
  expect(validateGeneratedEnvelope(value), JSON.stringify(value)).toBe(true)
  expect(value.origin).toBe("adapter")
  expect(value.outcome).toBe("error")
}
const runProduct = (runner: any, options: { controller?: AbortController } = {}) => {
  adapter.configureConcordAdapter({ runner })
  return rawHostResult(adapter.product_view.execute(hostCall("resolve", { product_id: "product-1" }), contextFor(options.controller)))
}
const runnerWithContext = (invoke: any) => {
  let calls = 0
  return { calls: () => calls, async run(argv: string[], input: string, signal: AbortSignal) { calls++; if (calls === 1) return { exitCode: 0, stdout: JSON.stringify(contextResponse()), stderr: "" }; const response = typeof invoke === "function" ? invoke(argv, input, signal, calls) : invoke; return response && typeof response === "object" && "stdout" in response ? response : { exitCode: 0, stdout: JSON.stringify(response), stderr: "" } } }
}

test("boot reference documents survive the adapter JSON transport", async () => {
  // These compact documents model Go json.Marshal output, including its HTML
  // and Unicode separator escapes. The byte strings are the digest oracle.
  const resume = String.raw`{"work_id":"work-1","version":3,"state":"intake","status":"Triaging","opening_steps":["intake","pick_type"]}`
  const handoff = String.raw`{"handoff_id":"handoff-1","work_id":"work-1","contract_version":1,"source_project_id":"source-1","target_project_id":"project-1","source_session_ref":"session-1","bounded_job":"\u003c\u003e\u0026\u2028\u2029MULTIBYTE\n\t\u0001","changes":[],"verification":[],"artifact_refs":[],"blockers":[],"next_action":"act","state":"recorded","recorded_at":"2026-01-01T00:00:00Z"}`.replace("MULTIBYTE", "界")
  const digest = (doc: string) => `sha256:${createHash("sha256").update(doc, "utf8").digest("hex")}`
  const reference = (doc: string) => ({ digest: digest(doc), total_bytes: Buffer.byteLength(doc, "utf8") })
  const canonical = (value: unknown) => JSON.stringify(value).replace(/[<>&\u2028\u2029]/g, (character) => ({
    "<": "\\u003c", ">": "\\u003e", "&": "\\u0026", "\u2028": "\\u2028", "\u2029": "\\u2029",
  })[character]!)
  const verify = (doc: string, ref: ReturnType<typeof reference>) => {
    expect(Buffer.byteLength(doc, "utf8")).toBe(ref.total_bytes)
    expect(digest(doc)).toBe(ref.digest)
  }
  const read = async (tool: "trace" | "browse", operation: string, resultJSON: string) => {
    const name = tool === "trace" ? "concord_work_trace" : "concord_work_browse"
    const envelope = coreEnvelope(name, operation, "ok", { result: null })
    const stdout = JSON.stringify(envelope).replace('"result":null', `"result":${resultJSON}`)
    adapter.configureConcordAdapter({ runner: runnerWithContext({ exitCode: 0, stdout, stderr: "" }) })
    const input = tool === "trace" ? { work_id: "work-1" } : { product_id: "product-1", project_ids: ["project-1"], work_ids: ["work-1"], detail: "full" }
    const exposed = tool === "trace" ? adapter.work_trace : adapter.work_browse
    const response: any = await rawHostResult(exposed.execute(hostCall(operation, input), contextFor()))
    expect(response.outcome, JSON.stringify(response)).toBe("ok")
    return response.result
  }

  const inlineResume = await read("trace", "resume", resume)
  verify(canonical(inlineResume), reference(resume))
  const doc = `{"items":[{"id":"work-1","kind":"task","title":"work","lifecycle":"needed","version":1,"pending_project_handoff":${handoff}}]}`
  const list = await read("browse", "list", doc)
  expect(JSON.stringify(list.items[0].pending_project_handoff)).not.toBe(handoff)
  expect(canonical(list.items[0].pending_project_handoff)).toBe(handoff)
  verify(canonical(list.items[0].pending_project_handoff), reference(handoff))

  // Fragment data is already a piece of the source JSON, not a JSON value to
  // canonicalize again. Split at a character boundary, including multibyte text.
  const split = doc.indexOf("界") + 1
  const parts = [doc.slice(0, split), doc.slice(split)]
  let rebuilt = ""
  for (const part of parts) {
    const complete = rebuilt.length + part.length === doc.length
    const page = { encoding: "json-fragment", ...reference(doc), offset: Buffer.byteLength(rebuilt), data: part, fragment_bytes: Buffer.byteLength(part), document_complete: complete, next_kind: complete ? null : "projection" }
    const received = await read("browse", "list", JSON.stringify(page))
    expect(received.offset).toBe(Buffer.byteLength(rebuilt))
    expect(received.fragment_bytes).toBe(Buffer.byteLength(received.data))
    expect(received.digest).toBe(page.digest)
    expect(received.total_bytes).toBe(page.total_bytes)
    rebuilt += received.data
  }
  expect(rebuilt).toBe(doc)
  verify(rebuilt, reference(doc))
  verify(canonical(JSON.parse(rebuilt).items[0].pending_project_handoff), reference(handoff))
})

test("all context and transport failures produce valid adapter envelopes", async () => {
  const cases: Array<[string, any, any, string, string]> = [
    ["context resolution failure", undefined, { exitCode: 1, stdout: "", stderr: "context resolution failed" }, "transport_failure", "io_failure"],
    ["missing binary", undefined, { code: "ENOENT" }, "transport_failure", "missing_binary"],
    ["spawn failure", undefined, new Error("spawn failed"), "transport_failure", "spawn_failure"],
  ]
  for (const [, , contextFailure, kind, reason] of cases) {
    const runner = { async run() { if (contextFailure instanceof Error) throw contextFailure; if (contextFailure?.code) throw contextFailure; return contextFailure } }
    const result: any = await runProduct(runner)
    assertAdapterEnvelope(result)
    expect(result.error.kind).toBe(kind)
    expect(result.error.adapter_reason).toBe(reason)
    expect(result.error.effect_state).toBe("none")
    expect(result.error.recovery_action.kind).toBe("contact_operator")
  }
})

const recordingRunner = () => {
  const calls: Array<{ argv: string[]; input: string }> = []
  return {
    calls: () => calls,
    async run(argv: string[], input: string) {
      calls.push({ argv, input })
      return { exitCode: 0, stdout: "", stderr: "" }
    },
  }
}
test("a native subagent call preserves ordinary caller grants without an ancestry read", async () => {
  let seen: any
  adapter.configureConcordAdapter({ runner: runnerWithContext((_argv: string[], input: string) => {
    seen = JSON.parse(input)
    return coreEnvelope("concord_product_view", "resolve", "error", {
      error: { kind: "unauthorized", retry_safe: false, effect_state: "none", recovery_action: { kind: "contact_operator" } },
    })
  }) })
  const result: any = await rawHostResult(adapter.product_view.execute(hostCall("resolve", {}), { ...contextFor(), agent: "native-helper" }))
  expect(seen.call_envelope).toMatchObject({ session_ref: "session-1", agent_ref: "native-helper", client_ref: "opencode", directory: "/worktree" })
  expect(result.origin).toBe("core")
  expect(result.error.kind).toBe("unauthorized")
  expect(result.error.effect_state).toBe("none")
  expect(validateGeneratedEnvelope(result), JSON.stringify(result)).toBe(true)
})

test("an unreadable live session directory refuses before core transport", async () => {
  sessionDirectory = async () => { throw new Error("directory unavailable") }
  const runner = recordingRunner()
  adapter.configureConcordAdapter({ runner })
  const result: any = await rawHostResult(adapter.product_view.execute(hostCall("snapshot", {}), contextFor()))
  assertAdapterEnvelope(result)
  expect(result.error.kind).toBe("transport_failure")
  expect(result.error.adapter_reason).toBe("session_directory_unreadable")
  expect(result.error.effect_state).toBe("none")
  expect(runner.calls()).toEqual([])
})

test("a missing session directory callback refuses a concord call closed", async () => {
  const runner = recordingRunner()
  adapter.configureConcordAdapter({ runner })
  const result: any = await rawHostResult(adapter.product_view.execute(hostCall("resolve", { product_id: "product-1" }), { ...contextFor(), sessionDirectory: undefined }))
  assertAdapterEnvelope(result)
  expect(result.error.kind).toBe("transport_failure")
  expect(result.error.adapter_reason).toBe("session_directory_unreadable")
  expect(result.error.effect_state).toBe("none")
  expect(runner.calls()).toEqual([])
})

test("I/O, malformed, timeout, and cancellation outcomes remain schema-valid", async () => {
  const io: any = await runProduct(runnerWithContext({ exitCode: 1, stdout: "", stderr: "broken pipe" }))
  assertAdapterEnvelope(io)
  // A read that fails with an unknown outcome is classified as the transport
  // event it is, reports no effect, and never sends the caller to reconcile
  // a write a read cannot have made.
  expect(io.error.kind).toBe("transport_failure")
  expect(io.error.effect_state).toBe("none")
  expect(io.error.recovery_action.kind).toBe("retry_same_request")

  for (const stdout of ["not-json", "{}\n{}", "{} {}"] as const) {
    const malformed: any = await runProduct(runnerWithContext({ exitCode: 0, stdout, stderr: "" }))
    assertAdapterEnvelope(malformed)
    expect(malformed.error.kind).toBe("malformed_response")
    expect(malformed.error.effect_state).toBe("none")
    expect(malformed.error.recovery_action.kind).toBe("retry_same_request")
  }

  const timeout: any = await runProduct({ async run() { throw Object.assign(new Error("timed out"), { name: "TimeoutError" }) } })
  assertAdapterEnvelope(timeout)
  expect(timeout.error.kind).toBe("timeout")
  expect(timeout.error.effect_state).toBe("none")

  const controller = new AbortController()
  controller.abort()
  const cancelled: any = await runProduct({ async run() { throw Object.assign(new Error("aborted"), { name: "AbortError" }) } }, { controller })
  assertAdapterEnvelope(cancelled)
  expect(cancelled.error.kind).toBe("cancelled")
  expect(cancelled.error.effect_state).toBe("none")
})

const runTransition = (runner: any) => {
  adapter.configureConcordAdapter({ runner })
  return rawHostResult(mutationCall(hostCall("lifecycle", { work_id: "work-1", expected_version: 2, target: "completed", reason: "done", idempotency_key: "idem-1" }), contextFor()))
}

const runWorkflowAction = (runner: any, input: Record<string, unknown>) => {
  adapter.configureConcordAdapter({ runner })
  return rawHostResult(mutationCall(hostCall("workflow_action", input), contextFor()))
}
test("host publication round-trips legislative subjects unchanged", async () => {
  const input = {
    work_id: "work-1", expected_version: 2, action_id: "approve_contract", idempotency_key: "idem-subjects-1",
    fields: { legislative_subjects: ["spec:one", "decision:one"] },
  }
  let sentInput: unknown
  const success = coreEnvelope("concord_work_transition", "workflow_action", "ok", { result: { changed_refs: [], next_valid_intents: [] }, changed_refs: [], next_valid_intents: [] })
  adapter.configureConcordAdapter({ runner: runnerWithContext((_argv: string[], raw: string) => {
    sentInput = JSON.parse(raw).input
    return success
  }) })
  const result: any = await rawHostResult(mutationCall(hostCall("workflow_action", input), contextFor()))
  expect(result.outcome).toBe("ok")
  expect(sentInput).toEqual(input)
})

test("confirm_premise refusals come from the core, not the adapter", async () => {
  // The core owns step admission and its refusal.
  const artifactRefusal = coreEnvelope("concord_work_transition", "workflow_action", "error", {
    error: { kind: "missing_evidence", retry_safe: false, recovery_action: { kind: "provide_evidence" }, effect_state: "none", message: "premise confirmation needs a recorded premise" },
  })
  const first = runnerWithContext(artifactRefusal)
  const result: any = await runWorkflowAction(first,
    { work_id: "work-1", expected_version: 2, action_id: "confirm_premise", idempotency_key: "idem-gate" })
  expect(first.calls()).toBe(2)
  expect(result.outcome).toBe("error")
  expect(result.origin).toBe("core")
  expect(result.error.message).toContain("recorded premise")

})

const coreEnvelope = <T extends Record<string, unknown>>(tool: string, operation: string, outcome: string, fields: T) => ({
  schema_version: "1.0", manifest_digest: manifestDigest, origin: "core", tool, operation, outcome, next_cursor: null, omissions: [], warnings: [], ...fields,
})

for (const tampered of [false, true]) {
  test(`host mutation privately reconstructs projected pins; tampered=${tampered}`, async () => {
    const fixture = mutationProjectionFixture()
    if (tampered) fixture.pages[1].result.offset++
    let reads = 0
    let writes = 0
    adapter.configureConcordAdapter({ runner: { async run(argv, input) {
      if (argv[1] === "project-resolve") return { exitCode: 0, stdout: JSON.stringify(contextResponse()), stderr: "" }
      const request = JSON.parse(input)
      if (request.operation === "workflow_action") {
        writes++
        return { exitCode: 0, stdout: JSON.stringify(coreEnvelope(request.tool, request.operation, "ok", fixture.envelope)), stderr: "" }
      }
      expect([request.tool, request.operation]).toEqual(["concord_work_trace", "mutation_result"])
      expect(request.input).toEqual({ ...fixture.pointer, page: { cursor: reads === 0 ? null : String(reads), limit: 1 } })
      const page = fixture.pages[reads++]
      return { exitCode: 0, stdout: JSON.stringify(coreEnvelope(request.tool, request.operation, "ok", page)), stderr: "" }
    } } })
    const raw = await mutationCall(hostCall("workflow_action", { work_id: "work-projection-0", action_id: "start_execution", expected_version: 2, idempotency_key: "projection-key" }), contextFor())
    const output = raw.content
    const result = JSON.parse(output.split("\n")[0])
    expect(result.outcome).toBe("ok")
    expect(result.result).toEqual(fixture.envelope.result)
    expect(result.changed_refs).toEqual(fixture.envelope.changed_refs)
    expect(result.next_valid_intents).toEqual([])
    expect(Buffer.byteLength(output)).toBeLessThan(maxEnvelopeBytes)
    expect(result.result.work_pins).toBeUndefined()
    expect(writes).toBe(1)
    if (tampered) {
      expect(reads).toBe(2)
      expect(result.warnings.some((notice: any) => notice.kind === "mutation_result_unavailable")).toBe(true)
    } else {
      expect(reads).toBe(fixture.pages.length)
    }
  })
}

for (const capacity of ["room", "warnings-full", "bytes-full"] as const) {
  test(`mutation-result read failure keeps the receipt and uses only fitting warnings: ${capacity}`, async () => {
    const fixture = mutationProjectionFixture()
    fixture.pages[0].result.offset++
    const core = {
      ...coreEnvelope("concord_work_transition", "workflow_action", "ok", {
        ...fixture.envelope,
        warnings: [...fixture.envelope.warnings, ...(capacity === "warnings-full" ? Array.from({ length: 15 }, () => ({ kind: "core_note" })) : [])],
      }),
    }
    if (capacity === "bytes-full") {
      const padding = { kind: "padding", details: { message: "" } }
      ;(core.warnings as Array<{ kind: string; details?: { message: string } }>).push(padding)
      const remaining = maxEnvelopeBytes - Buffer.byteLength(JSON.stringify(core)) - 1
      padding.details.message = "x".repeat(remaining)
      expect(maxEnvelopeBytes - Buffer.byteLength(JSON.stringify(core))).toBeLessThan(40)
    }
    expect(validateGeneratedEnvelope(core), envelopeFailurePath(core) ?? "valid receipt").toBe(true)
    let writes = 0
    let reads = 0
    adapter.configureConcordAdapter({ runner: { async run(argv, input) {
      if (argv[1] === "project-resolve") return { exitCode: 0, stdout: JSON.stringify(contextResponse()), stderr: "" }
      const request = JSON.parse(input)
      if (request.operation === "workflow_action") {
        writes++
        return { exitCode: 0, stdout: JSON.stringify(core), stderr: "" }
      }
      expect([request.tool, request.operation]).toEqual(["concord_work_trace", "mutation_result"])
      reads++
      return { exitCode: 0, stdout: JSON.stringify(coreEnvelope(request.tool, request.operation, "ok", fixture.pages[0])), stderr: "" }
    } } })
    const raw = await mutationCall(hostCall("workflow_action", { work_id: "work-projection-0", action_id: "start_execution", expected_version: 2, idempotency_key: "projection-key" }), contextFor())
    const output = raw.content
    const result = JSON.parse(output)
    expect(writes).toBe(1)
    expect(reads).toBe(1)
    expect(result.result).toEqual(core.result)
    expect(result.changed_refs).toEqual(core.changed_refs)
    expect(result.next_valid_intents).toEqual([])
    expect(validateGeneratedEnvelope(result)).toBe(true)
    expect(Buffer.byteLength(output)).toBeLessThanOrEqual(maxEnvelopeBytes)
    if (capacity === "room") expect(result.warnings).toMatchObject([...fixture.envelope.warnings, { kind: "mutation_result_unavailable", source_id: "adapter" }])
    else expect(result).toEqual(core)
    expect(Reflect.get(adapter, "takeWorkNotices")).toBeUndefined()
  })
}

for (const blockedVerb of ["project-resolve", "invoke"] as const) {
    test(`mutation cancellation during ${blockedVerb} preserves its effect boundary`, async () => {
      const controller = new AbortController()
      const calls: string[] = []
      const signals: AbortSignal[] = []
      let abortedAt: number | null = null
      adapter.configureConcordAdapter({ runner: { async run(argv, input, signal) {
        calls.push(argv[1])
        signals.push(signal)
        if (signal.aborted) throw signal.reason
        if (argv[1] === "invoke") expect(JSON.parse(input).input.requested_budget_seconds).toBe(1)
        if (argv[1] !== blockedVerb) return { exitCode: 0, stdout: JSON.stringify(contextResponse(false)), stderr: "" }
        return await new Promise<{ exitCode: number; stdout: string; stderr: string }>((resolve, reject) => {
          const abort = () => {
            abortedAt = performance.now()
            clearTimeout(timer)
            reject(signal.reason)
          }
          const timer = setTimeout(() => {
            signal.removeEventListener("abort", abort)
            resolve({ exitCode: 0, stdout: "{}", stderr: "" })
          }, 2_000)
          signal.addEventListener("abort", abort, { once: true })
          controller.abort()
        })
      } } })
      const started = performance.now()
      try {
        const result: any = await rawHostResult(mutationCall(hostCall("lifecycle", {
          work_id: "work-1", expected_version: 2, target: "in_progress", reason: "Start work",
          idempotency_key: "recover-interruption", requested_budget_seconds: 1,
        }), contextFor(controller)))
        assertAdapterEnvelope(result)
        expect(result.outcome).toBe("error")
        // An uncertain mutation attempts readback with the same cancelled
        // signal; it cannot start another invocation.
        expect(calls).toEqual(blockedVerb === "project-resolve" ? ["project-resolve"] : ["project-resolve", "invoke", "project-resolve"])
        if (blockedVerb === "project-resolve") {
          expect(result.error.kind, JSON.stringify(result)).toBe("cancelled")
          expect(result.error.adapter_reason).toBe("cancelled_no_effect")
          expect(result.error.effect_state).toBe("none")
          expect(result.error.retry_safe).toBe(true)
          expect(result.error.recovery_action.kind).toBe("retry_same_request")
        } else {
          expect(result.error.kind).toBe("operation_conflict")
          expect(result.error.adapter_reason).toBe("unknown_effect")
          expect(result.error.effect_state).toBe("possible")
          expect(result.error.retry_safe).toBe(false)
          expect(result.error.recovery_action.kind).toBe("reconcile_operation")
        }
        expect(abortedAt).not.toBeNull()
        expect(abortedAt! - started).toBeLessThan(1_600)
        expect(new Set(signals).size).toBe(1)
        expect(signals[0]).toBe(controller.signal)
        expect(signals[0].reason.name).toBe("AbortError")
      } finally {
        adapter.configureConcordAdapter({ reset: true })
      }
    })
}

    test("mutation cancellation during live directory resolution preserves its cause", async () => {
      const controller = new AbortController()
      const signals: AbortSignal[] = []
      const calls: string[] = []
      let abortedAt: number | null = null
      sessionDirectory = async () => {
          const signal = controller.signal
          signals.push(signal)
          signal.throwIfAborted()
          return await new Promise<string>((resolve, reject) => {
            const abort = () => { abortedAt = performance.now(); clearTimeout(timer); reject(signal.reason) }
            const timer = setTimeout(() => {
              signal.removeEventListener("abort", abort)
              resolve("/worktree")
            }, 2_000)
            signal.addEventListener("abort", abort, { once: true })
            controller.abort()
          })
      }
      adapter.configureConcordAdapter({ runner: { async run(argv) {
        calls.push(argv[1])
        throw new Error("interrupted host context must stop before core transport")
      } } })
      const started = performance.now()
      try {
        const result: any = await rawHostResult(mutationCall(hostCall("lifecycle", {
          work_id: "work-1", expected_version: 2, target: "in_progress", reason: "Start work",
          idempotency_key: "recover-context-read", requested_budget_seconds: 1,
        }), contextFor(controller)))
        assertAdapterEnvelope(result)
        expect(result.error.kind, JSON.stringify(result)).toBe("cancelled")
        expect(result.error.effect_state).toBe("none")
        expect(result.error.recovery_action.kind).toBe("retry_same_request")
        expect(calls).toEqual([])
        expect(new Set(signals).size).toBe(1)
        expect(signals[0]).toBe(controller.signal)
        expect(abortedAt).not.toBeNull()
        expect(abortedAt! - started).toBeLessThan(1_600)
      } finally {
        adapter.configureConcordAdapter({ reset: true })
      }
    })

test("mutation cancellation kills the default runner's context child", async () => {
  const root = await mkdtemp(join(tmpdir(), "concord-context-deadline-"))
  const binary = join(root, "synthetic-core")
  await Bun.write(binary, "#!/usr/bin/env bun\nawait new Promise(resolve => setTimeout(resolve, 2_000))\n")
  await chmod(binary, 0o700)
  configureCoreBinary(binary)
  adapter.configureConcordAdapter({ reset: true })
  const controller = new AbortController()
  const timer = setTimeout(() => controller.abort(), 100)
  const started = performance.now()
  try {
    const result: any = await rawHostResult(mutationCall(hostCall("lifecycle", {
      work_id: "work-1", expected_version: 2, target: "in_progress", reason: "Start work",
      idempotency_key: "recover-default-runner", requested_budget_seconds: 1,
    }), contextFor(controller)))
    assertAdapterEnvelope(result)
    expect(result.error.kind, JSON.stringify(result)).toBe("cancelled")
    expect(result.error.effect_state).toBe("none")
    expect(result.error.recovery_action.kind).toBe("retry_same_request")
    expect(performance.now() - started).toBeLessThan(1_600)
  } finally {
    clearTimeout(timer)
    configureCoreBinary("concord")
    adapter.configureConcordAdapter({ reset: true })
    await rm(root, { recursive: true, force: true })
  }
})

test("overlap resolution passes the generated adapter boundary", async () => {
  const success = coreEnvelope("concord_work_relate", "resolve_overlap", "ok", {
    result: { changed_refs: [], next_valid_intents: [] },
    changed_refs: [],
    next_valid_intents: [],
  })
  expect(validateGeneratedEnvelope(success)).toBe(true)
  adapter.configureConcordAdapter({ runner: runnerWithContext(success) })
  const resolved: any = await rawHostResult(mutationCall(hostCall("resolve_overlap", {
    from_work_id: "work-1", to_work_id: "work-2",
    from_expected_version: 2, to_expected_version: 2,
    from_contract_version: 1, to_contract_version: 1,
    resolution_kind: "depends_on", reason: "The second item lands after the first.",
    idempotency_key: "resolve-overlap-1",
  }), contextFor()))
  expect(resolved.outcome).toBe("ok")

})

test("generated and adapter validators reject unknown top-level fields for every outcome", async () => {
  const variants: Array<[string, any, any, any]> = [
    ["ok", coreEnvelope("concord_product_view", "resolve", "ok", { items: [{}] }), adapter.product_view, hostCall("resolve", {})],
    ["error", coreEnvelope("concord_work_transition", "lifecycle", "error", { error: { kind: "invalid_input", retry_safe: false, recovery_action: { kind: "reread_entities" }, effect_state: "none" } }), mutationEntry("lifecycle"), {}],
  ]
  for (const [name, original, tool, args] of variants) {
    const unknown = { ...original, unknown_top_level: true }
    expect(validateGeneratedEnvelope(original), `${name} baseline`).toBe(true)
    expect(validateGeneratedEnvelope(unknown), `${name} unknown`).toBe(false)
    adapter.configureConcordAdapter({ runner: runnerWithContext(unknown) })
    const result: any = await rawHostResult(tool.execute(args, contextFor()))
    assertAdapterEnvelope(result)
    expect(result.error.kind).toBe(name === "ok" ? "malformed_response" : "operation_conflict")
    expect(result.error.adapter_reason).toBe(name === "ok" ? "malformed_core_response" : "unknown_effect")
  }
})

test("a mutation error preserves committed refs through the adapter boundary", async () => {
  const response = coreEnvelope("concord_work_transition", "lifecycle", "error", {
    changed_refs: [{ entity_kind: "work_item", id: "work-2", version: "5" }],
    error: { kind: "budget_refused", retry_safe: false, recovery_action: { kind: "adjust_budget" }, effect_state: "possible", supported_budget_seconds: 300 },
  })
  expect(validateGeneratedEnvelope(response)).toBe(true)
  adapter.configureConcordAdapter({ runner: runnerWithContext(response) })
  const result: any = await rawHostResult(mutationCall(hostCall("lifecycle", {
    work_id: "work-2", expected_version: 4, target: "completed", reason: "done", idempotency_key: "mutation-refs-1",
  }), contextFor()))
  expect(validateGeneratedEnvelope(result)).toBe(true)
  expect(result.outcome).toBe("error")
  expect(result.changed_refs).toEqual([{ entity_kind: "work_item", id: "work-2", version: "5" }])
})

test("fake seams exercise context resolution and malformed-response handling", async () => {
  const calls: string[][] = []
  adapter.configureConcordAdapter({
    runner: { async run(argv: string[], _input: string, _signal: AbortSignal) { calls.push(argv); return calls.length === 1 ? { exitCode: 0, stdout: JSON.stringify(contextResponse()), stderr: "" } : { exitCode: 0, stdout: "not-json", stderr: "diagnostic" } } },
  })
  const context = contextFor()
  const result: any = await rawHostResult(adapter.product_view.execute(hostCall("resolve", {}), context))
  expect(calls).toEqual([["concord", "project-resolve"], ["concord", "invoke"]])
  expect(result.outcome).toBe("error")
  expect(result.error.kind).toBe("malformed_response")
  expect(result.error.adapter_reason).toBe("malformed_core_response")
  expect(validateGeneratedEnvelope(result), JSON.stringify(result)).toBe(true)
})

test("child stdout keeps a bounded diagnostic tail", async () => {
  const source = [
    JSON.stringify({ type: "step_start", timestamp: 1, sessionID: "session-tail" }),
    ...Array.from({ length: 20_000 }, () => "host filler"),
    JSON.stringify({ type: "text", timestamp: 2, sessionID: "session-tail", part: { type: "text", text: "tail" } }),
    JSON.stringify({ type: "step_finish", timestamp: 3, sessionID: "session-tail", part: { type: "step-finish", reason: "stop" } }),
  ].join("\n")
  expect(Buffer.byteLength(source)).toBeGreaterThan(65_536)
  const encoder = new TextEncoder()
  const stream = new ReadableStream<Uint8Array>({
    start(controller) {
      for (let offset = 0; offset < source.length; offset += 1_024) controller.enqueue(encoder.encode(source.slice(offset, offset + 1_024)))
      controller.close()
    },
  })
  const captured = await adapter.readChildStdout(stream)
  expect(Buffer.byteLength(captured.stdout)).toBeLessThanOrEqual(65_536)
  expect(captured.stdout).toBe(source.slice(-65_536))
  expect(captured.stdout).toContain('"reason":"stop"')
})

// The core path is the stamped installation constant, never a PATH
// lookup. The transport must contain no ambient `concord` resolution, and an
// unstamped adapter copy must refuse with missing_binary instead of spawning.
test("core_binary_is_the_stamped_release_constant", async () => {
  expect(source).toContain('runner.run([concordBinaryPath(), "invoke"]')
  expect(source).toContain('runner.run([concordBinaryPath(), "project-resolve"]')
  expect(source).not.toContain('CONCORD_BIN ?? "concord"')
  expect(source).not.toContain('"concord", "invoke"')

  configureCoreBinary(null)
  const envelope: any = await rawHostResult(adapter.product_view.execute(hostCall("resolve", {}), contextFor()))
  expect(envelope.error.kind).toBe("transport_failure")
  expect(envelope.error.adapter_reason).toBe("missing_binary")
  expect(envelope.error.message).toContain("not bound to a release")
  configureCoreBinary("concord")
})

test("portable continuation posture leaves host protocol names to the host surface", () => {
  for (const hostTerm of [
    "Concord",
    "concord_work_transition",
    "workflow_action",
    "action_id",
    "fields.review",
    "contact_operator",
    "host",
    "native",
  ]) {
    expect(continuationSource).not.toContain(hostTerm)
  }
  expect(continuationSource).toContain("Do not end a turn to report progress.")
  expect(continuationSource).toContain("A wait is not a stop.")
  expect(primaryConductSource).toContain("Do not ask for permission to continue work already agreed")
  expect(continuationSource).not.toContain("Do not ask for general permission to continue")
  expect(continuationSource.match(/When you stop,/g)?.length).toBe(1)
  expect(continuationSource).toContain("Context size alone does not justify a stop, handoff, or restart.")
  expect(continuationSource).toContain("through commits, checkpoints, reports, and logs")
  expect(primaryConductSource.replace(/\s+/g, " ")).toContain("read the work's durable records and relevant ticket events")
  expect(primaryConductSource.replace(/\s+/g, " ")).toContain("A blocking operator question is a stop. For a question asked in Linear the stop is durable:")
  expect(primaryConductSource).toContain("Reuse an approval when the task, scope, and consequence are unchanged.")
  expect(primaryConductSource.replace(/\s+/g, " ")).toContain("Load `concord-pr-writing` when writing a pull request body or completion report.")
  expect(continuationSource).not.toContain("assignment comment")
  expect(continuationSource).not.toContain("receipt")
  expect(continuationSource).toContain("A summary does not replace durable records or carry authority")
  expect(primaryConductSource).toContain("When a standing rule or approved plan already settles a case, apply it.")
  expect(primaryConductSource).toContain("the decision and its evidence in the existing work record")
  expect(primaryConductSource.replace(/\s+/g, " ")).toContain("Changing the operator's approval boundary always requires approval of its exact wording.")
  expect(primaryConductSource).not.toContain("unsettled case")
  expect(primaryConductSource).toContain("does not waive an approval, safety rule, scope limit, or mandatory")
  expect(primaryConductSource).toContain("Obtain operator approval for the six classes")
  expect(primaryConductSource).toContain("Every operator approval question names the applicable class above or the existing")
  expect(primaryConductSource).toContain("operator-only reservation, and the concrete consequence that requires it.")
  expect(primaryConductSource).toContain("reservations include decisions accepted law expressly leaves to")
  expect(primaryConductSource).toContain("Without an applicable class or operator-only reservation, decide within your scope")
  expect(primaryConductSource).toContain("and record the reason instead of asking for discretionary approval.")
  expect(primaryConductSource).toContain("Send reserved questions to the Master that assigned the item")
  expect(primaryConductSource).toContain("A Master cannot approve for the operator.")
  expect(primaryConductSource).toContain("Never risk irreversible customer-data loss without informed operator approval.")
  expect(primaryConductSource).toContain("follow admitted recovery routes, never bypass a gate.")
  expect(handoffWritingSource).toContain("Keep standing rules in the files that own")
  expect(handoffWritingSource).toContain("link those files instead of repeating their rules in the assignment")
  expect(handoffWritingSource).toContain("scope and stop conditions in the assignment")
  const handoffWritingText = handoffWritingSource.replace(/\s+/g, " ")
  const recordsText = recordsSource.replace(/\s+/g, " ")
  expect(handoffWritingText).toContain("`records.md` for the delegation brief and its placement")
  expect(recordsText).toContain("The assigning agent names the delegated agent's role and gives the complete task-specific brief")
  expect(recordsText).toContain("complete task-specific brief in the spawning message, never Linear")
  expect(recordsSource).not.toContain("carries only the agent's role")
  expect(handoffWritingSource).not.toContain("carries only the agent's role")
  const primaryConductText = primaryConductSource.replace(/\s+/g, " ")
  expect(primaryConductText).toContain("Every Linear issue you create or rewrite and every work item you capture states")
  expect(primaryConductText).toContain("the problem with observed evidence")
  expect(primaryConductText).toContain("who or what it affects")
  expect(primaryConductText).toContain("checkable end state before any plan")
  expect(primaryConductText).toContain("Ordinary issue progress comments are rare: start, blocker and done only.")
  expect(recordsSource).toContain("List every law change in the pull request and completion report")
  expect(primaryConductSource).toContain("Linear is for people. Concord and git hold agent state.")
  expect(primaryConductSource).toContain("visible prose to about 600 characters at most")
  expect(primaryConductSource).toContain("exact approval evidence")
  expect(primaryConductSource).not.toContain("operator answers word-for-word in Linear")
  expect(primaryConductSource).toContain("has no few-line cap")
  expect(primaryConductSource).toContain("applies to new records; do not rewrite existing comments")
  expect(primaryConductSource.replace(/\s+/g, " ")).toContain("For Linear question comments, keep the question, recommendation, options and consequences visible and concise outside collapsed detail")
  expect(primaryConductSource.replace(/\s+/g, " ")).toContain("question, recommendation, options and consequences visible and concise outside collapsed detail")
  const sharedRules = [
    /Name each thing specifically/g,
    /one name throughout/g,
    /Use a pronoun only for a noun named earlier in the same sentence/g,
    /Name the actor/g,
    /who did what to what/g,
  ]
  expect(sharedRules.map(rule => (voiceSource.match(rule) ?? []).length)).toEqual([1, 1, 1, 1, 1])
  expect(sharedRules.map(rule => (`${voiceSource} ${recordsSource}`.match(rule) ?? []).length)).toEqual([1, 1, 1, 1, 1])
})

test("tools forward the coordinator's reviewed step without launch authorization", async () => {
  const review = { step_id: "review", note: "Review completed.", reviewer: "reviewer:one", result: "pass", commit: "a".repeat(40), link: "review:one" }
  let input: any
  const runner = runnerWithContext((_argv: string[], body: string) => {
    input = JSON.parse(body)
    return coreEnvelope("concord_work_transition", "workflow_action", "ok", {
      result: { changed_refs: [], next_valid_intents: [] }, changed_refs: [], next_valid_intents: [],
    })
  })
  adapter.configureConcordAdapter({ runner })
  const result: any = await rawHostResult(mutationCall(hostCall("workflow_action", {
    work_id: "work-1", expected_version: 3, action_id: "record_review", idempotency_key: "record-native-review", fields: review,
  }), contextFor()))
  expect(result.outcome, JSON.stringify(result)).toBe("ok")
  expect(input.input.fields).toEqual(review)
  expect(input.input.action_id).toBe("record_review")
  expect(runner.calls()).toBe(2)
  expect(result.warnings).toEqual([])
  expect(validateGeneratedEnvelope(result), JSON.stringify(result)).toBe(true)
})

// The shared test-name prefix allows filtering the mutation tuple tests together.

const expectTuple = (envelope: any, tuple: { kind: string; reason: string; effect: string; recovery: string; retrySafe: boolean }, label = "") => {
  expect(envelope.error.kind, label).toBe(tuple.kind)
  expect(envelope.error.adapter_reason, label).toBe(tuple.reason)
  expect(envelope.error.effect_state, label).toBe(tuple.effect)
  expect(envelope.error.recovery_action.kind, label).toBe(tuple.recovery)
  expect(envelope.error.retry_safe, label).toBe(tuple.retrySafe)
  expect(validateGeneratedEnvelope(envelope), `${label}: ${envelopeFailurePath(envelope)} ${JSON.stringify(envelope)}`).toBe(true)
}
const M = { kind: "operation_conflict", reason: "unknown_effect", effect: "possible", recovery: "reconcile_operation", retrySafe: false }

test("CON-913 row 6: a malformed mutation answer takes the whole conflict tuple", async () => {
  const lifecycle: any = await runTransition(runnerWithContext({ exitCode: 0, stdout: "not-json", stderr: "" }))
  expectTuple(lifecycle, M, "row 6 lifecycle")
})

test("CON-913 rows 13/14: an oversized mutation result takes the whole classifier tuple and reconciles", async () => {
  const oversized = coreEnvelope("concord_work_transition", "lifecycle", "ok", {
    result: { changed_refs: [], next_valid_intents: [] }, changed_refs: [], next_valid_intents: [],
    warnings: [{ kind: "diagnostic", details: { message: "x".repeat(52_000) } }],
  })
  expect(validateGeneratedEnvelope(oversized)).toBe(true)
  const readback = coreEnvelope("concord_work_browse", "list", "ok", { result: { items: [] } })
  let calls = 0
  const result: any = await runTransition({ async run() {
    calls++
    if (calls === 1 || calls === 3) return { exitCode: 0, stdout: JSON.stringify(contextResponse()), stderr: "" }
    return { exitCode: 0, stdout: JSON.stringify(calls === 2 ? oversized : readback), stderr: "" }
  } })
  expectTuple(result, M, "rows 13/14")
  expect(calls).toBe(4)
  expect(result.error.details.reconciled).toEqual({ found: false, lifecycle: null, version: null })
})

// Contract-defect propagation (R1.7): a real typed defect — the exact object
// a forged factory key throws — is injected into a configured seam, and the
// same object must escape execute, never serialized, never relabeled. The
// Host session reads wrap foreign errors; the configured core runner carries
// the adapter's typed defects directly.
const contractDefect = (): Error => {
  try {
    adapter.adapterError("concord_work_browse", "list", "request-concord-913", "no_such_key" as never, "forged through a cast")
  } catch (error) {
    return error as Error
  }
  throw new Error("the factory accepted a forged key")
}

test("CON-913 defect propagation: a defect thrown by the reconcile readback runner escapes unserialized", async () => {
  const defect = contractDefect()
  const committed = coreEnvelope("concord_work_transition", "lifecycle", "ok", {
    result: { changed_refs: [], next_valid_intents: [] }, changed_refs: [], next_valid_intents: [], work_id: "work-1", unexpected_field: true,
  })
  let calls = 0
  adapter.configureConcordAdapter({ runner: { async run() {
    calls++
    if (calls === 1 || calls === 3) return { exitCode: 0, stdout: JSON.stringify(contextResponse()), stderr: "" }
    if (calls === 2) return { exitCode: 0, stdout: JSON.stringify(committed), stderr: "" }
    throw defect
  } } })
  let caught: unknown = null
  try {
    await rawHostResult(mutationCall(hostCall("lifecycle", { work_id: "work-1", expected_version: 2, target: "completed", reason: "done", idempotency_key: "defect-readback-913" }), contextFor()))
  } catch (error) {
    caught = error
  }
  expect(caught).toBe(defect)
})

test("CON-913 defect propagation: a defect thrown by a mutation invoke escapes unserialized", async () => {
  const defect = contractDefect()
  adapter.configureConcordAdapter({
    runner: { async run(argv: string[]) {
      if (argv[1] === "invoke") throw defect
      if (argv[1] === "project-resolve") return { exitCode: 0, stdout: JSON.stringify(contextResponse()), stderr: "" }
      throw new Error("unexpected CLI invocation: " + argv.join(" "))
    } },
  })
  let caught: unknown = null
  try {
    await rawHostResult(mutationCall(hostCall("lifecycle", { work_id: "work-1", expected_version: 2, target: "completed", reason: "done", idempotency_key: "defect-invoke-913" }), contextFor()))
  } catch (error) {
    caught = error
  }
  expect(caught).toBe(defect)
})
