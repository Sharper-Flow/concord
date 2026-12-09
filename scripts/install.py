#!/usr/bin/env python3
"""Install, upgrade, and uninstall Concord release artifacts.

The installer uses only the Python standard library.  It verifies the published
checksum and archive before changing the operator's data, binary, adapter, or
OpenCode configuration paths.
"""
from __future__ import annotations

import argparse
import errno
import fcntl
import hashlib
import json
import os
import platform
import re
import shutil
import stat
import subprocess
import sys
import tarfile
import tempfile
import urllib.parse
import urllib.request
import uuid
from dataclasses import dataclass
from contextlib import contextmanager
from pathlib import Path


VERSION_RE = re.compile(r"^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$")
SHA256_RE = re.compile(r"^[0-9a-fA-F]{64}$")
MANIFEST_NAME = "install-manifest.json"
# The shipped adapter set follows the plugin entry's module import graph, not
# a hand list: an entry import referencing an unshipped module is a
# new-session outage, not a packaging choice (issue #681).
RELATIVE_IMPORT_RE = re.compile(r'(?:from\s+|import\(\s*)([\'"])(\.[^\'"]+)\1')
# The host resolves this conventional entry in the release adapter directory.
PLUGIN_ENTRY_FILE = "index.ts"


class InstallerError(Exception):
    """An actionable refusal that must not leave a partial installation."""


def resolve_adapter_module(adapter_dir: Path, specifier: str) -> str | None:
    """Resolve one relative import specifier to its shipped module name.

    The adapter directory holds two module kinds: TypeScript sources the
    host runs directly, and plain JavaScript modules. The graph ships
    source modules, so a specifier resolves the exact file it names: an
    explicit .ts suffix resolves that .ts file, an explicit .js suffix
    resolves the plain JavaScript module of that exact name, and an
    extensionless specifier names a TypeScript source. A declared .js
    module with no such file refuses rather than substituting a same-stem
    .ts source, which would conceal the loss at release time.
    """
    module = specifier[2:]
    if not module.endswith((".ts", ".js")):
        module = f"{module}.ts"
    if (adapter_dir / module).is_file():
        return module
    return None


def derive_adapter_files(adapter_dir: Path) -> tuple[str, ...]:
    """Derive the deployable adapter set from the entry's import graph.

    A relative import may name a TypeScript source (extensionless or with
    an explicit .ts suffix) or a plain JavaScript module (an explicit .js
    suffix). Every specifier must resolve to a module inside the adapter
    directory. An unresolvable or escaping import refuses rather than
    shipping a set that breaks at module load.

    Regenerate the ADAPTER_FILES literal with, from the repository root::

        $ python3 -c "import sys; sys.path.insert(0, 'scripts'); import install; \
            print(install.derive_adapter_files(__import__('pathlib').Path('adapter/opencode')))"
    """
    shipped: set[str] = set()
    pending = [PLUGIN_ENTRY_FILE]
    if (adapter_dir / "release-entry.ts").is_file():
        pending.append("release-entry.ts")
    while pending:
        name = pending.pop()
        if name in shipped:
            continue
        path = adapter_dir / name
        if not path.is_file():
            raise InstallerError(f"adapter module graph references missing file {name!r}")
        shipped.add(name)
        for match in RELATIVE_IMPORT_RE.finditer(path.read_text(encoding="utf-8")):
            target = match.group(2)
            if target.startswith("../"):
                raise InstallerError(f"adapter module graph leaves the adapter directory at {target!r}")
            resolved = resolve_adapter_module(adapter_dir, target)
            if resolved is None:
                raise InstallerError(f"adapter module graph references missing file {target!r}")
            pending.append(resolved)
    return tuple(sorted(shipped))


# The adapter set this installer manages. It is a literal, not a read of a
# sibling checkout, because the published installer ships alone: release.yml
# copies this file to concord-installer.py and the operator downloads that one
# file, so nothing else is on disk beside it.
#
# ADAPTER_FILES also constrains which paths a recorded manifest may name during
# status and uninstall, when no bundle has been downloaded. It is therefore a
# property of the installer, and cannot be derived from the archive it installs.
#
# derive_adapter_files remains the authority for this value; the function's
# docstring carries the command that regenerates this literal.
#
# test_real_checkout_derivation_includes_the_plugin_entry compares this literal
# against the live import graph and fails when the two drift.
ADAPTER_FILES = (
    "agent-switch-hook.ts",
    "concord-plugin.ts",
    "concord.ts",
    "core-runtime.ts",
    "credentials.ts",
    "generated-contract-tests.ts",
    "generated-contracts.ts",
    "generated-primary-profiles.ts",
    "generated-release.ts",
    "index.ts",
    "mutation-result.ts",
    "primary-role.ts",
    "release-entry.ts",
)
# Adapter files an earlier release shipped and this installer no longer does.
# A manifest an older installer wrote may still record them. A transaction
# over such a manifest removes a recorded one from the tools directory, and the
# install transaction removes the replaced release tree that holds one. Naming
# them here keeps every other recorded name refused, so an unknown or
# traversing key still cannot reach a delete. Append on retirement; never
# remove an entry while an installation that records it may still exist.
RETIRED_ADAPTER_FILES = (
    "host-lease.ts", "manifest-pin.ts",
    "host-prompt.ts", "move-session.ts", "turn-move-boundary.ts", "work-start-continuation.ts", "workflow-status.ts",
    "project-link.ts",
    "continuity-hook.ts",
    "native-subtask-refusal.ts", "ci-watch.ts", "claimed-worktree.ts", "dispatch-window.ts", "dispatch.ts", "generated-agent-lanes.ts", "move-notice.ts",
    "generated-lane-step-dispatch.ts", "lane_capabilities.ts", "lane_completion.ts", "lane_dispatch.ts",
    "oracle-readiness.ts", "packet.ts", "task-result.ts", "worker-report-protocol.js", "worker_control.ts",
    "worker_diff.ts", "worker_recovery.ts", "worker_source.ts", "worker_subject.ts",
    "adapter-contract-defect.ts",
    "session-directory.ts",
)
INSTRUCTION_FILES = (
    "asking.md",
    "change.md",
    "completion.md",
    "continuation.md",
    "evidence.md",
    "records.md",
    "repository-mode.md",
    "voice.md",
)
AGENT_FILES = (
    "concord-explore.md",
    "concord-lookup.md",
    "concord-advisor.md",
    "concord-review.md",
    "concord-verify.md",
    "concord-implement.md",
    "concord-research.md",
    "concord-design.md",
    # Named primary profiles (CD-0154). Numbered host files stay unmanaged.
    "Concord-RTE.md",
    "Concord.md",
    "Concord-Planner.md",
)
STABLE_ROOT_NAME = "current"
AGENT_GLOB = "[Cc]oncord*.md"
PROJECT_CONFIG_NAMES = ("opencode.json", "opencode.jsonc")
PROJECT_LINK_OWNERSHIP_NAME = "project-link-ownership.json"
PROJECT_LINK_PENDING_NAME = "project-link-pending.json"
MAX_PROJECT_LINKS = 1024

@dataclass(frozen=True)
class Paths:
    home: Path
    data_home: Path
    config_home: Path
    bin_dir: Path
    data_root: Path
    config_file: Path
    tools_dir: Path
    agents_dir: Path
    launcher: Path
    stable_root: Path
    adapter_entry: Path


@dataclass(frozen=True)
class ConfigPlan:
    path: Path
    text: str
    changed: bool
    managed_fragment: str | None


def paths_for(root: Path | None) -> Paths:
    if root is not None:
        home = root.resolve()
        data_home = home / "data"
        config_home = home / "config"
        bin_dir = home / "bin"
    else:
        home = Path.home()
        durable_data_home = home / ".local" / "share"
        data_home = Path(os.environ.get("XDG_DATA_HOME", durable_data_home))
        # A per-project session shard (the `oc` wrapper sets XDG_DATA_HOME to
        # one) is not a durable data home: an install there scatters versioned
        # assets and the install manifest where no later run looks, and the
        # next install outside the session then classifies every installed
        # file as user-authored. The durable default is the only root a later
        # run consults, so resolve it and say so (#648).
        if "/opencode-projects/" in str(data_home):
            print(
                "installer data root: XDG_DATA_HOME="
                f"{data_home} is a per-project session shard; using the durable "
                f"{durable_data_home / 'concord'} instead",
                file=sys.stderr,
            )
            data_home = durable_data_home
        config_home = Path(os.environ.get("XDG_CONFIG_HOME", home / ".config"))
        bin_dir = home / ".local" / "bin"
    return Paths(
        home=home,
        data_home=data_home,
        config_home=config_home,
        bin_dir=bin_dir,
        data_root=data_home / "concord",
        config_file=config_home / "opencode" / "opencode.jsonc",
        tools_dir=config_home / "opencode" / "tools",
        agents_dir=config_home / "opencode" / "agents",
        launcher=bin_dir / "concord",
        stable_root=data_home / "concord" / STABLE_ROOT_NAME,
        adapter_entry=data_home / "concord" / "adapter-entry",
    )


def sha256(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as stream:
        for chunk in iter(lambda: stream.read(1024 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest()


# The installer stamps the current core path before recording file hashes.
RELEASE_CONSTANTS_FILE = "generated-release.ts"


def release_constants_source(core: Path) -> str:
    return (
        "// Code stamped by scripts/install.py at install time; DO NOT EDIT.\n"
        f"export const coreBinary: string = {json.dumps(str(core))}\n"
    )


def stamp_release_constants(adapter_dir: Path, core: Path) -> None:
    target = adapter_dir / RELEASE_CONSTANTS_FILE
    if not target.is_file():
        raise InstallerError(f"release archive omits {RELEASE_CONSTANTS_FILE}; the adapter cannot bind to its release")
    target.write_text(release_constants_source(core), encoding="utf-8")


# The acquisition retries only this many times when the data root is removed
# or replaced between the open and the flock. The bound keeps a churning root
# from turning the lock into a wait; the operator re-runs the command.
MAINTENANCE_ACQUIRE_ATTEMPTS = 3

# Every level the bootstrap creates is private to the operator: the
# Go acquisition creates missing levels with MkdirAll(dataRoot, 0o700)
# (internal/hostlease.AcquireMaintenance), and the two bootstraps must leave
# the same permissions behind whatever the umask is.
MAINTENANCE_ROOT_MODE = 0o700


def _refuse_maintenance_root(path: Path, error: OSError) -> None:
    """Turn a failed data-root creation into a typed refusal.

    The path is read with lstat only, so naming the reason never follows a
    planted symlink. A path that is a symlink refuses as one (Linux mkdir
    does not follow a trailing symlink, so a dangling or looping target
    fails the creation with EEXIST; a symlink whose target exists never
    reaches the creation and is refused by the open's ENOTDIR branch
    instead); a path that is not a directory refuses as that; anything
    else keeps the underlying reason and, when one was named, the level
    whose creation failed.
    """
    try:
        current = os.lstat(path)
    except OSError:
        current = None
    if current is not None:
        if stat.S_ISLNK(current.st_mode):
            raise InstallerError(f"refusing symlinked data root {path}") from error
        if not stat.S_ISDIR(current.st_mode):
            raise InstallerError(f"refusing data root {path}: it is not a directory") from error
    reason = error.strerror or str(error)
    if error.filename:
        reason = f"{reason}: {error.filename}"
    raise InstallerError(f"cannot create the data root {path}: {reason}") from error


def _create_maintenance_root(path: Path) -> None:
    """Create the data root and its missing ancestors, each 0o700.

    The Go acquisition creates every missing level with
    MkdirAll(dataRoot, 0o700) (internal/hostlease.AcquireMaintenance); this
    creation does the same one level at a time, so no umask can make the two
    bootstraps disagree about what a first install leaves behind. A plain
    mkdir is the whole durability story: the created root is retained
    (obs:1ca149d633e69626), and a crash before it is durable only means the
    next command recreates an empty root, so no fsync follows — the same as
    the Go side. A level another participant created while this bootstrap
    walked to it is kept, not re-created. The creation refuses what it
    touches: a path whose ancestor is not a directory, and a data root that
    is a dangling or looping symlink, whose creation fails EEXIST because a
    trailing symlink is not followed. A data root that already exists as a
    non-directory never reaches the creation — the open in
    _acquire_maintenance_lock refuses it typed.
    """
    missing: list[Path] = []
    current = path
    while not current.exists():
        missing.append(current)
        current = current.parent
    try:
        for level in reversed(missing):
            try:
                os.mkdir(level, MAINTENANCE_ROOT_MODE)
            except FileExistsError:
                # Another participant created the level while this bootstrap
                # walked to it; keep it, and let anything but a directory
                # fail typed below.
                if not level.is_dir():
                    raise
    except OSError as error:
        _refuse_maintenance_root(path, error)


def _acquire_maintenance_lock(path: Path) -> int:
    """Open and flock the data root directory, without waiting (CON-807).

    A first-install bootstrap locks the same way an established root does:
    the root is created before it is opened, so an absent root is never an
    unlocked window another command could recover a live transaction through.
    The creation is a plain mkdir of the missing levels at 0o700
    (_create_maintenance_root), and an invalid path is refused typed before
    the lock is taken: a path the creation touches (a non-directory
    ancestor, or a dangling or looping symlink) by the creation itself, and
    a path that already exists as a non-directory — a regular file, or a
    symlink whose target exists — by the open below, whose branch stays
    reachable for exactly those cases. What the creation made is
    retained at release (obs:1ca149d633e69626), so no creation-attribution
    machinery follows it — attribution existed only to authorize deletion,
    and no path-based deletion is safe against a replacement holder.

    The lock identity is the directory the path names at admission: the root
    is opened without following symlinks, and after the flock the open
    descriptor's device and inode are compared with what the path names now,
    read with lstat so a replaced symlink is never followed. A root removed
    or replaced in between releases the stale descriptor and the next
    attempt re-opens the current path; the bounded sequence never sleeps.

    Returns the locked descriptor. Nothing removes the root afterwards:
    retained disk space is the accepted cost.
    """
    for attempt in range(1, MAINTENANCE_ACQUIRE_ATTEMPTS + 1):
        last = attempt == MAINTENANCE_ACQUIRE_ATTEMPTS
        _create_maintenance_root(path)
        try:
            descriptor = os.open(path, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
        except OSError as error:
            if error.errno in (errno.ELOOP, errno.ENOTDIR):
                # The open itself refused, without following the path; the
                # lstat only names the reason for the operator. This is the
                # reachable refusal for a data root that already exists as
                # a non-directory: a regular file, or a symlink whose
                # target exists — O_DIRECTORY refuses a trailing symlink
                # with ENOTDIR before O_NOFOLLOW's ELOOP applies — and the
                # is_symlink lstat names which. A dangling or looping
                # symlink never reaches this open; the creation refuses it.
                # ELOOP comes only from an ancestor that became a symlink
                # loop after the creation.
                if path.is_symlink():
                    raise InstallerError(f"refusing symlinked data root {path}") from error
                raise InstallerError(f"refusing data root {path}: it is not a directory") from error
            if error.errno == errno.ENOENT and not last:
                continue
            raise
        try:
            fcntl.flock(descriptor, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError as error:
            os.close(descriptor)
            raise InstallerError(
                f"another maintenance command is in progress: {path} is locked; re-run when it finishes"
            ) from error
        except BaseException:
            os.close(descriptor)
            raise
        held = os.fstat(descriptor)
        try:
            current = os.lstat(path)
        except FileNotFoundError:
            os.close(descriptor)
            if not last:
                continue
            raise InstallerError(
                f"the data root {path} kept changing while the maintenance lock was taken; re-run the command"
            ) from None
        if not stat.S_ISDIR(current.st_mode) or (held.st_dev, held.st_ino) != (current.st_dev, current.st_ino):
            os.close(descriptor)
            continue
        return descriptor
    raise InstallerError(
        f"the data root {path} kept changing while the maintenance lock was taken; re-run the command"
    )


_maintenance_descriptor: int | None = None


@contextmanager
def maintenance_lock(paths: Paths):
    """Hold the data root's exclusive maintenance lock (CON-807).

    The core's migration command (internal/hostlease.AcquireMaintenance)
    takes the same lock, so one maintenance command runs at a time. Every
    installer command recovers transactions, and install runs the candidate's
    upgrade under the held lock, so each one holds it: a concurrent command
    would otherwise recover a live transaction or race a running migration.
    The lock does not wait; a second command refuses.

    The lock is a flock on the data root directory itself, so it leaves no
    file behind. A first-install bootstrap creates the root to lock it, and
    the release removes nothing (obs:1ca149d633e69626): the empty root, its
    ancestors, a root another participant created or recreated, and any
    state in them all survive a failed installation, a normal release, and
    an uninstall. A held directory flock cannot make a later path-based
    removal conditional on the inode the holder once observed, so no cleanup
    removes the data root at all, and retained disk space is the accepted
    cost. An uninstall removes the intended installed content only. Neither
    the installer nor the core promises exclusion against an arbitrary
    external replacement of the root directory.
    """
    global _maintenance_descriptor
    descriptor = _acquire_maintenance_lock(paths.data_root)
    previous = _maintenance_descriptor
    _maintenance_descriptor = descriptor
    try:
        yield descriptor
    finally:
        _maintenance_descriptor = previous
        os.close(descriptor)


MAINTENANCE_FENCE_NAME = "maintenance.json"


def maintenance_fence_path(paths: Paths) -> Path:
    return paths.data_root / MAINTENANCE_FENCE_NAME


def read_maintenance_fence(paths: Paths) -> dict[str, object] | None:
    path = maintenance_fence_path(paths)
    if path.is_symlink():
        raise InstallerError(f"refusing symlinked maintenance fence {path}")
    if not path.exists():
        return None
    try:
        fence = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as error:
        raise InstallerError(f"cannot read maintenance fence {path}: {error}") from error
    if not isinstance(fence, dict) or not isinstance(fence.get("fence_id"), str) or not fence.get("fence_id"):
        raise InstallerError(f"refusing malformed maintenance fence {path}")
    return fence


def parse_version(value: str) -> str:
    if not VERSION_RE.fullmatch(value):
        raise InstallerError(f"invalid release version {value!r}; use vMAJOR.MINOR.PATCH")
    return value


def release_download_base_url(base_url: str, version: str) -> str:
    """Select the asset endpoint for a pinned or source-selected release."""
    parsed = urllib.parse.urlsplit(base_url)
    latest_suffix = "/releases/latest/download"
    path = parsed.path.rstrip("/")
    if not path.endswith(latest_suffix):
        return base_url
    tag_path = path[: -len(latest_suffix)] + f"/releases/download/{urllib.parse.quote(version, safe='')}"
    return urllib.parse.urlunsplit(parsed._replace(path=tag_path))


def resolve_latest_version(artifact_dir: Path | None, base_url: str) -> str:
    """Resolve the latest release the configured source can serve.

    With a local artifact directory the answer is the highest release whose
    checksum file is present. With the download base the answer follows the
    releases/latest redirect to its tag; a custom base that is not a latest
    endpoint has no latest to resolve and must be pinned with --version.
    """
    if artifact_dir:
        releases = sorted(
            (int(match.group(1)), int(match.group(2)), int(match.group(3)))
            for path in artifact_dir.glob("concord-*.sha256")
            if (match := VERSION_RE.fullmatch(path.name.removeprefix("concord-").removesuffix(".sha256")))
        )
        if not releases:
            raise InstallerError(f"no release checksum found under {artifact_dir}; pass --version")
        return "v%d.%d.%d" % releases[-1]
    latest_page = base_url.rstrip("/").removesuffix("/download")
    if not latest_page.endswith("/releases/latest"):
        raise InstallerError(f"cannot resolve a latest release from {base_url}; pass --version")
    try:
        with urllib.request.urlopen(latest_page, timeout=30) as response:
            final_url = response.geturl()
    except Exception as error:
        raise InstallerError(f"could not resolve the latest release at {latest_page}: {error}") from error
    tag = final_url.rstrip("/").rsplit("/", 1)[-1]
    if not VERSION_RE.fullmatch(tag):
        raise InstallerError(f"the latest release redirected to {final_url!r}, which is not a release tag; pass --version")
    return tag


def jsonc_tokens(text: str):
    """Yield significant JSONC tokens as (text, start, end)."""
    i = 0
    while i < len(text):
        start = i
        if text[i].isspace():
            i += 1
        elif text.startswith('//', i):
            end = text.find('\n', i + 2)
            i = len(text) if end < 0 else end
        elif text.startswith('/*', i):
            end = text.find('*/', i + 2)
            if end < 0:
                raise InstallerError('OpenCode config contains an unterminated comment')
            i = end + 2
        elif text[i] == '"':
            i += 1
            while i < len(text):
                if text[i] == '\\':
                    i += 2
                elif text[i] == '"':
                    i += 1
                    break
                else:
                    i += 1
            else:
                raise InstallerError('OpenCode config contains an unterminated string')
            yield text[start:i], start, i
        elif text[i] in '{}[]:,':
            i += 1
            yield text[start:i], start, i
        else:
            i += 1
            while i < len(text) and not text[i].isspace() and text[i] not in '{}[]:,"/':
                i += 1
            yield text[start:i], start, i


def jsonc_data(text: str) -> object:
    tokens = list(jsonc_tokens(text))
    kept = [token for i, token in enumerate(tokens)
            if not (token[0] == ',' and 0 < i < len(tokens) - 1
                    and tokens[i - 1][0] not in ('[', '{') and tokens[i + 1][0] in ('}', ']'))]
    cleaned = ' '.join(token[0] for token in kept)
    try:
        return json.loads(cleaned)
    except json.JSONDecodeError as error:
        # Report the failure at its offset in the operator's text, not the joined tokens.
        position, cursor = 0, 0
        for token, start, _ in kept:
            if cursor > error.pos:
                break
            position = start + min(error.pos - cursor, len(token))
            cursor += len(token) + 1
        line = text.count("\n", 0, position) + 1
        column = position - text.rfind("\n", 0, position)
        raise InstallerError(
            f"cannot safely edit OpenCode config {line}:{column}; "
            "the installer will not guess or rewrite it"
        ) from error


def project_config_data(project_file: Path, text: str) -> object:
    """Parse a project config with the syntax its filename declares."""
    return json.loads(text) if project_file.suffix == ".json" else jsonc_data(text)


def validate_project_config(project_file: Path, text: str) -> None:
    """Verify project config text before the installer writes it."""
    try:
        project_config_data(project_file, text)
    except (InstallerError, json.JSONDecodeError) as error:
        raise InstallerError(f"cannot safely write project OpenCode config {project_file}: {error}") from error


def jsonc_structure(text: str, key: str):
    """Locate a top-level property using significant tokens."""
    data = jsonc_data(text)
    tokens = list(jsonc_tokens(text))
    if not isinstance(data, dict):
        raise InstallerError(f'cannot safely edit {key}; edit it manually')

    def value_end(index):
        if tokens[index][0] not in ('[', '{'):
            return index + 1
        depth = 0
        while index < len(tokens):
            value = tokens[index][0]
            if value in ('[', '{'):
                depth += 1
            elif value in (']', '}'):
                depth -= 1
                if depth == 0:
                    return index + 1
            index += 1
        raise InstallerError(f'cannot safely edit {key}; edit it manually')

    properties = []
    i = 1
    while tokens[i][0] != '}':
        start = i
        name = json.loads(tokens[i][0])
        i = value_end(i + 2)
        properties.append((name, start, i))
        if tokens[i][0] == ',':
            i += 1
    matches = [prop for prop in properties if prop[0] == key]
    if len(matches) > 1:
        raise InstallerError(f'cannot safely edit duplicate {key} property; edit it manually')
    return tokens, properties, matches[0] if matches else None, value_end


def jsonc_add_property(text: str, key: str, value: str) -> str:
    tokens, properties, prop, _ = jsonc_structure(text, key)
    if prop is not None:
        raise InstallerError(f'cannot safely add {key}; edit it manually')
    end = tokens[-1][1]
    separator = '' if not properties or tokens[-2][0] == ',' else ','
    return text[:end] + f'{separator}\n  {json.dumps(key)}: {value}\n' + text[end:]


def jsonc_array_items(text: str, key: str):
    tokens, _, prop, value_end = jsonc_structure(text, key)
    if prop is None or tokens[prop[1] + 2][0] != '[':
        raise InstallerError(f'cannot locate the {key} array; edit it manually')
    opening = prop[1] + 2
    closing = prop[2] - 1
    items = []
    i = opening + 1
    while i < closing:
        end = value_end(i)
        items.append((i, end))
        i = end
        if i < closing and tokens[i][0] == ',':
            i += 1
    return tokens, opening, closing, items


def jsonc_add_array_item(text: str, key: str, value: str, *, first: bool, style: str) -> str:
    tokens, opening, closing, items = jsonc_array_items(text, key)
    if first:
        pos = tokens[opening][2]
        if style == 'skills':
            insertion = value + (', ' if items else '')
        else:
            insertion = f'\n    {value}\n  ' if not items else f'\n    {value},'
    else:
        pos = tokens[closing][1]
        trailing = bool(items and tokens[closing - 1][0] == ',')
        separator = '\n  ' if not items or trailing else '\n  ,\n  '
        insertion = separator + value + '\n'
    return text[:pos] + insertion + text[pos:]


def jsonc_remove_span(text: str, tokens, start: int, end: int) -> str:
    spans = [(tokens[start][1], tokens[end - 1][2])]
    if end < len(tokens) and tokens[end][0] == ',':
        spans.append((tokens[end][1], tokens[end][2]))
    elif start and tokens[start - 1][0] == ',':
        spans.append((tokens[start - 1][1], tokens[start - 1][2]))
    for left, right in sorted(spans, reverse=True):
        text = text[:left] + text[right:]
    return text


def jsonc_remove_array_item(text: str, key: str, index: int) -> str:
    tokens, _, _, items = jsonc_array_items(text, key)
    if index < 0 or index >= len(items):
        raise InstallerError(f'cannot safely remove {key} entry; edit it manually')
    return jsonc_remove_span(text, tokens, *items[index])


def jsonc_remove_property(text: str, key: str) -> str:
    tokens, _, prop, _ = jsonc_structure(text, key)
    if prop is None:
        raise InstallerError(f'cannot safely remove {key}; edit it manually')
    start, end = prop[1], prop[2]
    if start and tokens[start - 1][0] == ',' and text[tokens[start - 1][2]:tokens[start][1]].isspace():
        left, right = tokens[start - 1][1], tokens[end - 1][2]
        if text[:left].endswith('\n') and text[right:right + 1] == '\n':
            right += 1
        return text[:left] + text[right:]
    return jsonc_remove_span(text, tokens, prop[1], prop[2])


def registration_snippet(skill_path: str) -> str:
    return f'"skills": [{json.dumps(skill_path)}]'


def stable_skill_path(paths: Paths) -> str:
    """Return the version-stable skills directory registered with OpenCode."""
    return str(paths.stable_root / "skills")


def plan_config(path: Path, skill_path: str) -> ConfigPlan:
    if not path.exists():
        text = '{\n  "skills": [' + json.dumps(skill_path) + ']\n}\n'
        return ConfigPlan(path, text, True, text)
    original = path.read_text(encoding="utf-8")
    parsed = jsonc_data(original)
    if not isinstance(parsed, dict):
        raise InstallerError(
            f"OpenCode config {path} is not an object; add {registration_snippet(skill_path)} manually"
        )
    skills = parsed.get("skills")
    jsonc_structure(original, "skills")
    if "skills" not in parsed:
        new_text = jsonc_add_property(original, 'skills', '[' + json.dumps(skill_path) + ']')
        end = list(jsonc_tokens(original))[-1][1]
        return ConfigPlan(path, new_text, True, new_text[end:end + len(new_text) - len(original)])
    if not isinstance(skills, list):
        raise InstallerError(
            f"OpenCode config {path} has an incompatible skills value; "
            f"add {registration_snippet(skill_path)} manually"
        )
    values = skills
    if not all(isinstance(value, str) for value in values):
        raise InstallerError(
            f"OpenCode config {path} has non-string skills entries; "
            f"add {json.dumps(skill_path)} manually"
        )
    if skill_path in values:
        return ConfigPlan(path, original, False, None)
    addition = json.dumps(skill_path) + (", " if values else "")
    new_text = jsonc_add_array_item(original, "skills", json.dumps(skill_path), first=True, style="skills")
    return ConfigPlan(path, new_text, True, addition)


def remove_path_from_config(path: Path, skill_path: str) -> str:
    original = path.read_text(encoding="utf-8")
    parsed = jsonc_data(original)
    if not isinstance(parsed, dict):
        return original
    jsonc_structure(original, "skills")
    skills = parsed.get("skills")
    if not isinstance(skills, list) or skill_path not in skills:
        return original
    if skills.count(skill_path) != 1:
        raise InstallerError(f"cannot safely remove the managed skills path from {path}")
    return jsonc_remove_array_item(original, "skills", skills.index(skill_path))


def plugin_entry_path(paths: Paths) -> str:
    """Real directory of the installed plugin entry."""
    return str(paths.adapter_entry)


def is_plugin_entry(candidate: object, entry_path: str) -> bool:
    """Report whether one parsed plugin-array entry registers entry_path.

    The managed entry takes either form: the bare path string, or the tuple
    form ``[entry_path, options]`` whose options carry operator-owned
    configuration such as the session opener (CD-0182). The path as element
    zero claims the slot either way, so an upgrade never adds a duplicate
    bare entry beside a tuple that keeps its options.
    """
    if isinstance(candidate, str):
        return candidate == entry_path
    if isinstance(candidate, dict):
        return candidate.get("package") == entry_path
    return isinstance(candidate, list) and len(candidate) >= 1 and candidate[0] == entry_path


def plan_plugin_entry(text: str, entry_path: str) -> str:
    """Register the current entry without changing an existing registration."""
    parsed = jsonc_data(text)
    if not isinstance(parsed, dict):
        raise InstallerError(
            f"OpenCode config is not an object; add {json.dumps(entry_path)} to its plugin array manually"
        )
    native = parsed.get("plugins")
    jsonc_structure(text, "plugins")
    if "plugins" in parsed and not isinstance(native, list):
        raise InstallerError("OpenCode config plugins value is not an array; edit it manually")
    native = native or []
    if any(is_plugin_entry(item, entry_path) for item in native):
        return text
    token = json.dumps(entry_path)
    if "plugins" not in parsed:
        return jsonc_add_property(text, 'plugins', f'[\n    {token}\n  ]')
    return jsonc_add_array_item(text, 'plugins', token, first=True, style='plugins')


def remove_plugin_entry(text: str, entry_path: str) -> str:
    """Remove the managed plugin entry registration, including its options."""
    parsed = jsonc_data(text)
    if not isinstance(parsed, dict):
        return text
    jsonc_structure(text, "plugins")
    plugins = parsed.get('plugins')
    if not isinstance(plugins, list):
        return text
    matches = [i for i, item in enumerate(plugins) if is_plugin_entry(item, entry_path)]
    if not matches:
        return text
    if len(matches) != 1:
        raise InstallerError('cannot safely remove the managed plugin entry from the OpenCode config')
    return jsonc_remove_array_item(text, 'plugins', matches[0])


def safe_relative_target(root: Path, relative: str, label: str, allow_final_symlink: bool = False) -> Path:
    candidate = Path(relative)
    if candidate.is_absolute() or not relative or ".." in candidate.parts:
        raise InstallerError(f"refusing {label} target {relative!r}: path escapes the installation root")
    if root.is_symlink():
        raise InstallerError(f"refusing {label} root {root}: it is a symlink")
    resolved_root = root.resolve(strict=False)
    target = root / candidate
    if allow_final_symlink and target.is_symlink():
        resolved_candidate = target.parent.resolve(strict=False) / target.name
    else:
        resolved_candidate = target.resolve(strict=False)
    if resolved_candidate != resolved_root and resolved_root not in resolved_candidate.parents:
        raise InstallerError(f"refusing {label} target {relative!r}: path escapes the installation root")
    current = root
    for index, part in enumerate(candidate.parts):
        current /= part
        if current.is_symlink() and not (allow_final_symlink and index == len(candidate.parts) - 1):
            raise InstallerError(f"refusing {label} target {relative!r}: symlinked target")
    return target


def validate_manifest(paths: Paths, manifest: dict[str, object]) -> None:
    required = {
        "managed_by",
        "version",
        "version_files",
        "adapter_files",
        "agent_files",
        "skill_path",
        "stable_root",
        "launcher_target",
        "config_path",
    }
    optional = {"retained_releases"}
    if not required <= set(manifest) <= required | optional or manifest.get("managed_by") != "concord-installer-v1":
        raise InstallerError("refusing installer manifest with unknown or missing fields")
    version = manifest.get("version")
    if not isinstance(version, str) or not VERSION_RE.fullmatch(version):
        raise InstallerError("installer manifest has an invalid version")
    if paths.data_root.is_symlink():
        raise InstallerError(f"refusing installer data root {paths.data_root}: it is a symlink")
    version_root = safe_relative_target(paths.data_root, version, "version")
    if version_root.is_symlink():
        raise InstallerError(f"refusing installer version root {version_root}: it is a symlink")

    version_files = manifest.get("version_files")
    if not isinstance(version_files, dict) or not version_files:
        raise InstallerError("installer manifest has invalid version file records")
    allowed_fixed = {
        "bin/concord",
        "fence-protocol",
        *(f"adapter/opencode/{name}" for name in ADAPTER_FILES + RETIRED_ADAPTER_FILES),
    }
    for relative, digest in version_files.items():
        if not isinstance(relative, str) or not isinstance(digest, str) or not SHA256_RE.fullmatch(digest):
            raise InstallerError("installer manifest has invalid version file records")
        safe_relative_target(version_root, relative, "version file")
        if (
            relative not in allowed_fixed
            and not relative.startswith("skills/")
            and not relative.startswith("instructions/")
            and not relative.startswith("agents/")
        ):
            raise InstallerError(f"refusing unknown managed version file {relative!r}")
    # A prior installation can legitimately predate a later adapter file. The
    # manifest records the files that its installer managed, not the files this
    # installer now ships. Keep the core binary mandatory, while the loop above
    # still rejects every unknown or malformed recorded path.
    if "bin/concord" not in version_files:
        raise InstallerError("installer manifest omits a required managed version file")

    # The manifest records what a previous install managed. That differs from
    # what this version installs whenever an adapter file has since been added
    # or retired, so requiring equality would make either an upgrade-breaking
    # change. Keys outside ADAPTER_FILES and RETIRED_ADAPTER_FILES stay
    # refused, so an unknown or traversing key cannot reach a delete.
    adapter_files = manifest.get("adapter_files")
    if (
        not isinstance(adapter_files, dict)
        or not set(adapter_files).issubset(ADAPTER_FILES + RETIRED_ADAPTER_FILES)
        or not all(isinstance(value, str) and SHA256_RE.fullmatch(value) for value in adapter_files.values())
    ):
        raise InstallerError("installer manifest has invalid adapter file records")
    for name in adapter_files:
        safe_relative_target(paths.tools_dir, name, "adapter")

    # Central agent definitions: filenames only (the path inside the version
    # tree lives in version_files). The shape mirrors adapter_files: a dict of
    # filename -> sha256, with the filename constrained so a manifest attack
    # cannot reach a delete outside paths.agents_dir.
    agent_files = manifest.get("agent_files")
    if (
        not isinstance(agent_files, dict)
        or not all(isinstance(name, str) for name in agent_files)
        or not all(isinstance(value, str) and SHA256_RE.fullmatch(value) for value in agent_files.values())
    ):
        raise InstallerError("installer manifest has invalid agent file records")
    for name in agent_files:
        if name != "Concord.md" and (not name.startswith(("concord-", "Concord-")) or not name.endswith(".md")):
            raise InstallerError(f"installer manifest has invalid agent file name {name!r}")
        safe_relative_target(paths.agents_dir, name, "agent file")

    expected_skill = paths.stable_root / "skills"
    skill_path = manifest.get("skill_path")
    if not isinstance(skill_path, str) or skill_path != str(expected_skill):
        raise InstallerError("installer manifest has a redirected skills path")
    safe_relative_target(paths.data_root, f"{version}/skills", "skills")

    # The stable root is the path projects embed so they survive upgrades; the
    # value here is the symlink's location (not its target), and any drift is a
    # redirect that warrants refusal. An unmanaged directory or regular file at
    # that path must never be clobbered into a symlink.
    stable_root_value = manifest.get("stable_root")
    if not isinstance(stable_root_value, str) or stable_root_value != str(paths.stable_root):
        raise InstallerError("installer manifest has a redirected stable root")
    if paths.stable_root.exists() and not paths.stable_root.is_symlink():
        raise InstallerError(f"refusing {paths.stable_root}: not a symlink")
    if paths.stable_root.is_symlink():
        link_target = Path(os.readlink(paths.stable_root))
        expected_target = paths.data_root / version
        if link_target != expected_target:
            raise InstallerError(f"installer stable root points outside its expected version target: {paths.stable_root}")

    expected_launcher = paths.data_root / version / "bin" / "concord"
    if manifest.get("launcher_target") != str(expected_launcher.resolve(strict=False)):
        raise InstallerError("installer manifest has a redirected launcher target")
    safe_relative_target(paths.data_root, f"{version}/bin/concord", "launcher")

    config_path = manifest.get("config_path")
    if not isinstance(config_path, str) or config_path != str(paths.config_file.resolve(strict=False)):
        raise InstallerError("installer manifest has a redirected OpenCode config path")
    safe_relative_target(paths.config_file.parent, paths.config_file.name, "OpenCode config")


def load_manifest(paths: Paths) -> dict[str, object] | None:
    manifest_path = paths.data_root / MANIFEST_NAME
    if paths.data_root.is_symlink() or manifest_path.is_symlink():
        raise InstallerError(f"refusing installer manifest {manifest_path}: symlinked target")
    if not manifest_path.exists():
        return None
    try:
        value = json.loads(manifest_path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as error:
        raise InstallerError(f"cannot read installer manifest {manifest_path}: {error}") from error
    if not isinstance(value, dict):
        raise InstallerError(f"refusing unrecognized installer manifest {manifest_path}")
    validate_manifest(paths, value)
    return value


def command_status(command: str) -> str | None:
    return shutil.which(command)


def runtime_preflight(paths: Paths) -> None:
    """Check host usability before install or repair, not after migration."""
    failures: list[str] = []
    for command, consequence in (
        ("git", "host resolution will not work without Git"),
        ("opencode", "the global Concord custom tool cannot be used without OpenCode"),
    ):
        if command_status(command) is None:
            failures.append(f"missing command {command}; {consequence}")
    if str(paths.bin_dir) not in os.environ.get("PATH", "").split(os.pathsep):
        failures.append(
            f"{paths.bin_dir} is not on PATH; the adapter's default concord command will not resolve. "
            f"Add {paths.bin_dir} to PATH and re-run"
        )
    if failures:
        raise InstallerError("Preflight refused installation:\n- " + "\n- ".join(failures))


def validate_adapter_entry_path(paths: Paths) -> None:
    directory = paths.adapter_entry
    if directory.is_symlink() or (directory.exists() and not directory.is_dir()):
        raise InstallerError(f"refusing non-directory or symlinked adapter entry path {directory}")
    entry = directory / "index.ts"
    if entry.is_symlink() or (entry.exists() and not entry.is_file()):
        raise InstallerError(f"refusing non-regular adapter entry path {entry}")


def preflight(paths: Paths, version: str, old_manifest: dict[str, object] | None) -> ConfigPlan:
    failures: list[str] = []
    failures.extend(
        f"refusing symlinked managed path {managed_parent}"
        for managed_parent in (
            paths.data_root,
            paths.tools_dir,
            paths.agents_dir,
            paths.bin_dir,
            paths.config_file.parent,
        )
        if managed_parent.is_symlink()
    )
    try:
        validate_adapter_entry_path(paths)
    except InstallerError as error:
        failures.append(str(error))
    if paths.stable_root.exists() and not paths.stable_root.is_symlink():
        failures.append(f"refusing {paths.stable_root}: not a symlink")
    system = platform.system()
    machine = platform.machine().lower()
    if system != "Linux":
        failures.append(f"platform is {system}; Linux amd64 is required")
    if machine not in {"x86_64", "amd64"}:
        failures.append(f"architecture is {platform.machine()}; Linux amd64 is required")
    target_root = paths.data_root / version
    if target_root.exists() and old_manifest is None:
        failures.append(f"refusing existing unmanaged installation path {target_root}")
    if paths.launcher.exists() or paths.launcher.is_symlink():
        expected_launcher = old_manifest.get("launcher_target") if old_manifest else None
        if not old_manifest or not paths.launcher.is_symlink() or os.readlink(paths.launcher) != expected_launcher:
            failures.append(f"refusing to overwrite user-authored launcher {paths.launcher}")
    adapter_records = managed_adapter_records(old_manifest)
    for name in adapter_records:
        destination = paths.tools_dir / name
        if (destination.exists() or destination.is_symlink()) and (
            not destination.is_file() or destination.is_symlink() or sha256(destination) != adapter_records[name]
        ):
            failures.append(f"refusing to remove modified managed adapter file {destination}")
    agent_records = managed_agent_records(old_manifest)
    for name in agent_records:
        destination = paths.agents_dir / name
        if destination.exists() or destination.is_symlink():
            expected = agent_records[name]
            if not destination.is_file() or sha256(destination) != expected:
                failures.append(f"refusing to overwrite user-authored agent file {destination}{AGENT_CUSTOMIZATION_GUIDANCE}")
    if old_manifest:
        old_version = old_manifest.get("version")
        if not isinstance(old_version, str):
            failures.append("existing installer manifest has no valid version")
    try:
        config_plan = plan_config(paths.config_file, stable_skill_path(paths))
        plugin_text = plan_plugin_entry(config_plan.text, plugin_entry_path(paths))
        if plugin_text != config_plan.text:
            config_plan = ConfigPlan(config_plan.path, plugin_text, True, config_plan.managed_fragment)
    except InstallerError as error:
        failures.append(str(error))
        config_plan = ConfigPlan(paths.config_file, "", False, None)
    if failures:
        raise InstallerError("Preflight refused installation:\n- " + "\n- ".join(failures))
    return config_plan


def parse_checksums(path: Path) -> dict[str, str]:
    checksums: dict[str, str] = {}
    for line in path.read_text(encoding="utf-8").splitlines():
        parts = line.split(maxsplit=1)
        if len(parts) != 2 or not re.fullmatch(r"[0-9a-fA-F]{64}", parts[0]):
            continue
        name = parts[1].lstrip("*")
        checksums[name] = parts[0].lower()
    return checksums


def download(url: str, destination: Path) -> None:
    try:
        with urllib.request.urlopen(url, timeout=30) as response, destination.open("wb") as stream:
            shutil.copyfileobj(response, stream)
    except Exception as error:  # urllib has several platform-specific errors.
        raise InstallerError(f"could not download {url}: {error}") from error


def artifact_file(artifact_dir: Path | None, base_url: str, name: str, directory: Path) -> Path:
    destination = directory / name
    if artifact_dir:
        source = artifact_dir / name
        if not source.exists():
            raise InstallerError(f"published artifact is missing {source}")
        shutil.copyfile(source, destination)
    else:
        download(urllib.parse.urljoin(base_url.rstrip("/") + "/", name), destination)
    return destination


def extract_verified_artifact(version: str, artifact_dir: Path | None, base_url: str, workspace: Path) -> tuple[Path, dict[str, str]]:
    prefix = f"concord-{version}"
    checksum_path = artifact_file(artifact_dir, base_url, f"{prefix}.sha256", workspace)
    checksums = parse_checksums(checksum_path)
    archive_name = f"{prefix}.tar.gz"
    archive = artifact_file(artifact_dir, base_url, archive_name, workspace)
    expected = checksums.get(archive_name)
    if expected is None:
        raise InstallerError(f"checksum file does not contain {archive_name}")
    actual = sha256(archive)
    if actual != expected:
        raise InstallerError(
            f"checksum mismatch for {archive_name}: expected {expected}, got {actual}; "
            "nothing was installed"
        )
    extracted = workspace / "extracted"
    extracted.mkdir()
    try:
        with tarfile.open(archive, "r:gz") as bundle:
            for member in bundle.getmembers():
                member_path = (extracted / member.name).resolve()
                if not str(member_path).startswith(str(extracted.resolve()) + os.sep):
                    raise InstallerError(f"release archive contains unsafe path {member.name!r}")
                if member.issym() or member.islnk():
                    raise InstallerError(f"release archive contains unsafe link {member.name!r}")
            bundle.extractall(extracted, filter="data")
    except tarfile.TarError as error:
        raise InstallerError(f"release archive is invalid: {error}") from error
    binary = extracted / "bin" / "concord"
    if not binary.is_file():
        raise InstallerError("release archive has no bin/concord Linux amd64 binary")
    expected_binary = checksums.get(prefix)
    if expected_binary is None:
        raise InstallerError(f"checksum file does not contain the binary entry {prefix}")
    if sha256(binary) != expected_binary:
        raise InstallerError("archive binary does not match the published checksum; nothing was installed")
    adapter_dir = extracted / "adapter" / "opencode"
    if any(not (adapter_dir / name).is_file() for name in ADAPTER_FILES):
        raise InstallerError("release archive is missing the OpenCode adapter files")
    return extracted, checksums


def file_records(root: Path, paths: list[str]) -> dict[str, str]:
    return {relative: sha256(root / relative) for relative in paths}


def validate_owned_tree(root: Path, records: dict[str, str], *, allow_missing: bool = False) -> None:
    """Validate a tree the installer owns against recorded file hashes.

    allow_missing serves repair: an incomplete deployment may lack recorded
    files, because restoring them is repair's purpose. Everything else —
    symlinks, unknown files, modified content — refuses as before.
    """
    if not root.exists():
        if allow_missing:
            return
        raise InstallerError(f"managed installation path is missing: {root}")
    if root.is_symlink():
        raise InstallerError(f"refusing managed path {root}: it is a symlink")
    for path in root.rglob("*"):
        if path.is_symlink():
            raise InstallerError(f"refusing managed path {path}: it is a symlink")
    for relative in records:
        target = safe_relative_target(root, relative, "managed file")
        if target.is_symlink():
            raise InstallerError(f"refusing managed file {target}: it is a symlink")
    actual = {
        str(path.relative_to(root))
        for path in root.rglob("*")
        if path.is_file()
    }
    expected = set(records)
    if actual != expected:
        extra = sorted(actual - expected)
        missing = sorted(expected - actual)
        detail = []
        if extra:
            detail.append("user-authored or unknown files: " + ", ".join(extra))
        if missing and not allow_missing:
            detail.append("missing managed files: " + ", ".join(missing))
        if detail:
            raise InstallerError(f"refusing to replace managed path {root}; " + "; ".join(detail))
    for relative, expected_hash in records.items():
        target = root / relative
        if allow_missing and not target.exists():
            continue
        actual_hash = sha256(target)
        if actual_hash != expected_hash:
            raise InstallerError(f"refusing to replace modified managed file {root / relative}")


def write_atomic(path: Path, content: bytes, mode: int | None = None) -> None:
    ensure_directory(path.parent)
    fd, temporary = tempfile.mkstemp(prefix=f".{path.name}.", dir=path.parent)
    try:
        with os.fdopen(fd, "wb") as stream:
            stream.write(content)
            stream.flush()
            os.fsync(stream.fileno())
        if mode is not None:
            os.chmod(temporary, mode)
        elif path.exists():
            os.chmod(temporary, stat.S_IMODE(path.stat().st_mode))
        os.replace(temporary, path)
        fsync_directory(path.parent)
    finally:
        if os.path.exists(temporary):
            os.unlink(temporary)


def fsync_directory(path: Path) -> None:
    """Persist directory entry updates on filesystems that support fsync."""
    descriptor = os.open(path, os.O_RDONLY)
    try:
        os.fsync(descriptor)
    finally:
        os.close(descriptor)


def ensure_directory(path: Path, mode: int = 0o755) -> None:
    """Create a directory tree and persist every newly-created entry."""
    missing: list[Path] = []
    current = path
    while not current.exists():
        missing.append(current)
        current = current.parent
    if path.is_symlink():
        raise InstallerError(f"refusing symlinked directory {path}")
    path.mkdir(mode=mode, parents=True, exist_ok=True)
    for created in missing:
        fsync_directory(created.parent)


def managed_adapter_records(manifest: dict[str, object] | None) -> dict[str, str]:
    if not manifest:
        return {}
    value = manifest.get("adapter_files", {})
    if not isinstance(value, dict) or not all(isinstance(k, str) and isinstance(v, str) for k, v in value.items()):
        raise InstallerError("existing installer manifest has invalid adapter file records")
    return value  # type: ignore[return-value]


def journal_adapter_slots(journal: dict[str, object]) -> list[str]:
    """Every adapter slot a validated journal captured."""
    return sorted(journal["old_adapter"])  # type: ignore[arg-type]


AGENT_CUSTOMIZATION_GUIDANCE = (
    "; keep machine agent overrides in ~/.opencode/opencode.json[c], "
    "project settings in .opencode/opencode.json[c], and extra instructions "
    "in user-owned files listed in instructions[]; restore the shipped agent before retrying"
)


def managed_agent_records(manifest: dict[str, object] | None) -> dict[str, str]:
    if not manifest:
        return {}
    value = manifest.get("agent_files", {})
    if not isinstance(value, dict) or not all(isinstance(k, str) and isinstance(v, str) for k, v in value.items()):
        raise InstallerError("existing installer manifest has invalid agent file records")
    return value  # type: ignore[return-value]


def valid_release_records(value: object) -> bool:
    return isinstance(value, dict) and len(value) <= MAX_TRANSACTION_FILES and all(
        isinstance(version, str) and VERSION_RE.fullmatch(version)
        and isinstance(records, dict) and len(records) <= MAX_TRANSACTION_FILES
        and all(isinstance(path, str) and isinstance(digest, str) and SHA256_RE.fullmatch(digest)
                for path, digest in records.items())
        for version, records in value.items()
    )


def retained_release_records(manifest: dict[str, object] | None) -> dict[str, dict[str, str]]:
    """Release trees an older installer kept for running sessions.

    No release is retained (CD-0257 D1), so the next committed transaction
    removes every tree such a manifest still records.
    """
    value = manifest.get("retained_releases", {}) if manifest else {}
    if not valid_release_records(value):
        raise InstallerError("existing installer manifest has invalid retained release records")
    return value  # type: ignore[return-value]


TRANSACTION_PARENT = ".concord-transactions"
MAX_TRANSACTION_JOURNAL_BYTES = 1024 * 1024
MAX_TRANSACTION_FILES = 4096
TRANSACTION_PHASES = (
    "staged",
    "candidate_upgrade_started",
    "version_activated",
    "agents_swapped",
    "adapter_swapped",
    "launcher_swapped",
    "config_swapped",
    "manifest_committed",
    "cleanup",
    "rollback",
)


def fsync_tree(root: Path) -> None:
    for path in sorted(root.rglob("*"), key=lambda value: len(value.parts), reverse=True):
        if path.is_file() and not path.is_symlink():
            descriptor = os.open(path, os.O_RDONLY)
            try:
                os.fsync(descriptor)
            finally:
                os.close(descriptor)
        elif path.is_dir() and not path.is_symlink():
            fsync_directory(path)
    fsync_directory(root)


def durable_copy_tree(source: Path, destination: Path) -> None:
    if destination.exists():
        raise InstallerError(f"staging destination already exists: {destination}")
    shutil.copytree(source, destination, symlinks=False)
    fsync_tree(destination)
    fsync_directory(destination.parent)


def copy_tree_if_present(source: Path, destination: Path) -> None:
    """Mirror durable_copy_tree for optional directories that may be absent.

    The archive for a minimal Concord release does not have to ship skills,
    instructions, or agents; the corpus is part of CD-0063, but the surface
    itself ships empty under CD-0043 D3. Writing the loop three times when
    every branch is the same `if source.exists()` copy would let one copy
    drift from another, so the loop lives here.
    """
    if not source.exists():
        return
    if destination.exists():
        raise InstallerError(f"staging destination already exists: {destination}")
    shutil.copytree(source, destination, symlinks=False)
    fsync_tree(destination)
    fsync_directory(destination.parent)


def replace_durable(source: Path, destination: Path) -> None:
    """Rename across directories, persisting both directory entries."""
    os.replace(source, destination)
    fsync_directory(source.parent)
    if source.parent != destination.parent:
        fsync_directory(destination.parent)


def file_state(path: Path) -> dict[str, object]:
    if not path.exists() and not path.is_symlink():
        return {"exists": False}
    if path.is_symlink():
        return {"exists": True, "kind": "symlink", "target": os.readlink(path)}
    if not path.is_file():
        raise InstallerError(f"managed target is not a regular file: {path}")
    return {"exists": True, "kind": "file", "sha256": sha256(path)}


def state_matches(path: Path, expected: dict[str, object]) -> bool:
    actual = file_state(path)
    if not expected.get("exists"):
        return not actual.get("exists")
    if expected.get("kind") == "symlink":
        return actual == expected
    return actual.get("kind") == "file" and actual.get("sha256") == expected.get("sha256")


def capture_file(path: Path, backup: Path, label: str) -> dict[str, object]:
    state = file_state(path)
    if not state.get("exists"):
        return {"exists": False, "backup": None}
    if state.get("kind") != "file":
        raise InstallerError(f"refusing transaction over symlinked or non-file {label}: {path}")
    ensure_directory(backup.parent, mode=0o700)
    shutil.copy2(path, backup)
    os.chmod(backup, 0o600)
    with backup.open("rb") as stream:
        os.fsync(stream.fileno())
    fsync_directory(backup.parent)
    return {**state, "backup": str(backup.name)}


def current_manifest_state(paths: Paths) -> dict[str, object]:
    return file_state(paths.data_root / MANIFEST_NAME)


def version_matches(root: Path, records: dict[str, str] | None, *, allow_missing: bool = False) -> bool:
    if records is None:
        return not root.exists() and not root.is_symlink()
    if not root.exists() or root.is_symlink():
        return False
    try:
        validate_owned_tree(root, records, allow_missing=allow_missing)
    except InstallerError:
        return False
    return True


def journal_path(transaction_root: Path) -> Path:
    return transaction_root / "journal.json"


def write_journal(transaction_root: Path, journal: dict[str, object]) -> None:
    payload = (json.dumps(journal, indent=2, sort_keys=True) + "\n").encode("utf-8")
    if len(payload) > MAX_TRANSACTION_JOURNAL_BYTES:
        raise InstallerError("transaction journal exceeds the bounded 1 MiB recovery limit")
    write_atomic(journal_path(transaction_root), payload)


def advance_phase(transaction_root: Path, journal: dict[str, object], phase: str) -> None:
    journal["phase"] = phase
    write_journal(transaction_root, journal)
    if os.environ.get("CONCORD_INSTALLER_STOP_AFTER_PHASE") == phase:
        os._exit(97)


def validate_transaction(journal: dict[str, object], transaction_root: Path, paths: Paths) -> None:
    required = {
        "schema",
        "operation",
        "phase",
        "old_version",
        "new_version",
        "activation_version",
        "cleanup_version",
        "cleanup_records",
        "old_version_records",
        "new_version_records",
        "old_adapter",
        "new_adapter",
        "old_agents",
        "new_agents",
        "old_config",
        "new_config",
        "old_launcher",
        "new_launcher",
        "old_stable_root",
        "new_stable_root",
        "old_manifest",
        "new_manifest",
        "targets",
        "backup_dir",
        "stage_dir",
        "version_backup",
        "live_version_backup",
    }
    optional = {"candidate_upgrade_complete", "cleanup_candidates"}
    if set(journal) - required - optional or required - set(journal) or journal.get("schema") != 1:
        raise InstallerError(f"refusing malformed transaction journal {journal_path(transaction_root)}")
    if journal.get("candidate_upgrade_complete") is not None and not isinstance(journal.get("candidate_upgrade_complete"), bool):
        raise InstallerError(f"refusing malformed candidate-upgrade flag {journal_path(transaction_root)}")
    if journal.get("operation") not in ("install", "repair", "uninstall") or journal.get("phase") not in TRANSACTION_PHASES:
        raise InstallerError(f"refusing malformed transaction journal {journal_path(transaction_root)}")
    for key in ("old_version", "new_version", "activation_version", "cleanup_version"):
        value = journal.get(key)
        if value is not None and (not isinstance(value, str) or not VERSION_RE.fullmatch(value)):
            raise InstallerError(f"refusing malformed transaction version in {journal_path(transaction_root)}")
    if journal.get("operation") in ("install", "repair") and not isinstance(journal.get("new_version_records"), dict):
        raise InstallerError(f"refusing malformed transaction records {journal_path(transaction_root)}")
    if journal.get("operation") == "uninstall" and journal.get("new_version_records") is not None:
        raise InstallerError(f"refusing malformed uninstall transaction {journal_path(transaction_root)}")
    if journal.get("backup_dir") != "backup" or journal.get("stage_dir") != "stage" or journal.get("version_backup") != "backup/version" or journal.get("live_version_backup") != "backup/live-version":
        raise InstallerError(f"refusing redirected transaction backup locator {journal_path(transaction_root)}")
    for field in ("old_version_records", "new_version_records", "cleanup_records"):
        records = journal.get(field)
        if records is None:
            continue
        if not isinstance(records, dict):
            raise InstallerError(f"refusing malformed transaction records {journal_path(transaction_root)}")
        if len(records) > MAX_TRANSACTION_FILES:
            raise InstallerError(f"refusing oversized transaction records {journal_path(transaction_root)}")
        record_root = paths.data_root / str(journal.get("activation_version"))
        if field == "cleanup_records":
            record_root = paths.data_root / str(journal.get("cleanup_version"))
        for relative, digest in records.items():
            if not isinstance(relative, str) or not isinstance(digest, str) or not SHA256_RE.fullmatch(digest):
                raise InstallerError(f"refusing malformed transaction file record {journal_path(transaction_root)}")
            safe_relative_target(record_root, relative, "transaction file")
    candidates = journal.get("cleanup_candidates")
    if candidates is not None:
        if not valid_release_records(candidates) or set(candidates) & {
            journal.get("new_version"), journal.get("activation_version")
        }:
            raise InstallerError(f"refusing malformed transaction cleanup candidates {journal_path(transaction_root)}")
        for version, records in candidates.items():
            for relative in records:
                safe_relative_target(paths.data_root / version, relative, "transaction file")
    old_adapter = journal.get("old_adapter")
    if not isinstance(old_adapter, dict) or not set(old_adapter) <= set(ADAPTER_FILES + RETIRED_ADAPTER_FILES):
        raise InstallerError(f"refusing malformed transaction adapter records {journal_path(transaction_root)}")
    for name, state in old_adapter.items():
        if not isinstance(state, dict) or not isinstance(state.get("exists"), bool):
            raise InstallerError(f"refusing malformed transaction adapter state {journal_path(transaction_root)}")
        if state["exists"] and (state.get("kind") != "file" or not isinstance(state.get("sha256"), str) or not SHA256_RE.fullmatch(state["sha256"])):
            raise InstallerError(f"refusing malformed transaction adapter state {journal_path(transaction_root)}")
        if state["exists"] and state.get("backup") != f"{name}":
            raise InstallerError(f"refusing malformed transaction adapter backup {journal_path(transaction_root)}")
    new_adapter = journal.get("new_adapter")
    if new_adapter is not None and (
        not isinstance(new_adapter, dict)
        or not set(new_adapter) <= set(old_adapter)
        or not all(isinstance(value, str) and SHA256_RE.fullmatch(value) for value in new_adapter.values())
    ):
        raise InstallerError(f"refusing malformed transaction adapter targets {journal_path(transaction_root)}")
    old_agents = journal.get("old_agents")
    if not isinstance(old_agents, dict):
        raise InstallerError(f"refusing malformed transaction agent records {journal_path(transaction_root)}")
    if len(old_agents) > MAX_TRANSACTION_FILES:
        raise InstallerError(f"refusing oversized transaction agent records {journal_path(transaction_root)}")
    for name, state in old_agents.items():
        if not isinstance(name, str) or not isinstance(state, dict) or not isinstance(state.get("exists"), bool):
            raise InstallerError(f"refusing malformed transaction agent state {journal_path(transaction_root)}")
        if state["exists"] and (state.get("kind") != "file" or not isinstance(state.get("sha256"), str) or not SHA256_RE.fullmatch(state["sha256"])):
            raise InstallerError(f"refusing malformed transaction agent state {journal_path(transaction_root)}")
        if state["exists"] and state.get("backup") != name:
            raise InstallerError(f"refusing malformed transaction agent backup {journal_path(transaction_root)}")
        safe_relative_target(paths.agents_dir, name, "transaction agent")
    new_agents = journal.get("new_agents")
    if new_agents is not None and (
        not isinstance(new_agents, dict)
        or not all(isinstance(name, str) for name in new_agents)
        or not all(isinstance(value, str) and SHA256_RE.fullmatch(value) for value in new_agents.values())
    ):
        raise InstallerError(f"refusing malformed transaction agent targets {journal_path(transaction_root)}")
    for relative in ("stage", "backup"):
        safe_relative_target(transaction_root.parent, transaction_root.name + "/" + relative, "transaction")
    targets = journal.get("targets")
    if not isinstance(targets, dict) or set(targets) != {"version", "adapters", "agents", "launcher", "config", "manifest", "stable_root"}:
        raise InstallerError(f"refusing malformed transaction targets {journal_path(transaction_root)}")
    if targets.get("config") != str(paths.config_file.resolve(strict=False)):
        raise InstallerError(f"refusing redirected transaction config target {journal_path(transaction_root)}")
    if targets.get("launcher") != str(paths.launcher):
        raise InstallerError(f"refusing redirected transaction launcher target {journal_path(transaction_root)}")
    if targets.get("stable_root") != str(paths.stable_root):
        raise InstallerError(f"refusing redirected transaction stable root target {journal_path(transaction_root)}")
    if not isinstance(targets.get("agents"), list):
        raise InstallerError(f"refusing malformed transaction agents target {journal_path(transaction_root)}")
    activation = journal.get("activation_version")
    if not isinstance(activation, str) or targets.get("version") != str((paths.data_root / activation).resolve(strict=False)):
        raise InstallerError(f"refusing redirected transaction version target {journal_path(transaction_root)}")
    old_stable_root = journal.get("old_stable_root")
    if not isinstance(old_stable_root, dict) or not isinstance(old_stable_root.get("exists"), bool):
        raise InstallerError(f"refusing malformed transaction stable root state {journal_path(transaction_root)}")
    if old_stable_root.get("exists") and (
        old_stable_root.get("kind") != "symlink" or not isinstance(old_stable_root.get("target"), str)
    ):
        raise InstallerError(f"refusing malformed transaction stable root state {journal_path(transaction_root)}")
    new_stable_root = journal.get("new_stable_root")
    if not isinstance(new_stable_root, dict) or not isinstance(new_stable_root.get("exists"), bool):
        raise InstallerError(f"refusing malformed transaction stable root target {journal_path(transaction_root)}")
    if new_stable_root.get("exists") and (
        new_stable_root.get("kind") != "symlink" or not isinstance(new_stable_root.get("target"), str)
    ):
        raise InstallerError(f"refusing malformed transaction stable root target {journal_path(transaction_root)}")


def make_transaction(
    paths: Paths,
    operation: str,
    old_manifest: dict[str, object] | None,
    new_version: str | None,
    stage_source: Path | None,
    new_version_records: dict[str, str] | None,
    new_adapter: dict[str, str] | None,
    new_agents: dict[str, str] | None,
    new_config: str | None,
    new_manifest_bytes: bytes | None,
) -> tuple[Path, dict[str, object]]:
    """Stage a transaction and write its first durable journal."""
    ensure_directory(paths.data_root)
    parent = paths.data_root / TRANSACTION_PARENT
    if parent.exists() and parent.is_symlink():
        raise InstallerError(f"refusing symlinked transaction directory {parent}")
    ensure_directory(parent, mode=0o700)
    os.chmod(parent, 0o700)
    transaction_root = parent / uuid.uuid4().hex
    backup = transaction_root / "backup"
    stage = transaction_root / "stage"
    ensure_directory(transaction_root, mode=0o700)
    ensure_directory(backup, mode=0o700)
    ensure_directory(stage, mode=0o700)
    if stage_source is not None:
        durable_copy_tree(stage_source, stage / "version")
        if not isinstance(new_version_records, dict) or file_records(stage / "version", list(new_version_records)) != new_version_records:
            raise InstallerError("staged version files failed hash verification")
        if len(new_version_records) > MAX_TRANSACTION_FILES:
            raise InstallerError("staged version contains too many managed files")
    if new_config is not None:
        write_atomic(stage / "config", new_config.encode("utf-8"))
    if new_manifest_bytes is not None:
        write_atomic(stage / "manifest", new_manifest_bytes)

    old_version = old_manifest.get("version") if old_manifest else None
    old_records = old_manifest.get("version_files", {}) if old_manifest else None
    activation_version = new_version if operation in ("install", "repair") else old_version
    activation_old_records = old_records if activation_version == old_version else None
    activation_root = paths.data_root / str(activation_version) if activation_version else paths.data_root / "unused"
    version_backup = backup / "version"
    if operation == "repair":
        # The deployment converges to the staged release, so the activation
        # check names the staged records: known files may be absent (that is
        # what repair restores) while unknown or modified files still refuse.
        if not isinstance(new_version_records, dict):
            raise InstallerError("repair requires staged version records")
        validate_owned_tree(activation_root, new_version_records, allow_missing=True)
        durable_copy_tree(activation_root, version_backup)
    elif activation_old_records is not None:
        if not isinstance(activation_old_records, dict):
            raise InstallerError("existing manifest has invalid version records")
        validate_owned_tree(activation_root, activation_old_records)
        durable_copy_tree(activation_root, version_backup)
    elif operation == "uninstall":
        raise InstallerError("cannot uninstall without a managed version directory")
    cleanup_candidates = {
        version: records
        for version, records in retained_release_records(old_manifest).items()
        if version not in (old_version, new_version)
    }
    for version, records in cleanup_candidates.items():
        validate_owned_tree(paths.data_root / version, records, allow_missing=True)
    adapter_records = managed_adapter_records(old_manifest)
    adapter_slots = sorted(adapter_records)
    old_adapter: dict[str, object] = {}
    for name in adapter_slots:
        state = capture_file(paths.tools_dir / name, backup / "adapter" / name, f"adapter {name}")
        if state.get("exists") and state.get("sha256") != adapter_records[name]:
            raise InstallerError(f"refusing to remove modified managed adapter file {paths.tools_dir / name}")
        old_adapter[name] = state
    # Capture only agent paths this transaction owns or will write. A broad
    # concord-*.md snapshot would give uninstall deletion authority over
    # operator-authored primary agents that the manifest never managed.
    old_agents: dict[str, object] = {}
    managed_agents = managed_agent_records(old_manifest)
    agent_names = set(managed_agents)
    if isinstance(new_agents, dict):
        agent_names.update(new_agents)
    for name in sorted(agent_names):
        target = paths.agents_dir / name
        if target.exists() or target.is_symlink():
            expected = managed_agents.get(name)
            if expected is None:
                staged_agents = new_agents if isinstance(new_agents, dict) else {}
                if operation == "repair" and target.is_file() and staged_agents.get(name) == sha256(target):
                    # An incomplete deployment placed the file; the stale
                    # manifest predates it. Content matching the release owns
                    # the slot, so the transaction adopts rather than refuses.
                    pass
                else:
                    raise InstallerError(f"refusing to overwrite user-authored agent file {target}")
            if expected is not None and (not target.is_file() or sha256(target) != expected):
                raise InstallerError(f"refusing to overwrite modified managed agent file {target}{AGENT_CUSTOMIZATION_GUIDANCE}")
        old_agents[name] = capture_file(
            target,
            backup / "agents" / name,
            f"agent {name}",
        )
    old_config = capture_file(paths.config_file, backup / "config", "OpenCode config")
    old_manifest_state = capture_file(paths.data_root / MANIFEST_NAME, backup / "manifest", "installer manifest")
    old_launcher = file_state(paths.launcher)
    if old_launcher.get("exists") and old_launcher.get("kind") != "symlink":
        raise InstallerError(f"refusing transaction over user-authored launcher {paths.launcher}")
    old_stable_root = file_state(paths.stable_root)
    if old_stable_root.get("exists") and old_stable_root.get("kind") != "symlink":
        raise InstallerError(f"refusing transaction over unmanaged stable root {paths.stable_root}")
    new_config_state = {"exists": new_config is not None, "kind": "file", "sha256": sha256(stage / "config")} if new_config is not None else {"exists": False}
    new_manifest_state = {"exists": new_manifest_bytes is not None, "kind": "file", "sha256": sha256(stage / "manifest")} if new_manifest_bytes is not None else {"exists": False}
    new_launcher_state = {"exists": True, "kind": "symlink", "target": str((paths.data_root / str(new_version) / "bin" / "concord").resolve())} if operation in ("install", "repair") else {"exists": False}
    # The uninstall branch records what apply_stable_root will produce: a
    # removal when the current symlink points inside the data root, a no-op
    # otherwise. verify_states compares the journal entry against the on-disk
    # state, so the recorded target must match what apply actually leaves.
    if operation in ("install", "repair"):
        new_stable_root_state = {"exists": True, "kind": "symlink", "target": str((paths.data_root / str(new_version)).resolve())}
    elif old_stable_root.get("exists") and _stable_root_targets_inside_data_root(paths.stable_root, paths.data_root):
        new_stable_root_state = {"exists": False}
    else:
        new_stable_root_state = old_stable_root
    journal: dict[str, object] = {
        "schema": 1,
        "operation": operation,
        "phase": "staged",
        "old_version": old_version,
        "new_version": new_version,
        "activation_version": activation_version,
        "cleanup_version": old_version if operation in ("install", "repair") and old_version != new_version else None,
        "cleanup_records": old_records if operation in ("install", "repair") and old_version != new_version else None,
        "old_version_records": activation_old_records,
        "new_version_records": new_version_records,
        "old_adapter": old_adapter,
        "new_adapter": new_adapter,
        "old_agents": old_agents,
        "new_agents": new_agents,
        "old_config": old_config,
        "new_config": new_config_state,
        "old_launcher": old_launcher,
        "new_launcher": new_launcher_state,
        "old_stable_root": old_stable_root,
        "new_stable_root": new_stable_root_state,
        "old_manifest": old_manifest_state,
        "new_manifest": new_manifest_state,
        "backup_dir": "backup",
        "stage_dir": "stage",
        "version_backup": "backup/version",
        "live_version_backup": "backup/live-version",
        "targets": {
            "version": str(activation_root.resolve(strict=False)),
            "adapters": [str((paths.tools_dir / name).resolve(strict=False)) for name in adapter_slots],
            "agents": [str(paths.agents_dir)],
            "launcher": str(paths.launcher),
            "config": str(paths.config_file.resolve(strict=False)),
            "manifest": str((paths.data_root / MANIFEST_NAME).resolve(strict=False)),
            "stable_root": str(paths.stable_root),
        },
    }
    if cleanup_candidates:
        journal["cleanup_candidates"] = cleanup_candidates
    write_journal(transaction_root, journal)
    fsync_directory(parent)
    if os.environ.get("CONCORD_INSTALLER_STOP_AFTER_PHASE") == "staged":
        os._exit(97)
    return transaction_root, journal


def apply_version(transaction_root: Path, journal: dict[str, object], paths: Paths) -> None:
    """Place the activation version and swap the stable root.

    The placement is idempotent inside its own phase (CON-807): a crash
    after the new tree landed leaves the live-version backup in place, and
    a forward recovery re-running this step recognizes the placed records
    instead of refusing on the surviving backup. The staged tree is moved
    at most once; a re-run verifies the placed target against the records
    the journal staged.
    """
    version = journal["activation_version"]
    if not isinstance(version, str):
        raise InstallerError("transaction has no activation version")
    target = paths.data_root / version
    live = transaction_root / "backup" / "live-version"
    staged = transaction_root / "stage" / "version"
    records = journal.get("new_version_records") if journal["operation"] in ("install", "repair") else None
    already_placed = not staged.exists() and isinstance(records, dict) and version_matches(target, records)
    if (target.exists() or target.is_symlink()) and not already_placed:
        if live.exists() or live.is_symlink():
            if not (isinstance(records, dict) and version_matches(target, records)):
                raise InstallerError("transaction live version backup already exists")
        else:
            replace_durable(target, live)
    if journal["operation"] in ("install", "repair"):
        if staged.exists():
            replace_durable(staged, target)
        elif not (isinstance(records, dict) and version_matches(target, records)):
            raise InstallerError("transaction stage is absent and the placed version does not match its records")
    apply_stable_root(transaction_root, journal, paths)


def _stable_root_targets_inside_data_root(target: Path, data_root: Path) -> bool:
    """Whether a stable_root symlink points inside the data root.

    A symlink that escaped the data root cannot have been placed by a Concord
    installation; removing it would clobber an unrelated path. Relative links
    resolve against the symlink's parent so the comparison uses absolute paths.
    """
    link_target = Path(os.readlink(target))
    if not link_target.is_absolute():
        link_target = (target.parent / link_target).resolve()
    return link_target == data_root or data_root in link_target.parents


def apply_stable_root(transaction_root: Path, journal: dict[str, object], paths: Paths) -> None:
    """Maintain paths.stable_root as a symlink to the activation version.

    Projects embed this path so they survive upgrades without rewriting their
    configuration. Replacement uses a temp symlink beside the target so the
    change is atomic; removal is the symmetric path for uninstall and only
    fires when the existing symlink targets inside the data root.
    """
    target = paths.stable_root
    if journal["operation"] in ("install", "repair"):
        new_version = journal["new_version"]
        if not isinstance(new_version, str):
            raise InstallerError("transaction has no new version")
        link_target = (paths.data_root / new_version).resolve()
        temporary = target.parent / f".concord-stable-{transaction_root.name}"
        if temporary.exists() or temporary.is_symlink():
            temporary.unlink()
        temporary.symlink_to(link_target)
        replace_durable(temporary, target)
    elif target.is_symlink():
        if not _stable_root_targets_inside_data_root(target, paths.data_root):
            return
        target.unlink()
        fsync_directory(target.parent)
    elif target.exists():
        target.unlink()
        fsync_directory(target.parent)


def apply_agents(transaction_root: Path, journal: dict[str, object], paths: Paths) -> None:
    """Place central agent definitions from the version tree or remove them.

    Central visibility is the only mechanism projects have to invoke a Concord
    lane, which is why the file lives outside the version tree: a project
    dispatch reads ~/.config/opencode/agents/<name>.md, not a versioned path.
    Apply mirrors apply_adapters so an upgrade leaves an existing project
    pointing at the new file content without rewriting the project itself.
    The set is dynamic, so install iterates new_agents and uninstall iterates
    old_agents (the snapshot the transaction captured).
    """
    touched = False
    if journal["operation"] in ("install", "repair"):
        new_agents = journal.get("new_agents") or {}
        if not isinstance(new_agents, dict):
            raise InstallerError("transaction has malformed agent targets")
        old_agents = journal.get("old_agents") or {}
        if not isinstance(old_agents, dict):
            raise InstallerError("transaction has malformed agent records")
        for name, state in old_agents.items():
            if name in new_agents:
                continue
            if not isinstance(name, str) or not isinstance(state, dict):
                raise InstallerError("transaction has malformed agent record")
            target = paths.agents_dir / name
            if not target.exists() and not target.is_symlink():
                # A replayed transaction during forward recovery reaches
                # this step with the removal already done; a target that is
                # absent cannot conflict, and the transaction was going to
                # remove it anyway.
                continue
            if not state_matches(target, state):
                raise InstallerError(f"transaction conflict at agent {name}; refusing removal")
            if target.exists() or target.is_symlink():
                target.unlink()
                touched = True
        version = journal["new_version"]
        if not isinstance(version, str):
            raise InstallerError("transaction has no new version")
        for name, digest in new_agents.items():
            if not isinstance(name, str) or not isinstance(digest, str) or not SHA256_RE.fullmatch(digest):
                raise InstallerError("transaction has malformed agent target record")
            source = paths.data_root / str(version) / "agents" / name
            if not source.is_file():
                raise InstallerError(f"version tree is missing agent source {source}")
            write_atomic(paths.agents_dir / name, source.read_bytes())
            touched = True
    else:
        old_agents = journal.get("old_agents") or {}
        if not isinstance(old_agents, dict):
            raise InstallerError("transaction has malformed agent records")
        for name in old_agents:
            if not isinstance(name, str):
                raise InstallerError("transaction has malformed agent record")
            target = paths.agents_dir / name
            if target.exists() or target.is_symlink():
                target.unlink()
                touched = True
    if touched and paths.agents_dir.exists():
        fsync_directory(paths.agents_dir)


def apply_adapters(transaction_root: Path, journal: dict[str, object], paths: Paths) -> None:
    for name in journal_adapter_slots(journal):
        target = paths.tools_dir / name
        if target.exists() or target.is_symlink():
            if not state_matches(target, journal["old_adapter"][name]):
                raise InstallerError(f"transaction conflict at adapter {name}")
            target.unlink()
    if paths.tools_dir.exists():
        fsync_directory(paths.tools_dir)


def retire_legacy_adapters(journal: dict[str, object], paths: Paths) -> None:
    """Converge an interrupted old activation without placing adapter files."""
    new_adapter = journal.get("new_adapter")
    if not isinstance(new_adapter, dict) or not new_adapter:
        return
    # The old swap could have stopped within its per-file writes, before
    # advancing past agents_swapped. Earlier phases could not have placed one.
    may_have_swapped = journal["phase"] not in {"staged", "version_activated"}
    touched = False
    for name in journal_adapter_slots(journal):
        target = paths.tools_dir / name
        if not target.exists() and not target.is_symlink():
            continue
        old = journal["old_adapter"][name]
        digest = new_adapter.get(name) if may_have_swapped else None
        new = {"exists": True, "kind": "file", "sha256": digest} if digest else {"exists": False}
        if not state_matches(target, old) and not state_matches(target, new):
            raise InstallerError(f"transaction conflict at adapter {name}")
        target.unlink()
        touched = True
    if touched:
        fsync_directory(paths.tools_dir)


def apply_launcher(transaction_root: Path, journal: dict[str, object], paths: Paths) -> None:
    target = paths.launcher
    if journal["operation"] in ("install", "repair"):
        # Preflight only proves the bin dir is on PATH; a PATH entry can name
        # a directory that does not exist yet, and a fresh HOME has exactly
        # that shape. Create it before the symlink needs a parent (#936).
        ensure_directory(paths.bin_dir)
        version = journal["new_version"]
        temporary = paths.bin_dir / f".concord-link-{transaction_root.name}"
        if temporary.exists() or temporary.is_symlink():
            temporary.unlink()
        temporary.symlink_to((paths.data_root / str(version) / "bin" / "concord").resolve())
        replace_durable(temporary, target)
    elif target.exists() or target.is_symlink():
        target.unlink()
        fsync_directory(paths.bin_dir)


def config_registers_entry(text: str, paths: Paths) -> bool:
    parsed = jsonc_data(text)
    return isinstance(parsed, dict) and any(
        is_plugin_entry(item, plugin_entry_path(paths))
        for item in (parsed.get("plugins") if isinstance(parsed.get("plugins"), list) else [])
    )


def converge_adapter_entry(paths: Paths, release: Path) -> None:
    source = release / "adapter/opencode/release-entry.ts"
    if not source.is_file() or source.is_symlink():
        raise InstallerError(f"config registers {paths.adapter_entry}, but active release has no entry file {source}")
    if paths.adapter_entry.is_symlink():
        raise InstallerError(f"refusing symlinked adapter entry directory {paths.adapter_entry}")
    target = paths.adapter_entry / "index.ts"
    if target.is_symlink() or (target.exists() and not target.is_file()):
        raise InstallerError(f"refusing non-regular adapter entry {target}")
    content = source.read_bytes()
    if not target.is_file() or target.read_bytes() != content:
        write_atomic(target, content)


def verify_adapter_entry(paths: Paths, release: Path, text: str) -> None:
    if not config_registers_entry(text, paths):
        return
    source = release / "adapter/opencode/release-entry.ts"
    target = paths.adapter_entry / "index.ts"
    if not source.is_file() or source.is_symlink():
        raise InstallerError(f"config registers {paths.adapter_entry}, but active release has no entry file {source}")
    if paths.adapter_entry.is_symlink() or target.is_symlink() or not target.is_file() or target.read_bytes() != source.read_bytes():
        raise InstallerError(f"registered adapter entry {target} is missing or differs from active release {source}")


def adapter_entry_intact(paths: Paths, release: Path) -> bool:
    if not paths.config_file.is_file():
        return True
    try:
        verify_adapter_entry(paths, release, paths.config_file.read_text(encoding="utf-8"))
    except InstallerError:
        return False
    return True


def apply_config(transaction_root: Path, journal: dict[str, object], paths: Paths) -> None:
    target = paths.config_file
    if journal["new_config"]["exists"]:
        content = (transaction_root / "stage" / "config").read_bytes()
        if config_registers_entry(content.decode("utf-8"), paths):
            converge_adapter_entry(paths, paths.data_root / str(journal["activation_version"]))
        if target.is_file() and not target.is_symlink() and target.read_bytes() == content:
            return
        write_atomic(target, content)
    elif target.exists() or target.is_symlink():
        target.unlink()
        fsync_directory(target.parent)


def apply_manifest(transaction_root: Path, journal: dict[str, object], paths: Paths) -> None:
    target = paths.data_root / MANIFEST_NAME
    if journal["new_manifest"]["exists"]:
        write_atomic(target, (transaction_root / "stage" / "manifest").read_bytes())
    elif target.exists() or target.is_symlink():
        target.unlink()
        fsync_directory(target.parent)


def restore_file(path: Path, state: dict[str, object], transaction_root: Path, backup_name: str) -> None:
    if state.get("exists"):
        backup = transaction_root / "backup" / backup_name
        write_atomic(path, backup.read_bytes())
    elif path.exists() or path.is_symlink():
        path.unlink()
        fsync_directory(path.parent)


def restore_launcher(paths: Paths, state: dict[str, object]) -> None:
    removed = False
    if paths.launcher.exists() or paths.launcher.is_symlink():
        paths.launcher.unlink()
        removed = True
    if state.get("exists"):
        ensure_directory(paths.bin_dir)
        temporary = paths.bin_dir / f".concord-restore-{os.getpid()}"
        temporary.symlink_to(state["target"])
        replace_durable(temporary, paths.launcher)
    elif removed:
        fsync_directory(paths.bin_dir)


def restore_stable_root(paths: Paths, state: dict[str, object]) -> None:
    """Restore the stable_root symlink to its pre-transaction state.

    Symmetric with restore_launcher: a no-op removal, or a temp symlink beside
    the target replaced via os.replace so a crash leaves one of two valid
    pointers. The preflight refuses any non-symlink at paths.stable_root, so a
    managed state here can only be absent or a symlink pointing at a version
    directory.
    """
    removed = False
    if paths.stable_root.exists() or paths.stable_root.is_symlink():
        paths.stable_root.unlink()
        removed = True
    if state.get("exists"):
        ensure_directory(paths.data_root)
        temporary = paths.data_root / f".concord-stable-restore-{os.getpid()}"
        temporary.symlink_to(state["target"])
        replace_durable(temporary, paths.stable_root)
    elif removed:
        fsync_directory(paths.data_root)


def rollback_version(transaction_root: Path, journal: dict[str, object], paths: Paths) -> None:
    version = journal["activation_version"]
    if not isinstance(version, str):
        return
    target = paths.data_root / version
    live = transaction_root / "backup" / "live-version"
    old_records = journal["old_version_records"]
    new_records = journal["new_version_records"]
    if live.exists():
        if target.exists():
            if not version_matches(target, new_records if journal["operation"] in ("install", "repair") else None, allow_missing=journal["operation"] == "repair"):
                raise InstallerError(f"transaction conflict at {target}; refusing rollback")
            shutil.rmtree(target)
        replace_durable(live, target)
    elif journal["operation"] in ("install", "repair"):
        if target.exists() and not version_matches(target, old_records) and not version_matches(target, new_records):
            raise InstallerError(f"transaction conflict at {target}; refusing rollback")
        if version_matches(target, new_records) and not version_matches(target, old_records):
            shutil.rmtree(target)
            fsync_directory(paths.data_root)
        if old_records is not None and not version_matches(target, old_records):
            durable_copy_tree(transaction_root / "backup" / "version", target)
    elif not version_matches(target, old_records):
        durable_copy_tree(transaction_root / "backup" / "version", target)


def verify_states(journal: dict[str, object], paths: Paths, committed: bool) -> None:
    operation = journal["operation"]
    if committed:
        version = journal["new_version"]
        records = journal["new_version_records"]
        if operation in ("install", "repair") and not version_matches(paths.data_root / str(version), records):
            raise InstallerError("transaction conflict: new version data is not intact")
        if operation == "uninstall" and journal["activation_version"] and (paths.data_root / str(journal["activation_version"])).exists():
            raise InstallerError("transaction conflict: uninstalled version data reappeared")
        agents_expected = journal.get("new_agents") or {}
        launcher_expected = journal["new_launcher"]
        config_expected = journal["new_config"]
        manifest_expected = journal["new_manifest"]
        stable_root_expected = journal.get("new_stable_root", {"exists": False})
    else:
        version = journal["activation_version"]
        records = journal["old_version_records"]
        # Repair starts from an incomplete deployment, so the pre-state it
        # rolls back to may itself lack recorded files.
        if records is not None and not version_matches(paths.data_root / str(version), records, allow_missing=operation == "repair"):
            raise InstallerError("transaction conflict: old version data is not intact")
        cleanup_version = journal.get("cleanup_version")
        cleanup_records = journal.get("cleanup_records")
        if isinstance(cleanup_version, str) and not version_matches(paths.data_root / cleanup_version, cleanup_records):
            raise InstallerError("transaction conflict: prior version data is not intact")
        adapter_expected = journal["old_adapter"]
        agents_expected = journal.get("old_agents") or {}
        launcher_expected = journal["old_launcher"]
        config_expected = journal["old_config"]
        manifest_expected = journal["old_manifest"]
        stable_root_expected = journal.get("old_stable_root", {"exists": False})
    for name in journal_adapter_slots(journal):
        if committed:
            expected = {"exists": False}
        else:
            expected = adapter_expected[name] if isinstance(adapter_expected, dict) and name in adapter_expected else {"exists": False}
        if not state_matches(paths.tools_dir / name, expected):
            raise InstallerError(f"transaction conflict at adapter {name}")
    # Agents are dynamic, so iterate over the union of expected names rather
    # than a static list. committed=True expects every name in new_agents;
    # committed=False expects every name in old_agents (the pre-transaction set).
    if committed:
        expected_agent_names = set(agents_expected) if isinstance(agents_expected, dict) else set()
        expected_digests = agents_expected if isinstance(agents_expected, dict) else {}
    else:
        expected_agent_names = set(agents_expected) if isinstance(agents_expected, dict) else set()
        expected_digests = {}
    for name in sorted(expected_agent_names):
        if committed:
            digest = expected_digests.get(name)
            expected_state = {"exists": True, "kind": "file", "sha256": digest} if digest else {"exists": False}
        else:
            state = agents_expected.get(name) if isinstance(agents_expected, dict) else None
            expected_state = state if isinstance(state, dict) else {"exists": False}
        if not state_matches(paths.agents_dir / name, expected_state):
            raise InstallerError(f"transaction conflict at agent {name}")
    if not state_matches(paths.launcher, launcher_expected):
        raise InstallerError("transaction conflict at launcher")
    if not state_matches(paths.stable_root, stable_root_expected):
        raise InstallerError("transaction conflict at stable root")
    if not state_matches(paths.config_file, config_expected):
        raise InstallerError("transaction conflict at OpenCode config")
    if not state_matches(paths.data_root / MANIFEST_NAME, manifest_expected):
            raise InstallerError("transaction conflict at installer manifest")
    if committed and paths.config_file.is_file() and operation in ("install", "repair"):
        verify_adapter_entry(paths, paths.data_root / str(journal["activation_version"]), paths.config_file.read_text(encoding="utf-8"))


def ensure_rollback_safe(journal: dict[str, object], paths: Paths) -> None:
    """Allow only states produced by this transaction or its original state."""
    old_adapter = journal["old_adapter"]
    new_adapter = journal["new_adapter"]
    for name in journal_adapter_slots(journal):
        old = old_adapter[name]
        digest = new_adapter.get(name) if isinstance(new_adapter, dict) else None
        new = {"exists": True, "kind": "file", "sha256": digest} if digest else {"exists": False}
        path = paths.tools_dir / name
        current = file_state(path)
        if current.get("exists") and not state_matches(path, old) and not state_matches(path, new):
            raise InstallerError(f"transaction conflict at adapter {name}; refusing rollback")
    old_agents = journal.get("old_agents") or {}
    new_agents = journal.get("new_agents") or {}
    if isinstance(old_agents, dict) and isinstance(new_agents, dict):
        candidate_names = set(old_agents) | set(new_agents)
        for name in candidate_names:
            old_state = old_agents.get(name) if isinstance(old_agents.get(name), dict) else {"exists": False}
            new_digest = new_agents.get(name)
            new_state = {"exists": True, "kind": "file", "sha256": new_digest} if isinstance(new_digest, str) else {"exists": False}
            path = paths.agents_dir / name
            current = file_state(path)
            if current.get("exists") and not state_matches(path, old_state) and not state_matches(path, new_state):
                raise InstallerError(f"transaction conflict at agent {name}; refusing rollback")
    current_launcher = file_state(paths.launcher)
    if current_launcher.get("exists") and not state_matches(paths.launcher, journal["old_launcher"]) and not state_matches(paths.launcher, journal["new_launcher"]):
        raise InstallerError("transaction conflict at launcher; refusing rollback")
    current_stable_root = file_state(paths.stable_root)
    if current_stable_root.get("exists") and not state_matches(paths.stable_root, journal["old_stable_root"]) and not state_matches(paths.stable_root, journal["new_stable_root"]):
        raise InstallerError("transaction conflict at stable root; refusing rollback")
    current_config = file_state(paths.config_file)
    if current_config.get("exists") and not state_matches(paths.config_file, journal["old_config"]) and not state_matches(paths.config_file, journal["new_config"]):
        raise InstallerError("transaction conflict at OpenCode config; refusing rollback")
    current_manifest = current_manifest_state(paths)
    if current_manifest.get("exists") and not state_matches(paths.data_root / MANIFEST_NAME, journal["old_manifest"]) and not state_matches(paths.data_root / MANIFEST_NAME, journal["new_manifest"]):
        raise InstallerError("transaction conflict at installer manifest; refusing rollback")
    version = journal["activation_version"]
    if isinstance(version, str):
        target = paths.data_root / version
        old_records = journal["old_version_records"]
        new_records = journal["new_version_records"]
        if target.exists() and not version_matches(target, old_records) and not version_matches(target, new_records):
            raise InstallerError(f"transaction conflict at version data {target}; refusing rollback")


def cleanup_transaction(transaction_root: Path, journal: dict[str, object], paths: Paths, remove_old_version: bool = True) -> None:
    # The data root is the maintenance lock's root and is never removed.
    if remove_old_version:
        upgraded = journal.get("operation") == "install" and journal.get("candidate_upgrade_complete") is True
        removals: dict[str, object] = {}
        if upgraded or journal.get("operation") in ("repair", "uninstall"):
            removals.update(journal.get("cleanup_candidates") or {})
        if upgraded and isinstance(journal.get("cleanup_version"), str):
            removals[str(journal["cleanup_version"])] = journal.get("cleanup_records")
        for version, records in sorted(removals.items()):
            root = paths.data_root / version
            if isinstance(records, dict) and (root.exists() or root.is_symlink()):
                validate_owned_tree(root, records, allow_missing=True)
                shutil.rmtree(root)
                fsync_directory(paths.data_root)
        if journal.get("operation") == "uninstall":
            unlink_worktrees_root(paths)
            if journal.get("phase") in {"manifest_committed", "cleanup"}:
                entry = paths.adapter_entry / "index.ts"
                if paths.adapter_entry.is_symlink() or entry.is_symlink():
                    raise InstallerError(f"refusing symlinked adapter entry {entry}")
                if entry.exists():
                    entry.unlink()
                    fsync_directory(paths.adapter_entry)
                try:
                    paths.adapter_entry.rmdir()
                    fsync_directory(paths.data_root)
                except OSError:
                    pass
    live = transaction_root / "backup" / "live-version"
    if live.exists() or live.is_symlink():
        live.unlink() if live.is_symlink() else shutil.rmtree(live)
    if transaction_root.exists():
        shutil.rmtree(transaction_root)
        fsync_directory(transaction_root.parent)
    try:
        transaction_root.parent.rmdir()
        fsync_directory(transaction_root.parent.parent)
    except OSError:
        pass
    for directory in (paths.tools_dir, paths.agents_dir, paths.bin_dir):
        try:
            directory.rmdir()
        except OSError:
            pass


# The forward-resume order after the version tree is in place. Each step is
# idempotent per file, so a crash inside a step re-runs it safely.
FORWARD_PHASE_STEPS: tuple[tuple[str, str, str], ...] = (
    ("version_activated", "agents_swapped", "apply_agents"),
    ("agents_swapped", "adapter_swapped", "apply_adapters"),
    ("adapter_swapped", "launcher_swapped", "apply_launcher"),
    ("launcher_swapped", "config_swapped", "apply_config"),
    ("config_swapped", "manifest_committed", "apply_manifest"),
)


def resume_forward(transaction_root: Path, journal: dict[str, object], paths: Paths) -> None:
    """Complete an activation transaction forward from its journal phase.

    After migration commits, rollback to the older release is forbidden.
    Each remaining swap is idempotent, and the walk advances the journal
    after each one.
    """
    retire_legacy_adapters(journal, paths)
    phase = journal["phase"]
    if phase in {"staged", "candidate_upgrade_started"}:
        apply_version(transaction_root, journal, paths)
        advance_phase(transaction_root, journal, "version_activated")
        phase = "version_activated"
    else:
        version = journal["new_version"]
        records = journal["new_version_records"]
        if not version_matches(paths.data_root / str(version), records):
            raise InstallerError(f"transaction conflict at {paths.data_root / str(version)}; refusing forward recovery")
        apply_stable_root(transaction_root, journal, paths)
    applies = {
        "apply_agents": apply_agents,
        "apply_adapters": apply_adapters,
        "apply_launcher": apply_launcher,
        "apply_config": apply_config,
        "apply_manifest": apply_manifest,
    }
    for current, target, name in FORWARD_PHASE_STEPS:
        if phase != current:
            continue
        applies[name](transaction_root, journal, paths)
        advance_phase(transaction_root, journal, target)
        phase = target
    verify_states(journal, paths, committed=True)
    advance_phase(transaction_root, journal, "cleanup")
    cleanup_transaction(transaction_root, journal, paths)
    link_worktrees_root(paths)


def run_candidate_upgrade(transaction_root: Path, journal: dict[str, object], paths: Paths) -> tuple[bool, bool, str]:
    descriptor = _maintenance_descriptor
    if descriptor is None:
        raise InstallerError("candidate upgrade requires the held maintenance lock")
    binary = transaction_root / "stage" / "version" / "bin" / "concord"
    if not binary.is_file():
        version = journal.get("new_version")
        records = journal.get("new_version_records")
        if not isinstance(version, str) or not isinstance(records, dict):
            raise InstallerError("candidate upgrade recovery has no valid version records")
        root = paths.data_root / version
        if not version_matches(root, records):
            raise InstallerError(f"candidate upgrade recovery cannot verify {root}")
        binary = root / "bin" / "concord"
    environment = {key: value for key, value in os.environ.items() if key != "CONCORD_DB_PATH"}
    environment["XDG_DATA_HOME"] = str(paths.data_home)
    try:
        result = subprocess.run(
            [str(binary), "upgrade"],
            input=json.dumps({"maintenance_fd": descriptor}).encode(),
            env=environment,
            pass_fds=(descriptor,),
            capture_output=True,
            check=False,
        )
    except OSError as error:
        # The candidate never started, so it committed nothing.
        return False, False, f"cannot start the candidate core {binary}: {error}"
    stdout = result.stdout.decode("utf-8", "replace").strip()
    stderr = result.stderr.decode("utf-8", "replace").strip()
    if result.returncode == 0:
        if stdout:
            print(stdout)
        return True, True, ""
    committed = True
    backup = ""
    try:
        report = json.loads(stdout)
        if (isinstance(report, dict) and isinstance(report.get("migration_committed"), bool)
                and isinstance(report.get("backup"), str)):
            committed = report["migration_committed"]
            backup = report["backup"]
    except (ValueError, TypeError):
        pass
    detail = stderr or f"candidate upgrade exited {result.returncode}"
    if backup:
        detail += f"; backup: {backup}"
    return False, committed, detail


def candidate_upgrade_failure(paths: Paths, detail: str) -> str:
    fence = maintenance_fence_path(paths)
    if fence.exists() or fence.is_symlink():
        state = f"the maintenance fence at {maintenance_fence_path(paths)} refuses calls until the operator removes it"
    else:
        state = "the candidate stopped before or after its fence; no maintenance fence remains"
    return f"candidate upgrade failed after a possible commit: {detail}; {state}"


def recover_transaction(transaction_root: Path, paths: Paths) -> None:
    if transaction_root.is_symlink() or journal_path(transaction_root).is_symlink():
        raise InstallerError(f"refusing symlinked transaction target {transaction_root}")
    try:
        journal = json.loads(journal_path(transaction_root).read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as error:
        raise InstallerError(f"cannot read transaction journal {journal_path(transaction_root)}: {error}") from error
    if not isinstance(journal, dict):
        raise InstallerError(f"refusing malformed transaction journal {journal_path(transaction_root)}")
    validate_transaction(journal, transaction_root, paths)
    phase = journal["phase"]
    new_manifest = journal["new_manifest"]
    current_manifest_state(paths)
    if phase == "candidate_upgrade_started":
        # The interrupted attempt's outcome is unknown, which counts as
        # committed: rerun once to finish it, then roll forward whatever the
        # rerun reports (CD-0257 D2).
        success, _, detail = run_candidate_upgrade(transaction_root, journal, paths)
        journal["candidate_upgrade_complete"] = True
        write_journal(transaction_root, journal)
        resume_forward(transaction_root, journal, paths)
        if not success:
            raise InstallerError(candidate_upgrade_failure(paths, detail))
        return
    if phase not in {"manifest_committed", "cleanup"} and new_manifest.get("exists") and state_matches(paths.data_root / MANIFEST_NAME, new_manifest):
        advance_phase(transaction_root, journal, "manifest_committed")
        phase = "manifest_committed"
    if phase in {"manifest_committed", "cleanup"}:
        retire_legacy_adapters(journal, paths)
        if journal["operation"] in ("install", "repair") and paths.config_file.is_file() and config_registers_entry(paths.config_file.read_text(encoding="utf-8"), paths):
            converge_adapter_entry(paths, paths.data_root / str(journal["activation_version"]))
        verify_states(journal, paths, committed=True)
        if phase != "cleanup":
            advance_phase(transaction_root, journal, "cleanup")
        cleanup_transaction(transaction_root, journal, paths)
        if journal["operation"] in ("install", "repair"):
            link_worktrees_root(paths)
        return
    if journal["operation"] in ("install", "repair") and journal.get("candidate_upgrade_complete") is True:
        resume_forward(transaction_root, journal, paths)
        return
    ensure_rollback_safe(journal, paths)
    rollback_version(transaction_root, journal, paths)
    for name in journal_adapter_slots(journal):
        state = journal["old_adapter"][name]
        restore_file(paths.tools_dir / name, state, transaction_root, f"adapter/{name}")
    old_agents = journal.get("old_agents") or {}
    if isinstance(old_agents, dict):
        for name, state in old_agents.items():
            if isinstance(name, str) and isinstance(state, dict):
                restore_file(paths.agents_dir / name, state, transaction_root, f"agents/{name}")
    new_agents = journal.get("new_agents") or {}
    if isinstance(new_agents, dict):
        for name in list(new_agents):
            if name in old_agents:
                continue
            target = paths.agents_dir / name
            if target.exists() or target.is_symlink():
                target.unlink()
    restore_launcher(paths, journal["old_launcher"])
    restore_stable_root(paths, journal["old_stable_root"])
    restore_file(paths.config_file, journal["old_config"], transaction_root, "config")
    if paths.stable_root.is_symlink() and (paths.stable_root / "adapter/opencode/release-entry.ts").is_file():
        converge_adapter_entry(paths, paths.stable_root)
    restore_file(paths.data_root / MANIFEST_NAME, journal["old_manifest"], transaction_root, "manifest")
    verify_states(journal, paths, committed=False)
    journal["phase"] = "rollback"
    write_journal(transaction_root, journal)
    cleanup_transaction(transaction_root, journal, paths, remove_old_version=False)


def recover_transactions(paths: Paths) -> None:
    parent = paths.data_root / TRANSACTION_PARENT
    if parent.is_symlink():
        raise InstallerError(f"refusing symlinked transaction directory {parent}")
    if not parent.exists():
        return
    entries = list(parent.iterdir())
    if any(path.is_symlink() or not path.is_dir() for path in entries):
        raise InstallerError(f"refusing unknown transaction entry under {parent}")
    transactions = sorted(entries)
    if len(transactions) > 1:
        raise InstallerError(f"multiple incomplete Concord transactions require manual recovery: {parent}")
    if transactions:
        transaction = transactions[0]
        if not journal_path(transaction).exists():
            shutil.rmtree(transaction)
            fsync_directory(parent)
        else:
            recover_transaction(transaction, paths)


def install(args: argparse.Namespace) -> int:
    version = parse_version(args.version) if args.version else resolve_latest_version(Path(args.artifact_dir).resolve() if args.artifact_dir else None, args.base_url)
    download_base_url = release_download_base_url(args.base_url, version) if args.version else args.base_url
    paths = paths_for(args.root)
    if _maintenance_descriptor is None:
        with maintenance_lock(paths):
            return install(args)
    recover_transactions(paths)
    recover_pending_project_links(paths)
    if read_maintenance_fence(paths) is not None:
        raise InstallerError("a maintenance fence is open; refusing install")
    manifest = load_manifest(paths)
    runtime_preflight(paths)
    config_plan = preflight(paths, version, manifest)
    if manifest and manifest.get("version") == version and (
            managed_adapter_records(manifest) or not adapter_entry_intact(paths, paths.data_root / version)):
        return repair(args)
    if manifest and manifest.get("version") == version:
        records = manifest.get("version_files")
        if not isinstance(records, dict):
            raise InstallerError("existing installer manifest has invalid version file records")
        validate_owned_tree(paths.data_root / version, records)
        adapter_records = managed_adapter_records(manifest)
        for relative, expected in adapter_records.items():
            destination = paths.tools_dir / relative
            if not destination.is_file() or sha256(destination) != expected:
                raise InstallerError(f"refusing to overwrite modified managed adapter file {destination}")
        agent_records = managed_agent_records(manifest)
        for name, expected in agent_records.items():
            destination = paths.agents_dir / name
            if not destination.is_file() or sha256(destination) != expected:
                raise InstallerError(f"refusing to overwrite modified managed agent file {destination}{AGENT_CUSTOMIZATION_GUIDANCE}")
        if not paths.launcher.is_symlink() or os.readlink(paths.launcher) != manifest.get("launcher_target"):
            raise InstallerError(f"refusing to repair modified managed launcher {paths.launcher}")
        if not paths.stable_root.is_symlink() or os.readlink(paths.stable_root) != str(paths.data_root / version):
            raise InstallerError(f"refusing to repair modified managed stable root {paths.stable_root}")
        skill_path = stable_skill_path(paths)
        if config_plan.changed or manifest.get("skill_path") != skill_path:
            raise InstallerError("existing installation registration is incomplete; refusing an unsafe repair")
        linked_worktrees = link_worktrees_root(paths)
        if linked_worktrees:
            print(f"Concord {version} was already installed; restored worktree project conduct links.")
        else:
            print(f"Concord {version} is already installed; no changes made.")
        return 0

    with tempfile.TemporaryDirectory(prefix="concord-installer-") as temporary:
        workspace = Path(temporary)
        extracted, _checksums = extract_verified_artifact(
            version,
            Path(args.artifact_dir).resolve() if args.artifact_dir else None,
            download_base_url,
            workspace,
        )
        source_stage = workspace / "version"
        (source_stage / "bin").mkdir(parents=True)
        (source_stage / "adapter" / "opencode").mkdir(parents=True)
        shutil.copy2(extracted / "bin" / "concord", source_stage / "bin" / "concord")
        os.chmod(source_stage / "bin" / "concord", 0o755)
        for name in ADAPTER_FILES:
            shutil.copy2(extracted / "adapter" / "opencode" / name, source_stage / "adapter" / "opencode" / name)
        config_plan = preflight(paths, version, manifest)
        version_root = paths.data_root / version
        stamp_release_constants(source_stage / "adapter" / "opencode", paths.data_root.resolve() / "current" / "bin" / "concord")
        # skills, instructions, and agents are copied only when the archive
        # carries them. The three branches share the helper so a future
        # required surface cannot drift from the others.
        copy_tree_if_present(extracted / "skills", source_stage / "skills")
        copy_tree_if_present(extracted / "instructions", source_stage / "instructions")
        copy_tree_if_present(extracted / "agents", source_stage / "agents")
        fsync_tree(source_stage)
        managed_version_paths = [str(path.relative_to(source_stage)) for path in source_stage.rglob("*") if path.is_file()]
        version_records = file_records(source_stage, managed_version_paths)
        adapter_stage_records: dict[str, str] = {}
        agent_stage_records = {
            path.name: sha256(path)
            for path in sorted((source_stage / "agents").glob(AGENT_GLOB))
        }
        old_version = manifest.get("version") if manifest else None
        old_records = manifest.get("version_files", {}) if manifest else None
        if version_root.exists() and (not manifest or old_version != version):
            raise InstallerError(f"refusing to overwrite existing unmanaged path {version_root}")
        if manifest and old_version != version and old_version and not isinstance(old_records, dict):
            raise InstallerError("existing installer manifest has invalid version records")
        if manifest and old_version != version and isinstance(old_version, str) and isinstance(old_records, dict):
            validate_owned_tree(paths.data_root / old_version, old_records)
        plan_worktree_links(paths)
        new_manifest = {
            "managed_by": "concord-installer-v1",
            "version": version,
            "version_files": version_records,
            "adapter_files": adapter_stage_records,
            "agent_files": agent_stage_records,
            "skill_path": stable_skill_path(paths),
            "stable_root": str(paths.stable_root),
            "launcher_target": str((version_root / "bin" / "concord").resolve()),
            "config_path": str(paths.config_file.resolve()),
        }
        new_manifest_bytes = (json.dumps(new_manifest, indent=2, sort_keys=True) + "\n").encode("utf-8")
        transaction_root, journal = make_transaction(
            paths,
            "install",
            manifest,
            version,
            source_stage,
            version_records,
            adapter_stage_records,
            agent_stage_records,
            config_plan.text,
            new_manifest_bytes,
        )
        advance_phase(transaction_root, journal, "candidate_upgrade_started")
        success, committed, detail = run_candidate_upgrade(transaction_root, journal, paths)
        if not success and not committed:
            advance_phase(transaction_root, journal, "staged")
            recover_transaction(transaction_root, paths)
            raise InstallerError(f"candidate upgrade failed: {detail}")
        if not success:
            # The first attempt may have committed, so the candidate activates
            # whatever the rerun reports (CD-0257 D2).
            first_detail = detail
            success, _, detail = run_candidate_upgrade(transaction_root, journal, paths)
            if not success:
                detail = f"{first_detail}; retry: {detail}"
        journal["candidate_upgrade_complete"] = True
        write_journal(transaction_root, journal)
        resume_forward(transaction_root, journal, paths)
        if not success:
            raise InstallerError(candidate_upgrade_failure(paths, detail))
    link_worktrees_root(paths)
    print(f"Installed Concord {version} under {version_root}.")
    print(f"Concord agent definitions installed under {paths.agents_dir}.")
    if manifest is None:
        print("Start a fresh OpenCode host process to load Concord; a new pane may reuse an existing host process.")
    else:
        print("Restart running OpenCode host processes to load the active release; a new pane may reuse an existing host process.")
    return 0


def plan_repair(
    paths: Paths,
    manifest: dict[str, object],
    config_plan: ConfigPlan,
    version_records: dict[str, str],
    agent_records: dict[str, str],
) -> set[str]:
    """Diff the deployment against the verified release and list repairs.

    A managed file is restorable when it is absent, or when its content is
    what the installed manifest recorded and the release ships something
    else. It is modified when it differs from both the manifest and the
    release, and repair refuses rather than overwrite an operator change.
    Unknown files refuse for the same reason install refuses them.
    """
    installed = manifest.get("version")
    if not isinstance(installed, str):
        raise InstallerError("existing installer manifest has no version to repair")
    version_root = paths.data_root / installed
    manifest_version_files = manifest.get("version_files")
    if not isinstance(manifest_version_files, dict):
        manifest_version_files = {}
    manifest_agents = managed_agent_records(manifest)
    present = {str(path.relative_to(version_root)) for path in version_root.rglob("*") if path.is_file()}
    for relative in sorted(present):
        if relative not in version_records:
            raise InstallerError(
                f"refusing to replace managed path {version_root / relative}; "
                "unknown file outside the release's module graph"
            )
    repairs: set[str] = set()
    for relative, expected in version_records.items():
        target = version_root / relative
        if not target.exists():
            repairs.add(f"restored {relative}")
            continue
        digest = sha256(target)
        if digest == expected:
            continue
        if digest == manifest_version_files.get(relative):
            repairs.add(f"restored {relative}")
            continue
        raise InstallerError(f"refusing to repair modified managed file {target}")
    agent_names = set(manifest_agents) | set(agent_records)
    for name in sorted(agent_names):
        expected = agent_records.get(name)
        target = paths.agents_dir / name
        if expected is None:
            if target.exists() or target.is_symlink():
                raise InstallerError(f"refusing to remove managed agent file {target}; the release no longer ships it")
            continue
        if not target.exists():
            repairs.add(f"restored agent {name}")
            continue
        if not target.is_file() or target.is_symlink():
            raise InstallerError(f"refusing to repair managed agent path {target}: it is not a regular file")
        digest = sha256(target)
        if digest == expected:
            continue
        if digest == manifest_agents.get(name):
            repairs.add(f"restored agent {name}")
            continue
        raise InstallerError(f"refusing to repair modified managed file {target}{AGENT_CUSTOMIZATION_GUIDANCE}")
    if not paths.launcher.exists() and not paths.launcher.is_symlink():
        repairs.add("restored the launcher")
    if not paths.stable_root.exists() and not paths.stable_root.is_symlink():
        repairs.add("restored the stable root")
    if config_plan.changed:
        repairs.add("restored the OpenCode registration")
    if config_registers_entry(config_plan.text, paths):
        expected = version_records.get("adapter/opencode/release-entry.ts")
        if expected is None:
            raise InstallerError(f"config registers {paths.adapter_entry}, but active release has no entry file")
        target = paths.adapter_entry / "index.ts"
        if paths.adapter_entry.is_symlink() or target.is_symlink() or not target.is_file() or sha256(target) != expected:
            repairs.add("restored the adapter entry")
    worktree_links = plan_worktree_links(paths)
    _, _, legacy_changed = plan_worktrees_root_unlink(paths)
    if any(changed for _, _, changed in worktree_links) or legacy_changed:
        repairs.add("restored worktree project conduct links")
    return repairs


def repair(args: argparse.Namespace) -> int:
    """Complete an incomplete installation of the installed release.

    The installed manifest says which release owns the deployment; the
    verified release archive says which files that release requires. Repair
    converges the deployment to the archive through the same journaled
    transaction install uses. It never upgrades or downgrades: a --version
    that disagrees with the installed release refuses. The work database,
    worktrees, credentials, and user configuration are outside the managed
    paths and are never touched.
    """
    paths = paths_for(args.root)
    recover_transactions(paths)
    recover_pending_project_links(paths)
    manifest = load_manifest(paths)
    if manifest is None:
        raise InstallerError(f"no installer manifest at {paths.data_root / MANIFEST_NAME}; run install")
    if maintenance_fence_path(paths).exists() or maintenance_fence_path(paths).is_symlink():
        raise InstallerError("a maintenance fence is open; refusing repair")
    installed = manifest.get("version")
    if not isinstance(installed, str):
        raise InstallerError("existing installer manifest has no version to repair; run install")
    requested = parse_version(args.version) if args.version else installed
    if requested != installed:
        raise InstallerError(
            f"repair keeps the installed release {installed}; "
            f"install --version {requested} changes releases"
        )
    version_root = paths.data_root / installed
    if not version_root.exists() or version_root.is_symlink():
        raise InstallerError(f"installed release directory is missing: {version_root}; run install")
    with tempfile.TemporaryDirectory(prefix="concord-repair-") as temporary:
        workspace = Path(temporary)
        extracted, _checksums = extract_verified_artifact(
            installed,
            Path(args.artifact_dir).resolve() if args.artifact_dir else None,
            release_download_base_url(args.base_url, installed),
            workspace,
        )
        source_stage = workspace / "version"
        (source_stage / "bin").mkdir(parents=True)
        (source_stage / "adapter" / "opencode").mkdir(parents=True)
        shutil.copy2(extracted / "bin" / "concord", source_stage / "bin" / "concord")
        os.chmod(source_stage / "bin" / "concord", 0o755)
        for name in ADAPTER_FILES:
            shutil.copy2(extracted / "adapter" / "opencode" / name, source_stage / "adapter" / "opencode" / name)
        stamp_release_constants(source_stage / "adapter" / "opencode", paths.data_root.resolve() / "current" / "bin" / "concord")
        copy_tree_if_present(extracted / "skills", source_stage / "skills")
        copy_tree_if_present(extracted / "instructions", source_stage / "instructions")
        copy_tree_if_present(extracted / "agents", source_stage / "agents")
        fsync_tree(source_stage)
        managed_version_paths = [str(path.relative_to(source_stage)) for path in source_stage.rglob("*") if path.is_file()]
        version_records = file_records(source_stage, managed_version_paths)
        adapter_stage_records: dict[str, str] = {}
        agent_stage_records = {
            path.name: sha256(path)
            for path in sorted((source_stage / "agents").glob(AGENT_GLOB))
        }
        runtime_preflight(paths)
        config_plan = preflight(paths, installed, manifest)
        repairs = plan_repair(paths, manifest, config_plan, version_records, agent_stage_records)
        new_manifest = {
            "managed_by": "concord-installer-v1",
            "version": installed,
            "version_files": version_records,
            "adapter_files": adapter_stage_records,
            "agent_files": agent_stage_records,
            "skill_path": stable_skill_path(paths),
            "stable_root": str(paths.stable_root),
            "launcher_target": str((version_root / "bin" / "concord").resolve()),
            "config_path": str(paths.config_file.resolve()),
        }
        new_manifest_bytes = (json.dumps(new_manifest, indent=2, sort_keys=True) + "\n").encode("utf-8")
        manifest_target = paths.data_root / MANIFEST_NAME
        if not repairs and manifest_target.is_file() and manifest_target.read_bytes() == new_manifest_bytes:
            # Record ownership even when the deployment itself needs no file
            # repair. This adopts links made by an older installer without
            # guessing that an unchanged config is safe to remove.
            link_worktrees_root(paths)
            print(f"Concord {installed} is complete; no repair needed.")
            return 0
        if not repairs:
            repairs.add("refreshed the installer manifest")
        transaction_root, journal = make_transaction(
            paths,
            "repair",
            manifest,
            installed,
            source_stage,
            version_records,
            adapter_stage_records,
            agent_stage_records,
            config_plan.text,
            new_manifest_bytes,
        )
        apply_version(transaction_root, journal, paths)
        advance_phase(transaction_root, journal, "version_activated")
        apply_agents(transaction_root, journal, paths)
        advance_phase(transaction_root, journal, "agents_swapped")
        apply_adapters(transaction_root, journal, paths)
        advance_phase(transaction_root, journal, "adapter_swapped")
        apply_launcher(transaction_root, journal, paths)
        advance_phase(transaction_root, journal, "launcher_swapped")
        apply_config(transaction_root, journal, paths)
        advance_phase(transaction_root, journal, "config_swapped")
        apply_manifest(transaction_root, journal, paths)
        advance_phase(transaction_root, journal, "manifest_committed")
        advance_phase(transaction_root, journal, "cleanup")
        verify_states(journal, paths, committed=True)
        cleanup_transaction(transaction_root, journal, paths)
    link_worktrees_root(paths)
    print(f"Repaired Concord {installed}: {', '.join(sorted(repairs))}.")
    print("Verified the deployment against the release archive; the manifest matches the deployed files.")
    return 0


def uninstall(args: argparse.Namespace) -> int:
    paths = paths_for(args.root)
    recover_transactions(paths)
    recover_pending_project_links(paths)
    manifest = load_manifest(paths)
    if manifest is None:
        print("No Concord installer manifest found; nothing was changed.")
        return 0
    if maintenance_fence_path(paths).exists() or maintenance_fence_path(paths).is_symlink():
        raise InstallerError("a maintenance fence is open; refusing uninstall")
    validate_adapter_entry_path(paths)
    version = manifest["version"]
    records = manifest["version_files"]
    assert isinstance(version, str) and isinstance(records, dict)
    version_root = paths.data_root / version
    validate_owned_tree(version_root, records)
    adapter_records = managed_adapter_records(manifest)
    for relative, expected in adapter_records.items():
        destination = paths.tools_dir / relative
        if (destination.exists() or destination.is_symlink()) and (
            not destination.is_file() or destination.is_symlink() or sha256(destination) != expected
        ):
            raise InstallerError(f"refusing to remove modified adapter file {destination}")
    agent_records = managed_agent_records(manifest)
    for name, expected in agent_records.items():
        destination = paths.agents_dir / name
        if destination.exists() and (not destination.is_file() or sha256(destination) != expected):
            raise InstallerError(f"refusing to remove modified agent file {destination}")
    launcher_target = manifest["launcher_target"]
    launcher = safe_relative_target(paths.bin_dir, "concord", "launcher", allow_final_symlink=True)
    if (launcher.exists() or launcher.is_symlink()) and (
        not launcher.is_symlink() or os.readlink(launcher) != launcher_target
    ):
        raise InstallerError(f"refusing to remove user-authored launcher {paths.launcher}")
    if paths.stable_root.exists() and not paths.stable_root.is_symlink():
        raise InstallerError(f"refusing to remove unmanaged stable root {paths.stable_root}")
    skill_path = manifest["skill_path"]
    assert isinstance(skill_path, str)
    config_path = safe_relative_target(paths.config_file.parent, paths.config_file.name, "OpenCode config")
    current_config = config_path.read_text(encoding="utf-8") if config_path.exists() else None
    if current_config is not None:
        new_config = remove_plugin_entry(remove_path_from_config(config_path, skill_path), plugin_entry_path(paths))
    else:
        new_config = None
    # Validate every project-scoped target before opening the uninstall
    # transaction. A symlinked worktree config must refuse without removing
    # any managed release state.
    plan_worktree_links(paths)
    plan_worktrees_root_unlink(paths)
    validate_project_link_ownership_for_uninstall(paths)
    transaction_root, journal = make_transaction(
        paths,
        "uninstall",
        manifest,
        None,
        None,
        None,
        None,
        None,
        new_config,
        None,
    )
    apply_version(transaction_root, journal, paths)
    advance_phase(transaction_root, journal, "version_activated")
    apply_agents(transaction_root, journal, paths)
    advance_phase(transaction_root, journal, "agents_swapped")
    apply_adapters(transaction_root, journal, paths)
    advance_phase(transaction_root, journal, "adapter_swapped")
    apply_launcher(transaction_root, journal, paths)
    advance_phase(transaction_root, journal, "launcher_swapped")
    apply_config(transaction_root, journal, paths)
    advance_phase(transaction_root, journal, "config_swapped")
    apply_manifest(transaction_root, journal, paths)
    advance_phase(transaction_root, journal, "manifest_committed")
    advance_phase(transaction_root, journal, "cleanup")
    verify_states(journal, paths, committed=True)
    cleanup_transaction(transaction_root, journal, paths)
    # The data root is the maintenance lock's root and is retained: an
    # uninstall removes the intended installed content only, and no cleanup
    # may remove a directory a replacement holder could own.
    for directory in (paths.tools_dir, paths.agents_dir, paths.bin_dir):
        try:
            directory.rmdir()
        except OSError:
            pass
    print(f"Uninstalled Concord {version} managed files.")
    print("Restart OpenCode before assuming the removed stable skills path is gone.")
    return 0


def status(args: argparse.Namespace) -> int:
    paths = paths_for(args.root)
    recover_transactions(paths)
    manifest = load_manifest(paths)
    report: dict[str, object] = {"installed": manifest is not None}
    if manifest is not None:
        if paths.config_file.is_file():
            verify_adapter_entry(paths, paths.data_root / str(manifest["version"]), paths.config_file.read_text(encoding="utf-8"))
        report["version"] = manifest["version"]
    print(json.dumps(report, sort_keys=True))
    return 0


def project_opencode_json(project_dir: Path) -> Path:
    """Return the existing project config, or the canonical JSON path."""
    config_dir = project_dir / ".opencode"
    for name in PROJECT_CONFIG_NAMES:
        candidate = config_dir / name
        if candidate.is_symlink():
            raise InstallerError(f"refusing symlinked project OpenCode config {candidate}")
        if candidate.exists() or candidate.is_symlink():
            return candidate
    return config_dir / PROJECT_CONFIG_NAMES[0]


def conduct_instruction_entry(paths: Paths) -> str:
    """Absolute glob the project should add to its instructions[] array.

    The literal `*.md` is part of the entry; OpenCode resolves it at load
    time, and an upgrade to a new corpus is picked up without rewriting the
    project file.
    """
    return str(paths.stable_root / "instructions" / "*.md")


def plan_project_link(project_file: Path, conduct_entry: str) -> tuple[str, bool]:
    """Compute the new project file contents and whether they differ.

    Returns (new_text, changed). Refuses to clobber a project file whose
    instructions key is present but not an array of strings — the operator
    owns that shape and a programmatic rewrite could destroy it.
    """
    if project_file.parent.is_symlink() or project_file.is_symlink():
        raise InstallerError(f"refusing symlinked project OpenCode config {project_file}")
    if not project_file.exists():
        new_text = '{\n  "instructions": [\n    ' + json.dumps(conduct_entry) + "\n  ]\n}\n"
        validate_project_config(project_file, new_text)
        return new_text, True
    original = project_file.read_text(encoding="utf-8")
    try:
        parsed = project_config_data(project_file, original)
    except (InstallerError, json.JSONDecodeError) as error:
        raise InstallerError(f"cannot parse project opencode config {project_file}: {error}") from error
    if not isinstance(parsed, dict):
        raise InstallerError(
            f"project opencode config {project_file} is not an object; add "
            f"{conduct_entry!r} to its instructions array manually"
        )
    instructions = parsed.get("instructions")
    jsonc_structure(original, "instructions")
    if "instructions" not in parsed:
        new_text = jsonc_add_property(original, "instructions", f'[\n    {json.dumps(conduct_entry)}\n  ]')
        validate_project_config(project_file, new_text)
        return new_text, True
    if not isinstance(instructions, list) or not all(isinstance(value, str) for value in instructions):
        raise InstallerError(
            f"project opencode config {project_file} has a non-array instructions entry; "
            f"add {conduct_entry!r} to that array manually"
        )
    if conduct_entry in instructions:
        return original, False
    new_text = jsonc_add_array_item(original, "instructions", json.dumps(conduct_entry), first=False, style="instructions")
    validate_project_config(project_file, new_text)
    return new_text, True


def remove_conduct_entry(project_file: Path, conduct_entry: str) -> tuple[str, bool]:
    """Compute new project file contents removing the conduct entry.

    Returns (new_text_or_empty, changed). When the file would have no keys
    left after the removal, returns ("", True) so the caller deletes it.
    """
    if project_file.parent.is_symlink() or project_file.is_symlink():
        raise InstallerError(f"refusing symlinked project OpenCode config {project_file}")
    if not project_file.exists():
        return "", False
    original = project_file.read_text(encoding="utf-8")
    try:
        parsed = project_config_data(project_file, original)
    except (InstallerError, json.JSONDecodeError) as error:
        raise InstallerError(f"cannot parse project opencode config {project_file}: {error}") from error
    if not isinstance(parsed, dict):
        raise InstallerError(
            f"project opencode config {project_file} is not an object; "
            f"remove {conduct_entry!r} from its instructions array manually"
        )
    instructions = parsed.get("instructions")
    jsonc_structure(original, "instructions")
    if not isinstance(instructions, list) or conduct_entry not in instructions:
        return original, False
    if instructions.count(conduct_entry) != 1:
        raise InstallerError(f"cannot safely remove the managed conduct path from {project_file}")
    new_text = jsonc_remove_array_item(original, "instructions", instructions.index(conduct_entry))
    updated = project_config_data(project_file, new_text)
    if isinstance(updated, dict) and updated.get("instructions") == []:
        if len(updated) == 1:
            return "", True
        new_text = jsonc_remove_property(new_text, 'instructions')
    validate_project_config(project_file, new_text)
    return new_text, True


def worktrees_root(paths: Paths) -> Path:
    """Return the shared ancestor for Concord-created worktrees."""
    return paths.data_root / "worktrees"


def worktree_directories(paths: Paths) -> list[Path]:
    """Return direct Concord worktree directories under the managed root."""
    root = worktrees_root(paths)
    for path, label in (
        (paths.data_home, "installer data home"),
        (paths.data_root, "installer data root"),
        (root, "worktrees root"),
    ):
        if path.is_symlink():
            raise InstallerError(f"refusing symlinked {label} {path}")
    if not root.exists():
        return []
    if not root.is_dir():
        raise InstallerError(f"refusing non-directory worktrees root {root}")
    result: list[Path] = []
    for project in sorted(root.iterdir()):
        if project.name == ".opencode":
            continue
        if project.is_symlink():
            raise InstallerError(f"refusing symlinked worktree project {project}")
        if not project.is_dir():
            continue
        for worktree in sorted(project.iterdir()):
            if worktree.is_symlink():
                raise InstallerError(f"refusing symlinked Concord worktree {worktree}")
            if worktree.is_dir():
                result.append(worktree)
    return result


def worktrees_project_file(paths: Paths) -> Path:
    """Return the legacy ancestor config after validating its components."""
    root = worktrees_root(paths)
    project_dir = root / ".opencode"
    project_file = project_dir / "opencode.json"
    for path, label in (
        (paths.data_home, "installer data home"),
        (paths.data_root, "installer data root"),
        (root, "worktrees root"),
        (project_dir, "worktrees OpenCode directory"),
        (project_file, "worktrees OpenCode config"),
    ):
        if path.is_symlink():
            raise InstallerError(f"refusing symlinked {label} {path}")
    return project_file


def project_link_ownership_path(paths: Paths) -> Path:
    """Return the installer-owned record for project configuration edits."""
    path = paths.data_root / PROJECT_LINK_OWNERSHIP_NAME
    if path.is_symlink():
        raise InstallerError(f"refusing symlinked project link ownership record {path}")
    return path


def load_project_link_ownership(paths: Paths) -> dict[str, dict[str, object]]:
    """Read and validate the durable project link ownership record."""
    path = project_link_ownership_path(paths)
    if not path.exists():
        return {}
    try:
        value = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, UnicodeDecodeError, json.JSONDecodeError) as error:
        raise InstallerError(f"cannot read project link ownership record {path}: {error}") from error
    if not isinstance(value, dict) or value.get("schema") != 1 or not isinstance(value.get("links"), dict):
        raise InstallerError(f"refusing malformed project link ownership record {path}")
    links = value["links"]
    if len(links) > MAX_PROJECT_LINKS:
        raise InstallerError(f"project link ownership record contains too many entries: {path}")
    result: dict[str, dict[str, object]] = {}
    for raw_path, raw_record in links.items():
        if (
            not isinstance(raw_path, str)
            or not raw_path.startswith("/")
            or "\x00" in raw_path
            or Path(raw_path).as_posix() != os.path.normpath(raw_path)
            or not isinstance(raw_record, dict)
        ):
            raise InstallerError(f"refusing invalid project link ownership entry in {path}")
        if set(raw_record) - {"action", "scope", "expected", "original"}:
            raise InstallerError(f"refusing unknown project link ownership fields for {raw_path}")
        action = raw_record.get("action")
        scope = raw_record.get("scope")
        expected = raw_record.get("expected")
        if action not in {"remove", "restore", "preserve"} or scope not in {"project", "worktree", "legacy"}:
            raise InstallerError(f"refusing invalid project link ownership action for {raw_path}")
        if (
            not isinstance(expected, dict)
            or set(expected) - {"exists", "sha256"}
            or not isinstance(expected.get("exists"), bool)
            or (expected["exists"] and (not isinstance(expected.get("sha256"), str) or not SHA256_RE.fullmatch(expected["sha256"])))
            or (not expected["exists"] and "sha256" in expected)
        ):
            raise InstallerError(f"refusing invalid expected project config state for {raw_path}")
        original = raw_record.get("original")
        if action == "restore" and not isinstance(original, str):
            raise InstallerError(f"refusing missing original project config for {raw_path}")
        if action != "restore" and "original" in raw_record:
            raise InstallerError(f"refusing unexpected original project config for {raw_path}")
        result[raw_path] = raw_record
    return result


def save_project_link_ownership(paths: Paths, links: dict[str, dict[str, object]]) -> None:
    """Atomically save the installer-owned project link record."""
    path = project_link_ownership_path(paths)
    if not links:
        if path.exists() or path.is_symlink():
            if path.is_symlink():
                raise InstallerError(f"refusing symlinked project link ownership record {path}")
            path.unlink()
            fsync_directory(path.parent)
        return
    if len(links) > MAX_PROJECT_LINKS:
        raise InstallerError("too many project link ownership entries")
    payload = {"schema": 1, "links": {key: links[key] for key in sorted(links)}}
    write_atomic(path, (json.dumps(payload, indent=2, sort_keys=True) + "\n").encode("utf-8"))


def project_link_pending_path(paths: Paths) -> Path:
    """Return the installer recovery record for project link writes."""
    path = paths.data_root / PROJECT_LINK_PENDING_NAME
    if path.is_symlink():
        raise InstallerError(f"refusing symlinked project link recovery record {path}")
    return path


def pending_write_removed_entry(project_file: Path, updated: str, conduct_entry: str) -> bool:
    """Return whether a pending project write's target text lacks the entry.

    An installer write always lands the conduct entry; an uninstall write
    never keeps it. Recovery uses the distinction to retire an ownership
    record whose removal already happened instead of retargeting it at an
    entry-less state the uninstall guard would refuse.
    """
    if updated == "":
        return True
    try:
        parsed = project_config_data(project_file, updated)
    except (InstallerError, json.JSONDecodeError) as error:
        raise InstallerError(f"cannot parse the pending project config write for {project_file}: {error}") from error
    instructions = parsed.get("instructions") if isinstance(parsed, dict) else None
    return not (isinstance(instructions, list) and conduct_entry in instructions)


def recover_pending_project_links(paths: Paths) -> None:
    """Finish or discard project writes interrupted before ownership was saved."""
    path = project_link_pending_path(paths)
    if not path.exists():
        return
    try:
        value = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, UnicodeDecodeError, json.JSONDecodeError) as error:
        raise InstallerError(f"cannot read project link recovery record {path}: {error}") from error
    if not isinstance(value, dict) or value.get("schema") != 1 or not isinstance(value.get("links"), dict):
        raise InstallerError(f"refusing malformed project link recovery record {path}")
    pending = value["links"]
    if len(pending) > MAX_PROJECT_LINKS:
        raise InstallerError(f"project link recovery record contains too many entries: {path}")
    ownership = load_project_link_ownership(paths)
    conduct_entry = conduct_instruction_entry(paths)
    changed = False
    for raw_path, raw_record in pending.items():
        if (
            not isinstance(raw_path, str)
            or not raw_path.startswith("/")
            or Path(raw_path).as_posix() != os.path.normpath(raw_path)
            or not isinstance(raw_record, dict)
            or set(raw_record) != {"scope", "action", "before", "original", "updated"}
            or raw_record.get("scope") not in {"project", "worktree", "legacy"}
            or raw_record.get("action") not in {"remove", "restore"}
            or (raw_record.get("before") is not None and not isinstance(raw_record.get("before"), str))
            or (raw_record.get("original") is not None and not isinstance(raw_record.get("original"), str))
            or not isinstance(raw_record.get("updated"), str)
            or (raw_record.get("action") == "restore" and not isinstance(raw_record.get("original"), str))
            or (raw_record.get("action") == "remove" and raw_record.get("original") is not None)
        ):
            raise InstallerError(f"refusing malformed project link recovery entry in {path}")
        project_file = Path(raw_path)
        scope = raw_record["scope"]
        if scope == "worktree":
            validate_managed_worktree_config_path(paths, project_file)
        elif scope == "legacy":
            expected_legacy = worktrees_root(paths) / ".opencode" / "opencode.json"
            if project_file != expected_legacy or project_file.resolve(strict=False) != project_file:
                raise InstallerError(f"refusing project link recovery path outside the managed worktrees root: {project_file}")
        before = raw_record["before"]
        original = raw_record["original"]
        updated = raw_record["updated"]
        assert isinstance(before, (str, type(None))) and isinstance(original, (str, type(None))) and isinstance(updated, str)
        current = project_file_state(project_file)
        expected = {"exists": bool(updated)}
        if updated:
            expected["sha256"] = hashlib.sha256(updated.encode("utf-8")).hexdigest()
        before_state = {"exists": False} if before is None else {
            "exists": True,
            "sha256": hashlib.sha256(before.encode("utf-8")).hexdigest(),
        }
        previous = ownership.get(raw_path)
        if previous is not None:
            if current == previous.get("expected"):
                continue
            if current == expected:
                if pending_write_removed_entry(project_file, updated, conduct_entry):
                    # The pending removal already landed, so the record has
                    # nothing left to own; retargeting it would describe an
                    # entry-less state the uninstall guard refuses.
                    ownership.pop(raw_path, None)
                else:
                    previous["expected"] = expected
                changed = True
                continue
            if current == before_state:
                # The pending write never reached the file: the recorded
                # before-state is still the live state, including any host
                # keys outside the managed entry. Drop the recovery record
                # and let the caller redo its own write.
                continue
            raise InstallerError(f"refusing to recover a modified project OpenCode config {project_file}")
        if current == expected:
            action = raw_record["action"]
            record: dict[str, object] = {"action": action, "scope": raw_record["scope"], "expected": expected}
            if action == "restore":
                assert isinstance(original, str)
                record["original"] = original
            ownership[raw_path] = record
            changed = True
            continue
        if current != before_state:
            raise InstallerError(f"refusing to recover a modified project OpenCode config {project_file}")
    if changed:
        save_project_link_ownership(paths, ownership)
    path.unlink()
    fsync_directory(path.parent)


def validate_managed_worktree_config_path(paths: Paths, project_file: Path) -> None:
    """Require a worktree recovery target inside a managed worktree config."""
    if project_file.name not in PROJECT_CONFIG_NAMES or project_file.parent.name != ".opencode":
        raise InstallerError(f"refusing project link recovery path outside a managed worktree config: {project_file}")
    root = paths.data_root / "worktrees"
    if root.is_symlink():
        raise InstallerError(f"refusing symlinked worktrees root {root}")
    try:
        project_file.relative_to(root)
    except ValueError as error:
        raise InstallerError(f"refusing project link recovery path outside the managed worktrees root: {project_file}") from error
    if project_file.resolve(strict=False) != project_file:
        raise InstallerError(f"refusing symlinked managed worktree config {project_file}")
    worktree = project_file.parent.parent
    if not worktree.is_dir():
        raise InstallerError(f"refusing project link recovery path outside a managed worktree: {project_file}")


def project_link_record(
    project_file: Path,
    original: str | None,
    linked: str,
    changed: bool,
    scope: str,
    previous: dict[str, object] | None = None,
) -> dict[str, object]:
    """Describe how uninstall must handle one project config."""
    expected = {"exists": True, "sha256": hashlib.sha256(linked.encode("utf-8")).hexdigest()}
    if previous and previous.get("action") in {"remove", "restore"}:
        previous_expected = previous.get("expected")
        if not isinstance(previous_expected, dict):
            raise InstallerError(f"refusing malformed project link ownership record for {project_file}")
        # Keep the adopted record's expected bytes instead of rehashing the
        # current text: they are the bytes this installer wrote, so the
        # uninstall restore shortcut's byte match still proves the file
        # carries nothing beyond the managed edit. Refreshing the digest here
        # would absorb host keys into "expected" and the uninstall's
        # whole-file restore would then delete them. A config that lost the
        # managed entry is replanned by the caller's planning pass; the
        # recorded base kept here still governs what uninstall restores.
        action = previous["action"]
        record: dict[str, object] = {"action": action, "scope": scope, "expected": previous_expected}
        if action == "restore":
            record["original"] = previous["original"]
        return record
    if not changed:
        return {"action": "preserve", "scope": scope, "expected": expected}
    if original is None:
        return {"action": "remove", "scope": scope, "expected": expected}
    return {"action": "restore", "scope": scope, "expected": expected, "original": original}


def project_file_state(path: Path) -> dict[str, object]:
    """Return the bounded state used to compare a config before removal."""
    if path.is_symlink():
        raise InstallerError(f"refusing symlinked project OpenCode config {path}")
    if not path.exists():
        return {"exists": False}
    if not path.is_file() or path.parent.is_symlink():
        raise InstallerError(f"refusing non-file or symlinked project OpenCode config {path}")
    return {"exists": True, "sha256": sha256(path)}


def project_config_contains_entry(path: Path, conduct_entry: str) -> bool:
    """Return whether a parseable project config carries the managed entry."""
    try:
        parsed = project_config_data(path, path.read_text(encoding="utf-8"))
    except (InstallerError, OSError, UnicodeDecodeError, json.JSONDecodeError):
        return False
    if not isinstance(parsed, dict):
        return False
    instructions = parsed.get("instructions")
    return isinstance(instructions, list) and conduct_entry in instructions


def ownership_state_matches(path: Path, expected: dict[str, object], conduct_entry: str) -> bool:
    """Decide on the entry the installer owns, not on the whole file.

    The writer preserves keys the installer does not own, so the guard must
    too: a config that still carries the conduct entry and still parses is
    owned state, whatever else a host tool wrote into it. A missing file is
    nothing left to protect.
    """
    actual = project_file_state(path)
    if not expected.get("exists"):
        return not actual["exists"]
    if not actual["exists"]:
        return True
    return project_config_contains_entry(path, conduct_entry)


def validate_project_link_ownership_for_uninstall(paths: Paths) -> None:
    """Validate owned project states before uninstall changes release files.

    A legacy record is excluded because its expected state is the state
    *after* the conduct entry was removed, so the entry is absent by design.
    The owned-entry test applies only to a record whose expected state still
    carries the entry, which is every worktree-scoped record.
    """
    conduct_entry = conduct_instruction_entry(paths)
    for raw_path, record in load_project_link_ownership(paths).items():
        if record["action"] == "preserve" or record.get("scope") == "legacy":
            continue
        expected = record["expected"]
        if not isinstance(expected, dict) or not ownership_state_matches(Path(raw_path), expected, conduct_entry):
            raise InstallerError(f"refusing to restore user-modified project OpenCode config {raw_path}")


def plan_worktree_links(paths: Paths) -> list[tuple[Path, str, bool]]:
    """Plan one project-scoped pointer for each existing managed worktree."""
    entry = conduct_instruction_entry(paths)
    ownership = load_project_link_ownership(paths)
    planned: list[tuple[Path, str, bool]] = []
    for worktree in worktree_directories(paths):
        project_file = project_opencode_json(worktree)
        previous = ownership.get(str(project_file.resolve(strict=False)))
        if (
            previous
            and previous.get("action") in {"remove", "restore"}
            and not isinstance(previous.get("expected"), dict)
        ):
            raise InstallerError(f"refusing malformed project link ownership record for {project_file}")
        new_text, changed = plan_project_link(project_file, entry)
        planned.append((project_file, new_text, changed))
    return planned


def sync_worktree_links(paths: Paths, remove: bool = False) -> bool:
    """Converge project pointers and preserve every preexisting config."""
    recover_pending_project_links(paths)
    links = load_project_link_ownership(paths)
    entry = conduct_instruction_entry(paths)
    if remove:
        changed = False
        pending: dict[str, dict[str, object]] = {}
        for raw_path, record in sorted(links.items()):
            project_file = Path(raw_path)
            if record["action"] == "preserve" or record.get("scope") == "legacy":
                continue
            expected = record["expected"]
            if not isinstance(expected, dict) or not ownership_state_matches(project_file, expected, entry):
                raise InstallerError(f"refusing to restore user-modified project OpenCode config {project_file}")
            before = project_file.read_text(encoding="utf-8") if project_file.exists() else None
            if before is None:
                continue
            new_text, removed = remove_conduct_entry(project_file, entry)
            if not removed:
                raise InstallerError(f"refusing to remove the managed conduct path from {project_file}")
            action = record["action"]
            if action == "restore" and expected.get("sha256") == hashlib.sha256(before.encode("utf-8")).hexdigest():
                new_text = str(record["original"])
            pending[raw_path] = {
                "scope": record["scope"],
                "action": action,
                "before": before,
                "original": record.get("original") if action == "restore" else None,
                "updated": new_text,
            }
        pending_path = project_link_pending_path(paths)
        if pending:
            write_atomic(
                pending_path,
                (json.dumps({"schema": 1, "links": {key: pending[key] for key in sorted(pending)}}, indent=2, sort_keys=True) + "\n").encode("utf-8"),
            )
        for raw_path, record in sorted(links.items()):
            project_file = Path(raw_path)
            if record["action"] == "preserve" or record.get("scope") == "legacy":
                continue
            if raw_path not in pending:
                continue
            updated = str(pending[raw_path]["updated"])
            if updated == "":
                project_file.unlink()
                changed = True
                try:
                    project_file.parent.rmdir()
                except OSError:
                    pass
            else:
                write_atomic(project_file, updated.encode("utf-8"))
                changed = True
        save_project_link_ownership(paths, {})
        if pending:
            pending_path.unlink()
            fsync_directory(pending_path.parent)
        return changed

    changed = False
    legacy = worktrees_project_file(paths)
    legacy_original: str | None = None
    legacy_text: str | None = None
    if legacy.exists():
        legacy_original = legacy.read_text(encoding="utf-8")
        legacy_key = str(legacy.resolve(strict=False))
        new_text, planned = remove_conduct_entry(legacy, entry)
        if planned:
            legacy_text = new_text
            links[legacy_key] = {
                "action": "remove",
                "scope": "legacy",
                "expected": {"exists": bool(new_text), **({"sha256": hashlib.sha256(new_text.encode("utf-8")).hexdigest()} if new_text else {})},
            }
            changed = True

    planned_links = plan_worktree_links(paths)
    seen = set()
    writes: list[tuple[Path, str]] = []
    pending: dict[str, dict[str, object]] = {}
    if legacy_text is not None and legacy_original is not None:
        pending[str(legacy.resolve(strict=False))] = {
            "scope": "legacy",
            "action": "remove",
            "before": legacy_original,
            "original": None,
            "updated": legacy_text,
        }
    for project_file, new_text, planned in planned_links:
        key = str(project_file.resolve(strict=False))
        seen.add(key)
        original = project_file.read_text(encoding="utf-8") if project_file.exists() else None
        links[key] = project_link_record(project_file, original, new_text, planned, "worktree", links.get(key))
        if planned:
            pending[key] = {
                "scope": "worktree",
                "action": links[key]["action"],
                "before": original,
                "original": links[key].get("original") if links[key]["action"] == "restore" else None,
                "updated": new_text,
            }
            writes.append((project_file, new_text))
            changed = True
    links = {
        key: record
        for key, record in links.items()
        if record.get("scope") != "worktree" or key in seen
    }
    if pending:
        pending_path = project_link_pending_path(paths)
        write_atomic(
            pending_path,
            (json.dumps({"schema": 1, "links": {key: pending[key] for key in sorted(pending)}}, indent=2, sort_keys=True) + "\n").encode("utf-8"),
        )
    if legacy_text is not None:
        if legacy_text == "":
            legacy.unlink()
            try:
                legacy.parent.rmdir()
            except OSError:
                pass
        else:
            write_atomic(legacy, legacy_text.encode("utf-8"))
    for project_file, new_text in writes:
        ensure_directory(project_file.parent, mode=0o755)
        write_atomic(project_file, new_text.encode("utf-8"))
    save_project_link_ownership(paths, links)
    if pending:
        pending_path = project_link_pending_path(paths)
        pending_path.unlink()
        fsync_directory(pending_path.parent)
    return changed


def plan_worktrees_root_unlink(paths: Paths) -> tuple[Path, str, bool]:
    """Compatibility wrapper that validates legacy pointer removal."""
    plan_worktree_links(paths)
    project_file = worktrees_project_file(paths)
    if not project_file.exists():
        return project_file, "", False
    new_text, changed = remove_conduct_entry(project_file, conduct_instruction_entry(paths))
    return project_file, new_text, changed


def link_worktrees_root(paths: Paths) -> bool:
    """Register the installed conduct corpus in existing worktrees."""
    return sync_worktree_links(paths)


def unlink_worktrees_root(paths: Paths) -> bool:
    """Remove only installer-owned pointers from existing worktrees."""
    return sync_worktree_links(paths, remove=True)


def project_repository_mode(paths: Paths, project_dir: Path) -> tuple[str, str | None]:
    """Resolve the Project mode, defaulting to off when resolution fails."""
    try:
        result = subprocess.run(
            [str(paths.launcher), "project-resolve"],
            input=json.dumps({"directory": str(project_dir)}), text=True, capture_output=True,
        )
    except OSError as error:
        return "off", f"project-resolve unavailable: {error.strerror}"
    if result.returncode:
        return "off", f"project-resolve failed (exit {result.returncode})"
    try:
        payload = json.loads(result.stdout)
        mode = payload.get("repository_mode") if isinstance(payload, dict) else None
    except ValueError:
        return "off", "project-resolve returned malformed JSON"
    if mode not in ("on", "off"):
        return "off", "project-resolve returned an unknown mode"
    return mode, None


def update_project_exclude(project_dir: Path, project_file: Path, exclude: bool) -> Path | None:
    """Add or remove Concord's exact patterns in Git's local exclude."""
    if not project_dir.is_dir():
        return None
    try:
        git_env = {key: value for key, value in os.environ.items() if not key.startswith("GIT_")}
        top = subprocess.run(["git", "rev-parse", "--show-toplevel"], cwd=project_dir,
                             text=True, capture_output=True, env=git_env)
        if top.returncode or not top.stdout.strip():
            return None
        root = Path(top.stdout.rstrip("\n")).resolve()
        relative = project_file.relative_to(root).as_posix()
        if "\n" in relative or "\r" in relative:
            raise InstallerError("cannot exclude a project path containing a newline")
        pattern = "/" + re.sub(r"([\\*?\[\] ])", r"\\\1", relative)
        git_path = subprocess.run(["git", "rev-parse", "--git-path", "info/exclude"],
                                  cwd=project_dir, text=True, capture_output=True, check=True, env=git_env)
        exclude_path = Path(git_path.stdout.rstrip("\n"))
        if not exclude_path.is_absolute():
            exclude_path = project_dir / exclude_path
        common = subprocess.run(["git", "rev-parse", "--git-common-dir"], cwd=project_dir,
                                text=True, capture_output=True, check=True, env=git_env)
        common_dir = Path(common.stdout.rstrip("\n"))
        if not common_dir.is_absolute():
            common_dir = project_dir / common_dir
        if not exclude_path.resolve().is_relative_to(common_dir.resolve()):
            raise InstallerError("project git exclude resolves outside the git directory")
        try:
            content = exclude_path.read_bytes()
        except FileNotFoundError:
            content = b""
        patterns = (os.fsencode(pattern), b"/.concord/")
        lines = content.splitlines(keepends=True)
        if exclude:
            present = {item.rstrip(b"\r\n") for item in lines}
            missing = [line for line in patterns if line not in present]
            updated = content
            if missing:
                if updated and not updated.endswith(b"\n"):
                    updated += b"\n"
                updated += b"".join(line + b"\n" for line in missing)
        else:
            updated = b"".join(item for item in lines if item.rstrip(b"\r\n") not in patterns)
        if updated != content:
            write_atomic(exclude_path, updated)
        return exclude_path
    except (OSError, subprocess.SubprocessError, ValueError) as error:
        raise InstallerError(f"cannot update project git exclude: {error}") from error


def sync_project_exclude(paths: Paths, project_dir: Path, project_file: Path) -> None:
    """Apply the resolved mode to the project file's local Git exclusion."""
    mode, reason = project_repository_mode(paths, project_dir)
    exclude_path = update_project_exclude(project_dir, project_file, mode == "off")
    detail = f" ({reason})" if reason else ""
    if exclude_path is None:
        print(f"Repository mode {mode}{detail}: not a git work tree; local exclude skipped.")
    else:
        action = "added" if mode == "off" else "removed"
        print(f"Repository mode {mode}{detail}: {action} local exclude entries for {project_file} and /.concord/ in {exclude_path}.")


def link(args: argparse.Namespace) -> int:
    paths = paths_for(args.root)
    recover_transactions(paths)
    recover_pending_project_links(paths)
    manifest = load_manifest(paths)
    if manifest is None:
        raise InstallerError("cannot link a project: no Concord installation is present")
    project_dir = Path(args.project).resolve()
    project_file = project_opencode_json(project_dir)
    conduct_entry = conduct_instruction_entry(paths)
    ownership = load_project_link_ownership(paths)
    original = project_file.read_text(encoding="utf-8") if project_file.exists() else None
    new_text, changed = plan_project_link(project_file, conduct_entry)
    ownership[str(project_file.resolve(strict=False))] = project_link_record(
        project_file,
        original,
        new_text,
        changed,
        "project",
        ownership.get(str(project_file.resolve(strict=False))),
    )
    if not changed:
        save_project_link_ownership(paths, ownership)
        sync_project_exclude(paths, project_dir, project_file)
        print(f"Project {project_dir} already points at the conduct corpus; no changes made.")
        return 0
    pending_path = project_link_pending_path(paths)
    write_atomic(
        pending_path,
        (json.dumps(
            {
                "schema": 1,
                "links": {
                    str(project_file.resolve(strict=False)): {
                        "scope": "project",
                        "action": ownership[str(project_file.resolve(strict=False))]["action"],
                        "before": original,
                        "original": ownership[str(project_file.resolve(strict=False))].get("original") if ownership[str(project_file.resolve(strict=False))]["action"] == "restore" else None,
                        "updated": new_text,
                    }
                },
            },
            indent=2,
            sort_keys=True,
        ) + "\n").encode("utf-8"),
    )
    ensure_directory(project_file.parent, mode=0o755)
    write_atomic(project_file, new_text.encode("utf-8"))
    save_project_link_ownership(paths, ownership)
    pending_path.unlink()
    fsync_directory(pending_path.parent)
    sync_project_exclude(paths, project_dir, project_file)
    print(f"Linked project {project_dir} to {conduct_entry}.")
    return 0


def unlink(args: argparse.Namespace) -> int:
    paths = paths_for(args.root)
    recover_transactions(paths)
    recover_pending_project_links(paths)
    project_dir = Path(args.project).resolve()
    project_file = project_opencode_json(project_dir)
    conduct_entry = conduct_instruction_entry(paths)
    ownership = load_project_link_ownership(paths)
    new_text, changed = remove_conduct_entry(project_file, conduct_entry)
    exclude_path = update_project_exclude(project_dir, project_file, False)
    if exclude_path is None:
        print("Not a git work tree; local exclude skipped.")
    if not changed:
        ownership.pop(str(project_file.resolve(strict=False)), None)
        save_project_link_ownership(paths, ownership)
        print(f"Project {project_dir} has no conduct corpus entry; no changes made.")
        return 0
    if new_text == "":
        project_file.unlink()
        try:
            project_file.parent.rmdir()
        except OSError:
            pass
    else:
        write_atomic(project_file, new_text.encode("utf-8"))
    ownership.pop(str(project_file.resolve(strict=False)), None)
    save_project_link_ownership(paths, ownership)
    print(f"Unlinked project {project_dir} from the conduct corpus.")
    return 0


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    subparsers = parser.add_subparsers(dest="command", required=True)
    install_parser = subparsers.add_parser("install", help="install or upgrade a release")
    install_parser.add_argument("--version", help="release tag; defaults to the latest the source serves")
    install_parser.add_argument("--artifact-dir", help="use local published assets instead of downloading")
    install_parser.add_argument(
        "--base-url",
        default="https://github.com/Sharper-Flow/concord/releases/latest/download",
        help="release asset base URL when --artifact-dir is absent",
    )
    uninstall_parser = subparsers.add_parser("uninstall", help="remove the managed release")
    repair_parser = subparsers.add_parser("repair", help="complete an incomplete installation of the installed release")
    repair_parser.add_argument("--version", help="confirm the installed release tag; a different tag refuses")
    repair_parser.add_argument("--artifact-dir", help="use local published assets instead of downloading")
    repair_parser.add_argument(
        "--base-url",
        default="https://github.com/Sharper-Flow/concord/releases/latest/download",
        help="release asset base URL when --artifact-dir is absent",
    )
    status_parser = subparsers.add_parser("status", help="recover and report installation state")
    link_parser = subparsers.add_parser(
        "link", help="register the conduct corpus for a project (per-project, not global)"
    )
    link_parser.add_argument("--project", type=Path, required=True, help="project directory to update")
    unlink_parser = subparsers.add_parser("unlink", help="remove the conduct corpus entry from a project")
    unlink_parser.add_argument("--project", type=Path, required=True, help="project directory to update")
    for command_parser in (install_parser, uninstall_parser, repair_parser, status_parser, link_parser, unlink_parser):
        command_parser.add_argument("--root", type=Path, help="test root; maps home/data/config/bin under it")
    args = parser.parse_args()
    commands = {
        "install": install,
        "repair": repair,
        "uninstall": uninstall,
        "link": link,
        "unlink": unlink,
        "status": status,
    }
    try:
        # Every command recovers transactions first, so every command is a
        # maintenance command and runs alone. The release removes nothing:
        # the lock root is retained through failed installation, normal
        # release, and uninstall.
        with maintenance_lock(paths_for(args.root)):
            return commands[args.command](args)
    except InstallerError as error:
        print(str(error), file=sys.stderr)
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
