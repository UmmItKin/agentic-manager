#!/usr/bin/env python3
"""Run TLC on tla/MoveProject.tla for each configuration and compare the
invariant verdicts with model/expected_tla.json. Exit 1 on any difference.

The TLA+ tools jar is found in this order:
  1. $TLA2TOOLS_JAR
  2. <repo>/.verify/tools/tla2tools.jar
  3. the newest ~/.cache/*/tla2tools*.jar
"""
import glob
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

SKILL = Path(__file__).resolve().parents[1]
REPO = Path(__file__).resolve().parents[4]
TLA = SKILL / "tla"
ERROR = re.compile(r"Error: Invariant (\w+) is violated")


def find_jar():
    env = os.environ.get("TLA2TOOLS_JAR")
    if env and Path(env).exists():
        return Path(env)
    local = REPO / ".verify" / "tools" / "tla2tools.jar"
    if local.exists():
        return local
    cached = sorted(glob.glob(os.path.expanduser("~/.cache/*/tla2tools*.jar")),
                    key=lambda p: Path(p).stat().st_mtime, reverse=True)
    if cached:
        return Path(cached[0])
    sys.exit("check_tla: no tla2tools jar found; set TLA2TOOLS_JAR")


def run_tlc(jar, cfg, meta):
    proc = subprocess.run(
        ["java", "-XX:+UseParallelGC", "-cp", str(jar), "tlc2.TLC", "-workers", "1",
         "-continue", "-metadir", meta, "-config", cfg.name, "MoveProject.tla"],
        cwd=TLA, capture_output=True, text=True, timeout=900)
    out = proc.stdout + proc.stderr
    if "Model checking completed" not in out:
        sys.exit(f"check_tla: TLC did not finish for {cfg.name}:\n{out[-2000:]}")
    return set(ERROR.findall(out)), out


def main():
    jar = find_jar()
    expected = json.loads((SKILL / "model" / "expected_tla.json").read_text())
    verdicts, changed = {}, []
    configs = [("code", TLA / "MoveProject.cfg"),
               ("renamefirst", TLA / "MoveProjectRenameFirst.cfg"),
               ("swallow", TLA / "MoveProjectSwallow.cfg")]
    for variant, cfg in configs:
        meta = tempfile.mkdtemp(prefix="tlc-meta-")
        try:
            broken, out = run_tlc(jar, cfg, meta)
        finally:
            shutil.rmtree(meta, ignore_errors=True)
        names = ["P1", "P2"]
        verdicts[variant] = {n: ("violated" if n in broken else "holds") for n in names}
        print(f"== TLC {variant}: " + "  ".join(f"{n}={verdicts[variant][n]}" for n in names))
        if verdicts[variant] != expected[variant]:
            changed.append((variant, expected[variant], verdicts[variant]))
    for variant, want, got in changed:
        print(f"CHANGED {variant}: expected {want}, got {got}")
    print("TLC verdicts match expected" if not changed else "TLC verdicts changed")
    return 1 if changed else 0


if __name__ == "__main__":
    sys.exit(main())
