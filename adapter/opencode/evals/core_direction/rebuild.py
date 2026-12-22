"""Rebuild prototype: one JSON document for each item and a log of its changes."""

import hashlib
import json
import os
import sqlite3
import sys
from pathlib import Path

try:
    from . import common
except ImportError:
    import common


def encode(value):
    return json.dumps(value, sort_keys=True, ensure_ascii=False)


class Store:
    def __init__(self, database, repo, session=""):
        self.repo, self.session = repo, session
        Path(database).parent.mkdir(parents=True, exist_ok=True)
        self.db = sqlite3.connect(database, isolation_level=None, timeout=30)
        self.db.execute("PRAGMA synchronous=FULL")
        self.db.executescript("""
            CREATE TABLE IF NOT EXISTS item(key TEXT PRIMARY KEY, version INTEGER NOT NULL, document TEXT NOT NULL);
            CREATE TABLE IF NOT EXISTS log(seq INTEGER PRIMARY KEY, key TEXT NOT NULL, version INTEGER NOT NULL,
                session TEXT NOT NULL, at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
                request TEXT NOT NULL UNIQUE, changes TEXT NOT NULL);
            CREATE TABLE IF NOT EXISTS setting(name TEXT PRIMARY KEY, value TEXT NOT NULL);""")

    def _row(self, key):
        row = self.db.execute("SELECT version, document FROM item WHERE key=?", (key,)).fetchone()
        return (row[0], json.loads(row[1])) if row else (0, {})

    def get(self, key):
        version, record = self._row(key)
        if not record:
            raise common.Refusal(f"There is no work record for {key}.")
        attention, remaining = ([], []) if record.get("closed") else common.assess(record, self.repo)
        return {"key": key, "version": version, "attention": attention, "remaining": remaining, "record": record}

    def record(self, key, seen, changes, validated=True):
        if validated:
            common.validate_changes(changes)
        request = hashlib.sha256(encode([key, seen, changes]).encode()).hexdigest()
        self.db.execute("BEGIN IMMEDIATE")
        try:
            done = self.db.execute("SELECT version FROM log WHERE request=?", (request,)).fetchone()
            if done:
                return {"key": key, "version": done[0], "repeated": True}
            version, record = self._row(key)
            if version != seen:
                kinds = sorted({change["kind"] for (raw,) in self.db.execute(
                    "SELECT changes FROM log WHERE key=? AND version>?", (key, seen)) for change in json.loads(raw)})
                raise common.Refusal(f"{key} is at version {version}, and you read {seen}. Changed since: "
                                     f"{', '.join(kinds)}. Read it again. Nothing was recorded.")
            for change in changes:
                common.apply(record, change, self.repo)
            self.db.execute("INSERT INTO item VALUES(?,?,?) ON CONFLICT(key) DO UPDATE SET "
                            "version=excluded.version, document=excluded.document", (key, seen + 1, encode(record)))
            self.db.execute("INSERT INTO log(key,version,session,request,changes) VALUES(?,?,?,?,?)",
                            (key, seen + 1, self.session, request, encode(changes)))
            self.db.execute("COMMIT")
        finally:
            if self.db.in_transaction:
                self.db.execute("ROLLBACK")
        _, remaining = ([], []) if record.get("closed") else common.assess(record, self.repo)
        return {"key": key, "version": seen + 1, "remaining": remaining}

    def route(self, name, arguments, validated=True):
        if name == "concord_work_get":
            return self.get(arguments["key"])
        if name == "concord_work_record":
            return self.record(**arguments, validated=validated)
        mode = self.db.execute("SELECT value FROM setting WHERE name='repository_mode'").fetchone()
        return common.product(self.repo, mode[0] if mode else "off")


if __name__ == "__main__":
    store = Store(Path(os.environ["XDG_DATA_HOME"]) / "concord/work.db", os.getcwd(),
                  os.environ.get("CONCORD_SESSION", ""))
    if sys.argv[1] == "mode":
        store.db.execute("INSERT OR REPLACE INTO setting VALUES('repository_mode',?)", (sys.argv[2],))
    else:
        sys.exit(common.main(store.route, common.tools()))
