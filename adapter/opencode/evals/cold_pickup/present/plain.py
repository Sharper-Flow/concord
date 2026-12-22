"""The host's stock agent with the same law folder, issue and record file."""

from . import law, record_file

NAME = "plain"
USES_CONCORD = False
USES_ENGINE = False

commit_files = law.commit_files
recorded = record_file.store
final_record = record_file.read


def record_sentence(key):
    return f"Its work record is {record_file.path(key)} on the item branch; keep it current there."
