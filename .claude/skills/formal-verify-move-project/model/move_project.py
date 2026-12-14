#!/usr/bin/env python3
"""Explicit-state model of "move project" in agentic-manager (main.go).

Scope, checked exhaustively: one project folder with two transcripts, a user
who moves it between two paths, and faults that may hit the folder rename or
any single transcript rewrite. A bystander project is never touched and is
not modelled.

Mapping to the code (function names are stable; check line numbers with grep):

  user move (moveKey -> moveProject)       target path chosen in the TUI
  refusal "that is the project's current   moveProject: newKey == project
    path"                                   -> target == folder
  from-path (projectPath)                  the path of a transcript whose key
                                           is the folder's key; "" if none
  no from-path                             moveProject returns right after the
                                           rename: nothing is rewritten
  folder rename (os.Rename)                folder := target; may fail (no change)
  transcript rewrite (rewriteCwdFile /     each transcript whose cwd equals the
    replaceCwd)                             from-path becomes the target; a
                                           failed rewrite leaves it unchanged
                                           and is counted
  result                                   failures > 0 -> error "moved, but N
                                           transcripts could not be rewritten"

Variants (the same model, with one behaviour changed each):

  code     what main.go does today
  swallow  rewrite failures are ignored and reported as success (a plausible
           break, used to show the checks can fail)
  finish   a move to the folder's own path rewrites transcripts still on the
           other path (a sketch of a fix, not in the code)

Properties:

  P1 success-is-complete  a move that reports success leaves every transcript
                          at the folder's path
  P2 retry-finishes       after a failed move to NEW, one more move to NEW can
                          finish it (some outcome has every transcript at NEW)
  P3 recoverable          from every reachable stale state, NEW can be reached
                          by any number of moves

Run: python3 move_project.py            (stdlib only; prints each property)
"""

import json
import sys
from collections import deque
from itertools import product
from pathlib import Path

OLD, NEW = "old", "new"
PATHS = (OLD, NEW)
INITIAL = (OLD, (OLD, OLD), "none")  # (folder, transcript cwds, last result)


def other(path):
    return NEW if path == OLD else OLD


def move(state, target, variant):
    """Outcomes of one user move: a list of (next_state, description)."""
    folder, cwds, _ = state

    if target == folder:
        if variant == "finish":
            stale = [i for i, c in enumerate(cwds) if c != folder]
            if not stale:
                return [((folder, cwds, "err"), "refused: nothing to finish")]
            return rewrite(folder, cwds, from_path=other(folder), target=target,
                           variant=variant, prefix=f"finish move to {target}: ")
        return [((folder, cwds, "err"),
                 f"refused: 'that is the project's current path' (target {target} is the folder's path)")]

    rename_fault = ((folder, cwds, "err"), "folder rename fails: nothing changes, error returned")
    from_path = folder if folder in cwds else None  # projectPath(project)
    if from_path is None:
        return [rename_fault,
                ((target, cwds, "ok"), f"folder renamed to {target}; no transcript points at {folder}, nothing rewritten")]
    return [rename_fault] + rewrite(target, cwds, from_path=from_path, target=target,
                                    variant=variant, prefix="")


def rewrite(folder_after, cwds, from_path, target, variant, prefix):
    """Rewrite every transcript pointing at from_path, each one may fault."""
    idx = [i for i, c in enumerate(cwds) if c == from_path]
    outs = []
    for faults in product((False, True), repeat=len(idx)):
        new = list(cwds)
        failed = 0
        for i, faulted in zip(idx, faults):
            if faulted:
                failed += 1
            else:
                new[i] = target
        if failed and variant != "swallow":
            last = "err"
            text = f"{failed} transcript(s) could not be rewritten; moveProject returns an error"
        else:
            last = "ok"
            text = "all transcripts rewritten; success" if not failed else "rewrite failures ignored; reported as success"
        desc = f"{prefix}folder at {folder_after}; rewrite {failed} of {len(idx)} failed; {text}"
        outs.append(((folder_after, tuple(new), last), desc))
    return outs


def successors(state, variant):
    out = []
    for target in PATHS:
        for nxt, desc in move(state, target, variant):
            out.append((nxt, f"move to {target}: {desc}"))
    return out


def explore(variant):
    parent = {INITIAL: None}
    order = [INITIAL]
    edges = {}
    queue = deque([INITIAL])
    while queue:
        s = queue.popleft()
        edges[s] = successors(s, variant)
        for nxt, label in edges[s]:
            if nxt not in parent:
                parent[nxt] = (s, label)
                order.append(nxt)
                queue.append(nxt)
    return order, parent, edges


def trace(parent, state, final_label=None):
    steps = []
    s = state
    while parent[s] is not None:
        prev, label = parent[s]
        steps.append((label, s))
        s = prev
    steps.reverse()
    lines = [f"  start: folder={INITIAL[0]}, transcripts={list(INITIAL[1])}"]
    for n, (label, s2) in enumerate(steps, 1):
        lines.append(f"  {n}. {label}\n     -> folder={s2[0]}, transcripts={list(s2[1])}, last={s2[2]}")
    if final_label:
        lines.append(f"  {len(steps) + 1}. {final_label}")
    return "\n".join(lines)


def stale(state):
    folder, cwds, _ = state
    return any(c != folder for c in cwds)


def check(variant):
    order, parent, edges = explore(variant)
    results = {}

    # P1: a successful move leaves every transcript at the folder's path.
    bad = [s for s in order if s[2] == "ok" and stale(s)]
    results["P1 success-is-complete"] = (not bad, bad[0] if bad else None, parent, None)

    # P2: after a failed move to NEW (folder NEW, some transcript still OLD),
    # one more move to NEW must be able to finish.
    def retry_finishes(s):
        if s[0] != NEW or not stale(s):
            return True
        for nxt, label in edges[s]:
            if nxt[0] == NEW and not stale(nxt) and nxt[2] == "ok" and "move to new" in label:
                return True
        return False
    bad = [s for s in order if not retry_finishes(s)]
    refusal = None
    if bad:
        refusal = next((f"again, {label}" for nxt, label in edges[bad[0]]
                        if "move to new" in label and nxt == bad[0]), None)
    results["P2 retry-finishes"] = (not bad, bad[0] if bad else None, parent, refusal)

    # P3: from every reachable stale state, a finished state is reachable.
    goal = [s for s in order if s[0] == NEW and not stale(s)]
    reverse = {s: [] for s in order}
    for s in order:
        for nxt, _ in edges[s]:
            reverse[nxt].append(s)
    can_finish = set(goal)
    queue = deque(goal)
    while queue:
        s = queue.popleft()
        for prev in reverse[s]:
            if prev not in can_finish:
                can_finish.add(prev)
                queue.append(prev)
    bad = [s for s in order if stale(s) and s not in can_finish]
    results["P3 recoverable"] = (not bad, bad[0] if bad else None, parent, None)

    return len(order), results


def report(variant, states, results):
    print(f"== variant {variant}: {states} reachable states")
    verdicts = {}
    for name, (ok, witness, parent, final) in results.items():
        verdicts[name.split()[0]] = "holds" if ok else "violated"
        print(f"  {name}: {'HOLDS' if ok else 'VIOLATED'}")
        if not ok:
            print(trace(parent, witness, final))
    return verdicts


def main(argv):
    expected = None
    if argv[:1] == ["--check"]:
        expected = json.loads(Path(argv[1]).read_text())
        argv = list(expected)
    variants = argv or ["code", "swallow", "finish"]
    verdicts = {}
    for v in variants:
        states, results = check(v)
        verdicts[v] = report(v, states, results)
        print()
    print("summary:")
    for v in variants:
        print(f"  {v:9s} " + "  ".join(f"{k}={val}" for k, val in verdicts[v].items()))
    if expected is None:
        return 0
    changed = {v: (expected[v], verdicts[v]) for v in variants if verdicts[v] != expected[v]}
    for v, (want, got) in changed.items():
        print(f"CHANGED {v}: expected {want}, got {got}")
    print("model matches expected verdicts" if not changed else "model verdicts changed")
    return 1 if changed else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
