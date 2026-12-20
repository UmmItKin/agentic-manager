#!/usr/bin/env python3

import json
import sys
from collections import deque
from itertools import product
from pathlib import Path

OLD, NEW = "old", "new"
PATHS = (OLD, NEW)
INITIAL = (OLD, (OLD, OLD), "none", None)


def other(path):
    return NEW if path == OLD else OLD


def stale(state):
    folder, cwds = state[0], state[1]
    return any(c != folder for c in cwds)


def outcomes(folder, cwds, t, variant):
    if t == folder:
        return [(folder, cwds, "err",
                 f"refused: 'that is the project's current path' (target {t} is the folder's path)")]
    if variant == "renamefirst":
        return rename_first(folder, cwds, t)
    return rewrite_first(folder, cwds, t, variant)


def rename_first(folder, cwds, t):
    outs = [(folder, cwds, "err", "folder rename fails: nothing changes, error returned")]
    if folder not in cwds:
        outs.append((t, cwds, "ok", f"folder renamed to {t}; no transcript points at {folder}, nothing rewritten"))
        return outs
    idx = [i for i, c in enumerate(cwds) if c == folder]
    for faults in product((False, True), repeat=len(idx)):
        new, failed = list(cwds), 0
        for i, bad in zip(idx, faults):
            if bad:
                failed += 1
            else:
                new[i] = t
        last = "err" if failed else "ok"
        desc = (f"folder renamed to {t}; {failed} of {len(idx)} rewrites failed; "
                + ("moveProject returns an error" if failed else "all transcripts rewritten; success"))
        outs.append((t, tuple(new), last, desc))
    return outs


def rewrite_first(folder, cwds, t, variant):
    from_path = folder if folder in cwds else None
    idx = [] if from_path is None else [i for i, c in enumerate(cwds) if c == from_path]
    outs = []
    for faults in product((False, True), repeat=len(idx)):
        new, failed = list(cwds), 0
        for i, bad in zip(idx, faults):
            if bad:
                failed += 1
            else:
                new[i] = t
        new = tuple(new)
        if variant == "swallow":
            outs.append((t, new, "ok", f"{failed} rewrite(s) failed but ignored; folder renamed; success"))
            outs.append((folder, new, "err", f"{failed} rewrite(s) failed but ignored; folder rename fails"))
            continue
        if failed == 0:
            outs.append((t, new, "ok", f"all {len(idx)} rewrites ok; folder renamed to {t}; success"))
            outs.append((folder, cwds, "err",
                         "all rewrites ok, then the folder rename fails; the transcripts are put back; error returned"))
        else:
            outs.append((folder, cwds, "err",
                         f"{failed} of {len(idx)} rewrites failed; the changed transcripts are put back; "
                         "moveProject returns an error, the move can be retried"))
    return outs


def successors(state, variant):
    out = []
    for t in PATHS:
        for folder, cwds, last, desc in outcomes(state[0], state[1], t, variant):
            out.append(((folder, cwds, last, t), f"move to {t}: {desc}"))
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


def can_finish(state, variant):
    t = state[3]
    return any(folder == t and last == "ok" and all(c == t for c in cwds)
               for folder, cwds, last, _ in outcomes(state[0], state[1], t, variant))


def check(variant):
    order, parent, edges = explore(variant)
    results = {}

    bad = [s for s in order if s[2] == "ok" and stale(s)]
    results["P1 success-is-complete"] = (not bad, bad[0] if bad else None, parent, None)

    bad = [s for s in order if s[2] == "err" and stale(s) and not can_finish(s, variant)]
    refusal = None
    if bad:
        refusal = next((f"again, {label}" for nxt, label in edges[bad[0]]
                        if nxt == bad[0] and "refused" in label), None)
    results["P2 retry-finishes"] = (not bad, bad[0] if bad else None, parent, refusal)

    goal = [s for s in order if not stale(s)]
    reverse = {s: [] for s in order}
    for s in order:
        for nxt, _ in edges[s]:
            reverse[nxt].append(s)
    can_reach = set(goal)
    queue = deque(goal)
    while queue:
        s = queue.popleft()
        for prev in reverse[s]:
            if prev not in can_reach:
                can_reach.add(prev)
                queue.append(prev)
    bad = [s for s in order if stale(s) and s not in can_reach]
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
    variants = argv or ["code", "renamefirst", "swallow"]
    verdicts = {}
    for v in variants:
        states, results = check(v)
        verdicts[v] = report(v, states, results)
        print()
    print("summary:")
    for v in variants:
        print(f"  {v:11s} " + "  ".join(f"{k}={val}" for k, val in verdicts[v].items()))
    if expected is None:
        return 0
    changed = {v: (expected[v], verdicts[v]) for v in variants if verdicts[v] != expected[v]}
    for v, (want, got) in changed.items():
        print(f"CHANGED {v}: expected {want}, got {got}")
    print("model matches expected verdicts" if not changed else "model verdicts changed")
    return 1 if changed else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
