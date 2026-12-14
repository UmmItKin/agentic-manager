---
name: formal-verify-move-project
description: Check every ordering of the "move project" operation in agentic-manager (folder rename, per-transcript rewrite, user retry, rewrite faults) against three properties, with a Python model, a TLA+ model checked by TLC, and witness tests on the real code. Use when changing moveProject, rewriteCwdFile, replaceCwd, projectPath, projectKey or the move dialog (moveKey), or when asked whether a move can leave sessions stranded.
---

# Formal check: move project

## The promise and the harm

- **Promise:** a move either leaves every session of the project pointing at the new path, or leaves the project in a state the user can finish from the same dialog.
- **Harm:** a session whose transcript still names the old folder resumes in the wrong place, and a half-moved project cannot be finished from the TUI. Both happen to the user's conversations, not to a test fixture.
- **Why a test misses it:** the tests in `main_test.go` cover a clean move and the refusals. None makes a transcript rewrite fail, so the path after a failed rewrite never runs.

## Run it

```sh
.claude/skills/formal-verify-move-project/scripts/run.sh
```

It runs three checks and exits 0 only when all three match their recorded baseline.

1. `model/move_project.py --check model/expected.json`: the Python model, every reachable state, for three variants. Stdlib Python only.
2. `model/check_tla.py`: the TLA+ model `tla/MoveProject.tla`, checked by TLC for two configurations, against `model/expected_tla.json`. TLC comes from the jar named by `TLA2TOOLS_JAR`, else `<repo>/.verify/tools/tla2tools.jar`, else the newest `~/.cache/*/tla2tools*.jar`. Java must be on the PATH.
3. `go test -tags formalwitness -run TestMoveFormal -count=1 .`: the witness tests in `move_formal_witness_test.go`, which run the real `moveProject` against an injected fault. The `formalwitness` tag keeps them out of the normal `go test ./...`.

## What is checked

Scope: one project folder with two transcripts, a user who moves it between the old and the new path, and faults on the folder rename and on each transcript rewrite. Checked exhaustively in that scope. A bystander project is not modelled.

| Property | Plain sentence | Code now |
| --- | --- | --- |
| P1 success-is-complete | A move that reports success leaves every transcript at the folder's path. | holds |
| P2 retry-finishes | After a failed move to the new path, one more move to the new path can finish it. | **violated** |
| P3 recoverable | From any stranded state, the new path can be reached by some sequence of moves. | holds (only by moving back first) |

P3 is checked by the Python model only. The TLA+ model checks P1 and P2.

### The finding (P2)

The first move renames the folder, then one transcript fails to rewrite. The move returns an error and the project stays under the new path. Moving to the new path again is refused with `that is the project's current path`. Even with the fault gone, the refusal stays, because the retry compares against the folder's own path. The model's shortest counterexample:

```
  start: folder=old, transcripts=['old', 'old']
  1. move to new: folder at new; rewrite 1 of 2 failed; 1 transcript(s) could not be rewritten; moveProject returns an error
     -> folder=new, transcripts=['new', 'old'], last=err
  2. again, move to new: refused: 'that is the project's current path' (target new is the folder's path)
```

TLC finds the same break in the TLA+ model (`Invariant P2 is violated`, starting from the same initial state), and the same 11 reachable states.

The witness `TestMoveFormalStallWitness` reproduces it on the real code and then checks the recovery: moving back to the old path and then to the new path finishes the job. That is why P3 holds and P2 does not.

The code has not been changed. Any fix belongs to the user to ask for. The `finish` variant in the Python model is a sketch of one fix: a move to the folder's own path rewrites the transcripts still on the other path. Under that variant, all three properties hold.

## How the models map to the code

Each part of `model/move_project.py` and `tla/MoveProject.tla` names the code it stands for:

- user move through `moveKey` to `moveProject`;
- the refusal `newKey == project` in `moveProject`;
- the from-path from `projectPath`;
- the early return when no transcript points at the folder;
- the folder rename, which may fail with no change;
- each transcript rewrite through `rewriteCwdFile` and `replaceCwd`, which may fail; a failure is counted;
- the result: failures become the error `moved, but N transcripts could not be rewritten`.

Variants, each one change from the code: `code` is what `main.go` does, `swallow` reports rewrite failures as success (a deliberate break, so the checks are seen to fail), and `finish` is the fix sketch above. The Python model has all three. The TLA+ model has `code` and `swallow`, selected by the `Mode` constant in `tla/MoveProject.cfg` and `tla/MoveProjectSwallow.cfg`.

## What it does not cover

- Claude running in the project: `projectRunning` is assumed false.
- A project that already exists at the target path. That refusal is not modelled.
- Other projects, and whether they stay untouched.
- Claude writing to a transcript at the same time. Concurrent writers are not modelled.
- The `<uuid>/` folders and `memory/` that move with the project folder.
- A crash between two system calls inside one rewrite. Each file rewrite is assumed to be atomic.
- Scope beyond two transcripts.

A pass covers this scope, not the whole move feature.

## Tool choice

Two models of the same design, on purpose. The Python model runs anywhere with Python 3, has the P3 check, and is what the variants and the fix sketch live in. The TLA+ model is checked by TLC, the tool TLA+ is built around. It is the one to read with `/statechart`, which checks a TLA+ model with TLC itself and reports each violation as a shortest bug path. When a TLA+ result changes, point `/statechart` at `tla/MoveProject.tla` and read its report, and use its own commands and options, not copies from here. This skill does not call `/statechart` itself, because that skill is user-invoked.

## Coverage and sync

- Covered code: `main.go` functions `moveProject`, `projectPath`, `projectKey`, `rewriteCwdFile`, `replaceCwd`, and the TUI entry `moveKey`.
- Witnesses: `move_formal_witness_test.go`.
- Python model and expectations: `model/move_project.py`, `model/expected.json`.
- TLA+ model, runner and expectations: `tla/MoveProject.tla`, `tla/MoveProject.cfg`, `tla/MoveProjectSwallow.cfg`, `model/check_tla.py`, `model/expected_tla.json`.
- Sync commit: `0512248`, the commit against which the verdicts above were produced.

## When a change touches the covered code

1. Run `scripts/run.sh`.
2. If a model prints `CHANGED`, read the counterexample in the output. For the TLA+ model, also run `/statechart` on `tla/MoveProject.tla`. Decide whether the code or the model is wrong. Do not weaken a property or edit an expected file just to pass. Update an expected file only when the change is intended and the new verdict is understood.
3. If `TestMoveFormalStallWitness` fails, the stall is gone or the fault path changed. Update the witness, both models and both expected files together, and say so in the commit.
4. Move the sync commit forward in this file only after `run.sh` exits 0 at the new commit, and say why.
