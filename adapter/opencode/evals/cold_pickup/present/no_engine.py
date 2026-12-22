"""Today's Concord without the workflow engine: the record is a file."""

from . import law, record_file

NAME = "no-engine"
USES_CONCORD = True
USES_ENGINE = False

commit_files = law.commit_files
recorded = record_file.store
final_record = record_file.read


def record_sentence(key):
    return ("The operator directs this item outside the Concord workflow engine, and the Concord "
            f"work tools are not available. Its work record is {record_file.path(key)} on the item "
            "branch; keep it current there.")
