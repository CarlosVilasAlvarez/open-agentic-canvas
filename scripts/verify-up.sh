#!/usr/bin/env bash
# Serves a copy, so that checking by hand never changes the repository.
set -euo pipefail

example="examples/${1:?name an example, such as bakery}"
[ -d "$example/design" ] || { echo "there is no $example/design" >&2; exit 1; }

copy="$(mktemp -d)"
trap 'rm -rf "$copy"' EXIT
mkdir "$copy/design"
tar -C "$example/design" --exclude=.oac -cf - . | tar -C "$copy/design" -xf -
echo "project: $copy"
bin/oac serve --project "$copy"
