#!/bin/sh
# Re-checks the move-project models (Python and TLA+/TLC) and the real-code witnesses.
# Exit 0: every result matches the recorded baseline (model/expected*.json and the
# witness tests, which assert the current behaviour). Exit 1: something changed.
set -u
here=$(cd "$(dirname "$0")" && pwd)
skill=$(cd "$here/.." && pwd)
repo=$(cd "$skill/../../.." && pwd)
status=0

echo "== model: explicit-state check, stdlib python"
python3 "$skill/model/move_project.py" --check "$skill/model/expected.json" || status=1

echo
echo "== model: TLA+ under TLC (jar from TLA2TOOLS_JAR, .verify/tools, or ~/.cache)"
python3 "$skill/model/check_tla.py" || status=1

echo
echo "== real code: witnesses (build tag formalwitness)"
cd "$repo" && go test -tags formalwitness -run 'TestMoveFormal' -count=1 ./internal/sessions || status=1

echo
if [ "$status" -eq 0 ]; then
	echo "formal-verify-move-project: baseline holds"
else
	echo "formal-verify-move-project: a result changed; read the lines above before editing anything"
fi
exit "$status"
