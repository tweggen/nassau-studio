#!/usr/bin/env bash
# Tells a new session which tickets are open. It only reads.
cd "${CLAUDE_PROJECT_DIR:-.}" || exit 0
open=$(grep -lx 'state: open' tickets/*.md 2>/dev/null)
if [ -n "$open" ]; then
  printf 'Open tickets:\n%s\n' "$open"
fi
exit 0
