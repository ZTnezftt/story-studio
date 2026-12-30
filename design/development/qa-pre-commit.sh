#!/bin/sh
# Only run for commits touching the ticket database. Does not alter Git index.
set -eu
root=$(git rev-parse --show-toplevel)
if git diff --cached --quiet -- .tickets; then
    exit 0
else
    rc=$?
    [ "$rc" -eq 1 ] || exit "$rc"
fi
: "${STUDIO_QA_BIN:?Set absolute path to studio-qa binary}"
: "${STUDIO_QA_ROLE:?Set qa or dev for this commit}"
: "${STUDIO_QA_ACTOR:?Set your authorized actor identity}"
exec "$STUDIO_QA_BIN" --dir "$root" --role "$STUDIO_QA_ROLE" --actor "$STUDIO_QA_ACTOR" verify --base HEAD --staged
