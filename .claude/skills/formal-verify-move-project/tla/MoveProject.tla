---- MODULE MoveProject ----
(*
  TLA+ port of model/move_project.py, for TLC.
  Code: MoveProject in internal/sessions/move.go. One project folder, two transcripts, a user who
  moves the folder between two paths. Each transcript rewrite and the folder
  rename may fail. target records the path of the last move.

  Mode = "code"        what internal/sessions/move.go does now: rewrite first, rename last; a failed
                       step puts every changed transcript back
  Mode = "renamefirst" the earlier order: rename, then rewrite; a failed rewrite
                       leaves the folder at the new path (the finding)
  Mode = "swallow"     rewrite failures are ignored and the rename still happens
                       (a deliberate break)
*)
EXTENDS Naturals

CONSTANTS Old, New, Mode

Idx == {1, 2}                        \* the two transcripts

VARIABLES folder, cwd, last, target
vars == <<folder, cwd, last, target>>

Stale == \E i \in Idx : cwd[i] /= folder

Init ==
  /\ folder = Old
  /\ cwd = [i \in Idx |-> Old]
  /\ last = "none"
  /\ target = "none"

TypeOK ==
  /\ folder \in {Old, New}
  /\ cwd \in [Idx -> {Old, New}]
  /\ last \in {"none", "ok", "err"}
  /\ target \in {"none", Old, New}

\* The earlier order: the folder is renamed before the transcripts are rewritten.
MoveRenameFirst(t) ==
  \/ /\ t = folder
     /\ last' = "err"
     /\ UNCHANGED <<folder, cwd>>
  \/ /\ t /= folder                  \* the folder rename fails
     /\ last' = "err"
     /\ UNCHANGED <<folder, cwd>>
  \/ /\ t /= folder                  \* renamed; nothing points at the folder
     /\ ~(\E i \in Idx : cwd[i] = folder)
     /\ folder' = t
     /\ last' = "ok"
     /\ UNCHANGED cwd
  \/ /\ t /= folder                  \* renamed; each transcript at the folder may fail
     /\ \E i \in Idx : cwd[i] = folder
     /\ \E F \in SUBSET {i \in Idx : cwd[i] = folder} :
          /\ folder' = t
          /\ cwd' = [i \in Idx |-> IF cwd[i] = folder /\ i \notin F THEN t ELSE cwd[i]]
          /\ last' = IF F = {} THEN "ok" ELSE "err"

\* The fixed order: rewrite first, rename last, undo everything on any failure.
MoveRewriteFirst(t) ==
  \/ /\ t = folder
     /\ last' = "err"
     /\ UNCHANGED <<folder, cwd>>
  \/ /\ t /= folder
     /\ \E F \in SUBSET {i \in Idx : cwd[i] = folder} :
          \/ /\ Mode = "swallow"       \* failures ignored; the rename always runs
             /\ cwd' = [i \in Idx |-> IF cwd[i] = folder /\ i \notin F THEN t ELSE cwd[i]]
             /\ \/ /\ folder' = t
                   /\ last' = "ok"
                \/ /\ folder' = folder
                   /\ last' = "err"
          \/ /\ Mode = "code"
             /\ F = {}                 \* every rewrite succeeded
             /\ cwd' = [i \in Idx |-> IF cwd[i] = folder THEN t ELSE cwd[i]]
             /\ \/ /\ folder' = t      \* the rename succeeds
                   /\ last' = "ok"
                \/ /\ UNCHANGED <<folder, cwd>>   \* the rename fails; changes put back
                   /\ last' = "err"
          \/ /\ Mode = "code"
             /\ F /= {}                \* a rewrite failed; changes put back
             /\ UNCHANGED <<folder, cwd>>
             /\ last' = "err"

Move(t) ==
  /\ target' = t
  /\ IF Mode = "renamefirst" THEN MoveRenameFirst(t) ELSE MoveRewriteFirst(t)

Next == \E t \in {Old, New} : Move(t)

Spec == Init /\ [][Next]_vars

\* P1 success-is-complete: a successful move leaves no transcript on another path.
P1 == (last = "ok") => ~Stale

\* P2 retry-finishes: after a failed move, one more move to the same target can
\* end with every transcript at that target and a success.
CanFinish ==
  ENABLED (Move(target) /\ last' = "ok" /\ folder' = target /\ \A i \in Idx : cwd'[i] = target)
P2 == (last = "err" /\ Stale) => CanFinish

====
