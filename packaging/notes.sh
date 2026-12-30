#!/usr/bin/env bash
# Writes the notes of a release: what changed since the one before, and how to get it.
set -euo pipefail
cd "$(dirname "$0")/.."

version=${1:?usage: packaging/notes.sh <version>}

# A final version follows the last final one, a version for testing whatever came before it.
search=(--tags --abbrev=0 --match 'v[0-9]*' --exclude "$version")
if [[ $version == *-* ]]; then
  echo "This is a version for testing. Keep a backup of every world that you open with it."
  echo
else
  search+=(--exclude '*-*')
fi

if last=$(git describe "${search[@]}" 2>/dev/null); then
  if [[ $last == v0.1.0-alpha.1 ]]; then
    cat <<'END'
## When you come from v0.1.0-alpha.1

- Stop the server and start it again yourself. If the `start.sh` of your old server is still in the folder, `/restart` of that version runs it and brings the old server back.
- If you have put parts of a world elsewhere with symbolic links, name their targets in [allowed_symlinks.txt](https://github.com/sirin-interact/Gopher/blob/main/docs/files.md#links-in-worlds) first. The server does not start without that.
- Land that stayed empty after a stop is made when somebody comes near it.

END
  fi
  git log --first-parent --reverse --format=%s "$last..HEAD" | awk '
    match($0, /^[a-z]+(\([^)]*\))?!?: /) {
      kind = substr($0, 1, RLENGTH)
      text = substr($0, RLENGTH + 1)
      group = kind ~ /!/ ? 1 : kind ~ /^feat/ ? 2 : kind ~ /^fix/ ? 3 : kind ~ /^perf/ ? 4 : 0
      list[group] = list[group] "- " toupper(substr(text, 1, 1)) substr(text, 2) "\n"
    }
    END {
      split("Read this before you update|New|Fixed|Faster", title, "|")
      for (group = 1; group <= 4; group++)
        if (list[group] != "") printf "## %s\n\n%s\n", title[group], list[group]
    }'
  echo "[All commits since $last](https://github.com/sirin-interact/Gopher/compare/$last...$version)"
  echo
else
  echo "This is the first release. The [README](https://github.com/sirin-interact/Gopher/blob/$version/README.md) tells what Gopher can do and which plugins were tried."
  echo
fi

sed "s/@VERSION@/$version/g" packaging/release-notes.md
