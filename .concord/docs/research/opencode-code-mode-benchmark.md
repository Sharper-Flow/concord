# OpenCode Code Mode: read-only discovery benchmark

## Conclusion

Retain Concord's direct production tool registration. In this small scripted
comparison, Code Mode reduced the first tool-bearing request body, but increased
the total request-body bytes and added a request. Both paths delivered the
requested synthetic result in every run. The experiment does not establish a
latency, token, billing, or cache advantage for either path.

## Question and setup

Does discovering a read-only Concord tool through Code Mode reduce the cost of
one product lookup compared with direct tool registration? The comparison used
OpenCode 2.4.1 in three paired fresh standalone runs, in a fixed order. Each run
used isolated network and PID namespaces, a loopback scripted
OpenAI-compatible endpoint, and synthetic MCP values. The endpoint scripted
the tool calls and answer; it was not a live model making independent choices.

The MCP fixture exposed four exact read input schemas produced by
[`registeredInputSchema`](../../../adapter/opencode/concord.ts#L307-L343):
`concord_product_view`, `concord_work_browse`, `concord_work_trace`, and
`concord_domain`. These are schema source names from the
[adapter exports](../../../adapter/opencode/concord.ts#L808-L812), not
provider-wire names. The fixture stripped `concord_` from each name;
OpenCode exposed the direct tools with the `qualification_` prefix.
The fixture served synthetic results, not a Concord store. MCP defines
[`tools/list` and `tools/call`](https://modelcontextprotocol.io/docs/concepts/tools)
for discovery and invocation.

For direct exposure, the fixture server used `mcp.servers.<id>.codemode: false`
and the scripted response called the product lookup immediately. For Code
Mode, `codemode: true` exposed discovery through execution: the script called
`search('product_view')` and, after discovery confirmed the expected fixed
path, invoked that path. OpenCode's
[MCP configuration documentation](https://opencode.ai/docs/mcp-servers/)
describes the server setting. Each path made a valid lookup and delivered the
synthetic result in 3 of 3 runs.

This replays the real registered **schemas**, not the production plugin
transport or a real model. The production adapter registers its tools directly
with `options: { codemode: false }` and uses
`registeredInputSchema` ([adapter](../../../adapter/opencode/concord.ts#L17-L30));
its host invocation and response handling are separate from the MCP fixture
([adapter](../../../adapter/opencode/concord.ts#L644-L664)). The replay
therefore measures OpenCode's MCP exposure paths, not a production-plugin
Code Mode switch. The fixture and raw run logs are not retained in this
repository, so the numbers below cannot be independently recalculated from
this document alone.

## Observations

| Measure | Direct | Code Mode |
| --- | ---: | ---: |
| First tool-bearing request body | 40,406 bytes | 31,122 bytes |
| All request bodies | 83,350 bytes | 98,392 bytes |
| Task-only request bodies | 81,210 bytes | 96,252 bytes |
| All requests | 3 | 4 |
| Local wall-time median | 1.618 s | 1.634 s |
| Local wall-time range | 1.560–1.622 s | 1.447–1.664 s |

Code Mode's first tool-bearing request was about 23% smaller; its total
request bodies were about 18% larger. Each total includes an identical
2,140-byte auxiliary request; task-only totals exclude that request. The
measure is HTTP request-body bytes sent to the scripted endpoint, not input
tokens, provider charges, response bytes, or cache usage.

The three fixed-order pairs and local scripted endpoint are insufficient to
claim a speed difference or generalize to live providers, other workloads,
larger tool catalogs, or multi-call sessions. A live-model evaluation would
also need to measure tool selection and recovery, actual token usage and
provider cache behavior.
