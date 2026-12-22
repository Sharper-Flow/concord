"""Filesystem and credential isolation for a cold-pickup run."""

from contextlib import closing, contextmanager
import json
import os
from pathlib import Path
import re
import sqlite3


def sandbox_argv(*, bwrap, opencode_dir, run_dir, planning_server, route,
                 release_dir=None, command):
    """Build a bubblewrap command; the caller supplies every host path.

    For today, release_dir is the installed version directory containing the
    stamped adapter and core. Its stamped absolute core path must be inside it.
    """
    if route not in ("today", "no-engine", "plain"):
        raise ValueError("unknown route")
    paths = [bwrap, opencode_dir, run_dir, planning_server]
    if any(not Path(path).is_absolute() for path in paths):
        raise ValueError("host paths must be absolute")
    argv = [
        str(bwrap), "--ro-bind", "/usr", "/usr", "--ro-bind", "/etc", "/etc",
        "--symlink", "usr/bin", "/bin", "--symlink", "usr/lib", "/lib",
        "--symlink", "usr/lib64", "/lib64", "--ro-bind-try",
        "/run/systemd/resolve", "/run/systemd/resolve", "--tmpfs", "/tmp",
        "--ro-bind", str(opencode_dir), "/opt/opencode", "--bind",
        str(run_dir), "/work", "--ro-bind", str(planning_server), "/opt/planning",
        "--dev", "/dev", "--proc", "/proc", "--unshare-pid",
        "--die-with-parent", "--chdir", "/work/item", "--clearenv",
    ]
    path = "/opt/opencode:/usr/bin:/bin"
    if route == "today":
        if release_dir is None or not Path(release_dir).is_absolute():
            raise ValueError("today requires an absolute release directory")
        release = Path(release_dir)
        text = (release / "adapter/opencode/generated-release.ts").read_text(encoding="utf-8")
        match = re.search(r'^export const coreBinary: string = ("(?:[^"\\]|\\.)*")\s*$', text, re.MULTILINE)
        if not match:
            raise ValueError("invalid release stamp")
        core = Path(json.loads(match.group(1)))
        if not core.is_absolute() or not core.is_relative_to(release) or ".." in core.parts:
            raise ValueError("release stamp must name a core inside the release")
        argv.extend(["--ro-bind", str(release), str(release)])
        path += ":" + str(core.parent)
    for key, value in (
        ("PATH", path), ("HOME", "/work/home"), ("XDG_DATA_HOME", "/work/data"),
        ("XDG_CONFIG_HOME", "/work/config"), ("XDG_CACHE_HOME", "/work/cache"),
        ("XDG_STATE_HOME", "/work/state"), ("LANG", "C.UTF-8"),
    ):
        argv.extend(["--setenv", key, value])
    if not command:
        raise ValueError("command is required")
    return argv + ["--"] + list(command)


def forget_credentials(database):
    """Remove every credential, and its bytes, from a run's host database."""
    if not database.exists():
        return
    if database.is_symlink() or database.parent.is_symlink() or database.parent.parent.is_symlink():
        raise ValueError("the run's database points outside the run")
    with closing(sqlite3.connect(database, timeout=30)) as connection:
        connection.execute("DELETE FROM credential")
        connection.commit()
        connection.execute("VACUUM")
        connection.execute("PRAGMA wal_checkpoint(TRUNCATE)")


@contextmanager
def provider_auth(*, source, provider, run_dir):
    """Place one API-key credential in the run's OpenCode data home temporarily.

    The host copies the credential into its database, so both copies are removed.
    """
    if not Path(source).is_absolute() or not Path(run_dir).is_absolute():
        raise ValueError("host paths must be absolute")
    try:
        data = json.loads(Path(source).read_text(encoding="utf-8"))
    except (OSError, ValueError):
        raise ValueError("cannot read provider authentication") from None
    if not isinstance(data, dict) or provider not in data:
        raise ValueError("provider authentication not found")
    credential = data[provider]
    if not isinstance(credential, dict) or credential.get("type") != "api":
        raise ValueError("only API-key authentication is supported")
    target = Path(run_dir) / "data/opencode/auth.json"
    directory = os.open(run_dir, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        for name in ("data", "opencode"):
            try:
                os.mkdir(name, 0o700, dir_fd=directory)
            except FileExistsError:
                pass
            child = os.open(name, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW,
                            dir_fd=directory)
            os.close(directory)
            directory = child
        descriptor = os.open("auth.json", os.O_WRONLY | os.O_CREAT | os.O_EXCL |
                             os.O_NOFOLLOW, 0o600, dir_fd=directory)
        try:
            with os.fdopen(descriptor, "w", encoding="utf-8") as stream:
                os.fchmod(stream.fileno(), 0o600)
                json.dump({provider: credential}, stream)
            yield target
        finally:
            try:
                os.unlink("auth.json", dir_fd=directory)
            except FileNotFoundError:
                pass
            forget_credentials(target.with_name("opencode.db"))
    finally:
        os.close(directory)
