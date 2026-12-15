# Repository validators

The scripts in this directory are dependency-free checks for Markdown links,
public-content boundaries, and tracked JSON. CI runs them before Go checks.

`check-commit-title.py` guards the subject line that reaches `main`. The
repository squashes with `squash_merge_commit_title=PR_TITLE`, so a
pull-request title becomes a commit subject verbatim and `release.py` derives
the next version from it. The checker imports `release.py`'s Conventional
Commit grammar rather than restating it, so what CI accepts and what the
release reads cannot drift, and closes the type vocabulary that `release.py`
deliberately leaves open. `.github/workflows/pr-title.yml` runs it.

`check-reachability.py` implements CD-0249: it runs a version-pinned
`deadcode` over `./cmd/...`, subtracts `.concord/docs/reachability-exceptions.v1.json`,
and fails on any remainder or on a declaration that has become reachable. Its
declared states share one vocabulary with the issue-state snapshot through
`coverage_state.py`, which is a single
definition rather than two copies kept equal by a test.

`install.py` is the standard-library-only Concord release installer. It verifies
published checksums before changing managed data, adapter, launcher, or
OpenCode skill-path files. It journals phase boundaries and recovers interrupted
install, upgrade, and uninstall operations. It also verifies or initializes the
user Secret Service after artifact verification and before activation. `status` triggers recovery
without changing the requested installation state. `test-release.py` and
`test-installer.py` exercise release and installation behavior entirely in
temporary repositories/roots.

`generate-agent-profiles.py` enforces per-agent standing-byte budgets; `--report-load` prints the breakdown.

`measure-standing-load.py` captures the initial model request for each Concord
agent through a loopback provider. It writes request bodies and reports under
the selected output directory; these can contain private instructions and
should not be committed. Bubblewrap isolates the run from external networks
and mounts the filesystem read-only except for the output directory and an
ephemeral overlay over the host cache. The overlay reads cached plugins without
copying the cache or persisting cache writes. Remote
MCP servers are unreachable in that network namespace, so their tool
definitions are not measured. Plugin failures caused by the read-only mount
also limit the result. The sandbox does not isolate all filesystem sockets or
host processes exposed through `/proc`; do not treat it as a complete security
boundary against untrusted plugins.

`--candidate-checkout DIR` overlays candidate skills, instructions, adapter,
and installed agent counterparts. This mapping follows the release workflow's
packing step and must change with that step. `--reanalyze DIR` remeasures
retained request bodies without running OpenCode. Token counts need the
`tiktoken` package and an existing, hash-checked `o200k_base` cache named by
`TIKTOKEN_CACHE_DIR` outside `/tmp`, which the sandbox masks; missing or invalid
cache errors are reported. Each request's wire accounting locates every measured
part in the body as sent and reports the remaining body bytes; a capture whose
parts do not reconcile with its body is not counted as captured.
Each capture also reads configuration documents through a private OpenCode
server inside the sandbox. The report separates agent and default model
declarations from the unknown effective runtime route.
System blocks are split at observed OpenCode markers; section byte totals
reconstruct each block. Owner labels use source-path roots, not proof that
OpenCode loaded a particular file. Section tokens are counted separately.
Each agent runs in its own PID namespace, and interruption stops its sandbox.
Each agent's data, state, temporary and runtime directories are sandbox tmpfs;
only OpenCode's log directory persists under the output. Capture also hides the
host OpenCode data directory, `~/.local/share/opencode`, behind an empty tmpfs,
because plugins read credential stores there by absolute path. Only its
top-level entries that hold a path the run needs are mounted back read-only,
and capture refuses a run path that is that directory itself.

`--live` makes real provider calls with the configured models. It requires
`--candidate-checkout`, mounts the host OpenCode credential files read-only and
keeps the host data directory visible. It also requires `--meter-file RELPATH`:
an independently configured provider meter must write JSONL at that path under
each agent's redirected data home. The first line must be an object with string
`agent`, `providerID`, and `modelID` fields and nonnegative integer
`tokens.input`, `cache.read`, and `cache.write` fields. The first line must describe the measured
agent's first request; missing or empty files are errors. No meter is supplied
by this script.

`--strip-env-prefix PREFIX` is repeatable and defaults to no prefixes. Supply
the prefixes used by local session integrations to prevent workers and plugins
from inheriting an operator's live session identity. The script always removes
OpenCode server connection variables. `--live-writable DIR`, repeatable and
live-only, binds an existing absolute directory read-write for plugin state.
After resolving symlinks it refuses a directory that contains or lies inside the
checkout, candidate checkout, installed release, output, or executables.
