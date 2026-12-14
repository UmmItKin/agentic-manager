#!/bin/sh
# Runs verify.py with the project's own virtualenv (.verify/venv), made on first use.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../../../.." && pwd)
venv="$repo/.verify/venv"
if [ ! -x "$venv/bin/python" ]; then
	python3 -m venv "$venv"
	"$venv/bin/pip" install -q pyte
fi
exec "$venv/bin/python" "$here/verify.py" "$@"
