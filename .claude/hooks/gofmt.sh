#!/usr/bin/env bash
# PostToolUse hook: formats a Go file with gofmt right after Claude edits or writes it.
# Exit 2 sends gofmt's error back to Claude (the edit has already happened); exit 0 otherwise.
set -euo pipefail

if ! command -v jq >/dev/null 2>&1; then
  echo "gofmt hook: jq is not installed; the file was not formatted." >&2
  exit 2
fi

file="$(jq -r '.tool_input.file_path // empty')"

if [[ "$file" != *.go || ! -f "$file" ]]; then
  exit 0
fi

if ! out="$(gofmt -w "$file" 2>&1)"; then
  echo "gofmt hook: gofmt failed on $file:" >&2
  echo "$out" >&2
  exit 2
fi
