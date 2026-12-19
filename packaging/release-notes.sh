#!/bin/bash
# Prints the section of CHANGELOG.md for a version without v. Fails if there is none.
set -euo pipefail

version="${1:?version without v}"
awk -v head="## [$version]" '
  index($0, head) == 1 { found = 1; next }
  found && /^## \[/ { exit }
  found && /^\[[^]]+\]: / { exit }
  found { print; if (NF) text = 1 }
  END { exit !(found && text) }
' "$(dirname "$0")/../CHANGELOG.md"
