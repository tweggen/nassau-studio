#!/usr/bin/env bash
# Shows that Claude Code runs the hook of a package in a fresh clone and in a worktree. A person starts
# this before a release; CI has no Claude Code.
#
#   release/claude-code.sh [BINARY]
#
# Without BINARY it builds one. It needs git, ssh-keygen and claude, which has to be signed in, and it makes
# two short requests to a cheap model. What the model answers does not matter: the test is that the output of
# the hook is in the events of the session. Everything is in a new directory, which is removed in the end.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd -P)
# In steps of their own: older versions of bash take cd "" for the current directory, which would then be removed.
work=$(mktemp -d)
work=$(cd "$work" && pwd -P)
trap 'rm -rf "$work"' EXIT

if [ $# -gt 0 ]; then
  bahamas=$(cd "$(dirname "$1")" && pwd -P)/$(basename "$1")
else
  bahamas=$work/bahamas
  (cd "$root" && CGO_ENABLED=0 go build -trimpath -o "$bahamas" .)
fi
"$bahamas" version
claude --version

# The settings of this machine do not count, and the caches are thrown away.
printf '[user]\nname = Trial\nemail = trial@example.com\n[init]\ndefaultBranch = main\n' > "$work/gitconfig"
export GIT_CONFIG_GLOBAL=$work/gitconfig GIT_CONFIG_NOSYSTEM=1 XDG_CACHE_HOME=$work/cache
# A source has to have a URL with https or ssh. This stands in for ssh and runs on this machine what git
# asks the server for.
printf '#!/bin/sh\nfor command; do :; done\nexec sh -c "$command"\n' > "$work/ssh"
chmod +x "$work/ssh"
export GIT_SSH_COMMAND="'$work/ssh'" GIT_SSH_VARIANT=ssh
# So that this also works if it is started from a session.
unset CLAUDECODE CLAUDE_PROJECT_DIR CLAUDE_CODE_CHILD_SESSION CLAUDE_CODE_SESSION_ID \
  CLAUDE_CODE_MESSAGING_SOCKET CLAUDE_CODE_MESSAGING_TOKEN

echo "== The repository of the process, with a package signed by a throwaway key"
mkdir "$work/process"
cp -r "$root/examples/process" "$root/examples/bindings" "$root/examples/adapters" "$work/process"
ssh-keygen -q -t ed25519 -N '' -C trial -f "$work/key"
"$bahamas" adapter digest "$work/process/adapters/files" > "$work/package.txt"
ssh-keygen -q -Y sign -n bahamas-package -f "$work/key" "$work/package.txt"
cp "$work/package.txt.sig" "$work/process/adapters/files/claude-code/package.sig"
"$bahamas" adapter check "$work/process/adapters/files" --signer "$(cat "$work/key.pub")" > /dev/null
git -C "$work/process" init --quiet
git -C "$work/process" add .
git -C "$work/process" commit --quiet --message="process"

echo "== A project that uses it"
ticket=tickets/trial-$RANDOM$RANDOM.md # nothing but the hook can know this name
mkdir -p "$work/project/tickets"
cd "$work/project"
git init --quiet
printf 'state: open\n' > "$ticket"
printf '@LIGHTHOUSE-PROCESS.md\n' > CLAUDE.md
cat > .bahamas.toml <<END
format = 0
targets = ["claude-md"]
wiring = ["claude-code"]

[signers]
files = "$(cat "$work/key.pub")"

[source]
git = "ssh://localhost$work/process"
ref = "main"
process = "process"
binding = "bindings/files.toml"
END
"$bahamas" upgrade
git add .
git commit --quiet --message="project"
git clone --quiet "$work/project" "$work/clone"
git worktree add --quiet -b other "$work/worktree"

for place in clone worktree; do
  echo "== A session in a new $place"
  cd "$work/$place"
  "$bahamas" check
  # Only the settings of the project count, or a hook of the user could be taken for the one of the package.
  claude --print "Answer with the word yes." --model haiku --tools "" --strict-mcp-config --setting-sources project \
    --no-session-persistence --max-budget-usd 0.25 \
    --output-format stream-json --verbose --include-hook-events < /dev/null > "$work/events" || {
    tail -c 2000 "$work/events"
    echo "claude failed in the $place" >&2
    exit 1
  }
  grep '"subtype":"hook_response"' "$work/events" > "$work/hooks" || true
  if ! grep -qF "$ticket" "$work/hooks"; then
    cat "$work/hooks"
    echo "the hook did not run in the $place" >&2
    exit 1
  fi
  echo "The hook ran: its output has $ticket."
done
echo "== Done: the hook ran in the clone and in the worktree"
