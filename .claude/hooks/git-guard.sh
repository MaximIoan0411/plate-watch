#!/usr/bin/env bash
# PreToolUse hook for Bash: blocks git commands that CLAUDE.md forbids.
#   - git commit or git push while the current branch is main
#   - git push with -f, --force, --force-with-lease or a +refspec
#   - git push whose refspec targets main (e.g. HEAD:main) from any branch
# Exit 2 blocks the command and shows stderr to Claude; exit 0 lets it run.
#
# This is a guard against mistakes, not a sandbox: it reads the command text without
# executing it, so it errs on the side of blocking (for example, the text "git push -f"
# inside a multi-line commit message body is blocked too).
set -uo pipefail

block() {
  echo "git-guard: blocked: $1" >&2
  echo "git-guard: see 'Git and GitHub' in CLAUDE.md; work on a <type>/<short-description> branch and open a PR." >&2
  exit 2
}

if ! command -v jq >/dev/null 2>&1; then
  block "jq is not installed, so the command could not be checked."
fi

input="$(cat)"
cmd="$(jq -r '.tool_input.command // empty' <<<"$input")"
cwd="$(jq -r '.cwd // empty' <<<"$input")"
[[ -n "$cwd" ]] || cwd="${CLAUDE_PROJECT_DIR:-.}"

[[ "$cmd" == *git* ]] || exit 0

strip() {
  local t="$1"
  t="${t#\$(}"
  t="${t#(}"
  t="${t#\`}"
  t="${t//\"/}"
  t="${t//\'/}"
  printf '%s' "$t"
}

is_main_ref() {
  local r="${1#+}"
  r="${r#refs/heads/}"
  [[ "$r" == "main" ]]
}

current_branch() {
  git -C "$1" branch --show-current 2>/dev/null || true
}

check_git() {
  local -a w=("$@")
  local i=1 n=${#w[@]} dir="$cwd" sub=""

  # Skip git's global options to find the subcommand.
  while ((i < n)); do
    case "${w[i]}" in
      -C)
        ((i + 1 < n)) || return 0
        local d="${w[i + 1]}"
        [[ "$d" == /* ]] && dir="$d" || dir="$cwd/$d"
        i=$((i + 2))
        ;;
      -c | --git-dir | --work-tree | --namespace) i=$((i + 2)) ;;
      -*) i=$((i + 1)) ;;
      *) sub="${w[i]}"; i=$((i + 1)); break ;;
    esac
  done

  case "$sub" in
    commit)
      [[ "$(current_branch "$dir")" == "main" ]] && block "git commit on main."
      ;;
    push)
      [[ "$(current_branch "$dir")" == "main" ]] && block "git push from main."
      local -a pos=()
      while ((i < n)); do
        local a="${w[i]//[\"\']/}"
        case "$a" in
          --force | --force=* | --force-with-lease | --force-with-lease=* | --force-if-includes)
            block "force push ($a)."
            ;;
          -o | --push-option | --repo | --receive-pack | --exec) i=$((i + 1)) ;;
          --*) ;;
          -*)
            [[ "$a" =~ ^-[a-zA-Z]*f ]] && block "force push ($a)."
            ;;
          *) pos+=("$a") ;;
        esac
        i=$((i + 1))
      done
      # pos[0] is the remote; the rest are refspecs.
      local j
      for ((j = 1; j < ${#pos[@]}; j++)); do
        local spec="${pos[j]}"
        [[ "$spec" == +* ]] && block "force push (refspec $spec)."
        local dst="${spec#*:}"
        is_main_ref "$dst" && block "push targeting main (refspec $spec)."
      done
      ;;
  esac
}

# Split on command separators and newlines, then look at every git invocation.
segments="$(sed -E 's/(&&|\|\||;|\|)/\n/g' <<<"$cmd")"
while IFS= read -r seg; do
  read -ra words <<<"$seg"
  for ((k = 0; k < ${#words[@]}; k++)); do
    t="$(strip "${words[k]}")"
    if [[ "$t" == "git" || "$t" == */git ]]; then
      check_git "${words[@]:k}"
      break
    fi
  done
done <<<"$segments"

exit 0
