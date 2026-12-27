"""Read direct and nested tool parts through the persisted host shape."""
from contextlib import closing
import json
import sqlite3
import tempfile
import unittest
from pathlib import Path

from cold_pickup import measure


class MeasureTests(unittest.TestCase):
    def test_nested_concord_calls_do_not_double_count_execute(self):
        def part(name, **state):
            return {"type": "tool", "name": name, "state": {"status": "completed", **state}}

        parts = [
            part("execute", input={"code": "return tools.concord.capture({})"}, metadata={"toolCalls": [
                {"tool": "search", "status": "completed"},
                {"tool": "concord.capture", "status": "completed",
                 "metadata": {"tool": "concord_work_define", "operation": "capture", "outcome": "ok"}},
                {"tool": "concord.record_review", "status": "completed",
                 "metadata": {"tool": "concord_work_transition", "operation": "workflow_action", "outcome": "error",
                              "error": {"kind": "invalid_input", "message": "Synthetic refusal", "effect_state": "none"}}},
                {"tool": "concord.lifecycle", "status": "error"},
                {"tool": "concord.remove", "status": "completed"},
                {"tool": "concord.complete", "status": "interrupted", "metadata": {"outcome": "ok"}},
                {"tool": "concord.complete_step", "status": "running", "metadata": {"outcome": "ok"}},
            ]}),
            part("execute", input={"code": "return tools.concord.capture"}),
            part("concord_product_view", input={"request": {"operation": "resolve", "input": {}}},
                 content=[{"type": "text", "text": json.dumps({"outcome": "error", "error": {"message": "Read refused"}})}]),
        ]
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "session.sqlite"
            with closing(sqlite3.connect(path)) as db, db:
                db.executescript("""
                    CREATE TABLE session_v2 (id, parent_id, model, time_created, tokens_input, tokens_output,
                                            tokens_reasoning, tokens_cache_read, tokens_cache_write);
                    INSERT INTO session_v2 VALUES ('fixture', NULL, NULL, 0, 0, 0, 0, 0, 0);
                    CREATE TABLE session_message (id, session_id, type, time_created, data, seq);
                    INSERT INTO session_message VALUES ('message', 'fixture', 'assistant', 1, '{}', 1);
                    CREATE TABLE session_part (message_id, ordinal, data);
                """)
                db.executemany("INSERT INTO session_part VALUES ('message', ?, ?)",
                               [(index, json.dumps(value)) for index, value in enumerate(parts)])
            result = measure.read(path, "question")
        self.assertEqual(result["by_tool"]["engine"]["calls"], 8)
        self.assertEqual(
            [(call["tool"], call["outcome"]) for call in result["commands"] if call["outcome"].startswith("UNKNOWN:")],
            [
                ("concord.remove", "UNKNOWN: Concord call result"),
                ("concord.complete", "UNKNOWN: Concord call result"),
                ("concord.complete_step", "UNKNOWN: Concord call result"),
            ],
        )
        self.assertEqual(result["by_tool"]["engine"]["refusals"], 3)
        self.assertEqual(result["refusals"], [
            {"tool": "concord_work_transition", "operation": "workflow_action/record_review", "message": "Synthetic refusal"},
            {"tool": "concord.lifecycle", "operation": "lifecycle", "message": "Concord call failed"},
            {"tool": "concord_product_view", "operation": "resolve", "message": "Read refused"},
        ])