---
name: formal-verify-move-project
description: Check every ordering of the "move project" operation in agentic-manager (transcript rewrites, folder rename, user retry, faults) against three properties, with a Python model, a TLA+ model checked by TLC, and witness tests on the real code. Use when changing MoveProject, writeAtomic, restore, replaceCwd, projectPath, projectKey or the move dialog (moveKey), or when asked whether a move can leave sessions stranded.
---

# Formal check: move project

## The promise and the harm

- **Promise:** a move either leaves every session of the project pointing at the new path, or leaves everything as it was, so the same move can be retried.
- **Harm:** a session whose transcript still names the old folder resumes in the wrong place, and a half-moved project cannot be finished from the TUI. Both happen to the user's conversations, not to a test fixture.
- **Why a test missed it:** the tests in `internal/sessions/move_test.go` cover a clean move and the refusals. None made a transcript rewrite fail, so the path after a failed step never ran.

## Run it

```sh
.claude/skills/formal-verify-move-project/scripts/run.sh
```

It runs three checks and exits 0 only when all three match their recorded baseline.

1. `model/move_project.py --check model/expected.json`: the Python model, every reachable state, for three variants. Stdlib Python only.
2. `model/check_tla.py`: the TLA+ model `tla/MoveProject.tla`, checked by TLC for three configurations, against `model/expected_tla.json`. TLC comes from the jar named by `TLA2TOOLS_JAR`, else `<repo>/.verify/tools/tla2tools.jar`, else the newest `~/.cache/*/tla2tools*.jar`. Java must be on the PATH.
3. `go test -tags formalwitness -run TestMoveFormal -count=1 ./internal/sessions`: the witness tests in `internal/sessions/move_formal_witness_test.go`, which run the real `MoveProject` against injected faults. The `formalwitness` tag keeps them out of the normal `go test ./...`.

## What is checked

Scope: one project folder with two transcripts, a user who moves it between the old and the new path, and faults on each transcript rewrite and on the folder rename. Checked exhaustively in that scope. A bystander project is not modelled.

| Property | Plain sentence | Code now | Earlier order (`renamefirst`) |
| --- | --- | --- | --- |
| P1 success-is-complete | A move that reports success leaves every transcript at the folder's path. | holds | holds |
| P2 retry-finishes | After a failed move, one more move to the same target can finish it. | holds | **violated** |
| P3 recoverable | From every stranded state, a state with nothing stale can be reached by moves. | holds | holds |

P3 is checked by the Python model only. The TLA+ model checks P1 and P2.

`swallow` is a deliberate break: rewrite failures are ignored and the folder is renamed anyway. It must violate P1 and P2, which proves the checks can fail.

### What was found, and the fix

The earlier `MoveProject` renamed the folder first and rewrote the transcripts after. When one rewrite failed, the folder had already moved, so the project stayed at the new path with one transcript still on the old path. A retry to the new path was refused with `that is the project's current path`, even with the fault gone. The model's shortest counterexample for that order:

```
  start: folder=old, transcripts=['old', 'old']
  1. move to new: folder at new; rewrite 1 of 2 failed; 1 transcript(s) could not be rewritten; MoveProject returns an error
     -> folder=new, transcripts=['new', 'old'], last=err
  2. again, move to new: refused: 'that is the project's current path' (target new is the folder's path)
```

The fix now in `internal/sessions/move.go`:

- Every transcript is read before anything changes. An unreadable one refuses the move.
- The transcripts are rewritten first, keeping their original bytes in memory.
- The folder is renamed last.
- Any failure puts every changed transcript back from the saved bytes, so the project is unchanged and the same move can be retried.

The witnesses `TestMoveFormalFailureIsUndone` and `TestMoveFormalUnreadableRefused` check that on the real code. The Python and TLA+ `code` variants check the same order.

## How the models map to the code

Each part of `model/move_project.py` and `tla/MoveProject.tla` names the code it stands for:

- user move through `moveKey` to `MoveProject`;
- the refusal `newKey == project` in `MoveProject`;
- the from-path from `projectPath`;
- the early return when no transcript points at the folder;
- each transcript rewrite through `replaceCwd` and `writeAtomic`, which may fail; a failed step puts the changed transcripts back through `restore`;
- the folder rename, which may fail; a failed rename also puts the transcripts back.

Variants: `code` is what `internal/sessions/move.go` does now. `renamefirst` is the earlier order, kept so the check keeps proving the finding. `swallow` is the deliberate break. The Python model has all three. The TLA+ model has all three, selected by the `Mode` constant in `tla/MoveProject.cfg`, `tla/MoveProjectRenameFirst.cfg` and `tla/MoveProjectSwallow.cfg`.

## What it does not cover

- Restoring the transcripts also failing. The model assumes the restore works. If it does not, `MoveProject` returns an error that says the transcripts could not be restored and names the folder to check. That double fault is not modelled and has no witness.
- A rename failure after the rewrites. The model covers it, but no witness injects it, because the destination check runs first and only a race could make the rename fail.
- Claude running in the project: `projectRunning` is assumed false.
- A project that already exists at the target path. That refusal is not modelled.
- Other projects, and whether they stay untouched.
- Claude writing to a transcript at the same time. Concurrent writers are not modelled.
- The `<uuid>/` folders and `memory/` that move with the project folder.
- A crash between two system calls inside one write. Each file write is assumed to be atomic.
- Scope beyond two transcripts.

A pass covers this scope, not the whole move feature.

## Tool choice

Two models of the same design, on purpose. The Python model runs anywhere with Python 3, has the P3 check, and is what the variants live in. The TLA+ model is checked by TLC, the tool TLA+ is built around. It is the one to read with `/statechart`, which checks a TLA+ model with TLC itself and reports each violation as a shortest bug path. When a TLA+ result changes, point `/statechart` at `tla/MoveProject.tla` and read its report, and use its own commands and options, not copies from here. This skill does not call `/statechart` itself, because that skill is user-invoked.

## Coverage and sync

- Covered code: `MoveProject`, `writeAtomic`, `restore` and `replaceCwd` in `internal/sessions/move.go`, `ProjectPath` and `ProjectKey` in `internal/sessions/paths.go`, and the TUI entry `moveKey` in `internal/tui/keys.go`.
- Witnesses: `internal/sessions/move_formal_witness_test.go`.
- Python model and expectations: `model/move_project.py`, `model/expected.json`.
- TLA+ model, runner and expectations: `tla/MoveProject.tla`, `tla/MoveProject.cfg`, `tla/MoveProjectRenameFirst.cfg`, `tla/MoveProjectSwallow.cfg`, `model/check_tla.py`, `model/expected_tla.json`.
- Sync commit: `f716b58`, the commit against which the verdicts above were produced.

## When a change touches the covered code

1. Run `scripts/run.sh`.
2. If a model prints `CHANGED`, read the counterexample in the output. For the TLA+ model, also run `/statechart` on `tla/MoveProject.tla`. Decide whether the code or the model is wrong. Do not weaken a property or edit an expected file just to pass. Update an expected file only when the change is intended and the new verdict is understood.
3. If `TestMoveFormalFailureIsUndone` fails, a failed move no longer puts the transcripts back, or the fault path changed. Update the witness, both models and both expected files together, and say so in the commit.
4. Move the sync commit forward in this file only after `run.sh` exits 0 at the new commit, and say why.
