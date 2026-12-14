---- MODULE MoveProject ----
(*
  TLA+ port of model/move_project.py, for TLC.
  Code: moveProject in main.go. One project folder, two transcripts, a user who
  moves the folder between two paths. Each folder rename and each transcript
  rewrite may fail; a failed rewrite leaves that transcript unchanged and is
  counted, as rewriteCwdFile and moveProject do.

  Mode = "code"    what main.go does
  Mode = "swallow" rewrite failures are reported as success (a deliberate break)
*)
EXTENDS Naturals

CONSTANTS Old, New, Mode

Idx == {1, 2}                        \* the two transcripts

VARIABLES folder, cwd, last
vars == <<folder, cwd, last>>

Stale == \E i \in Idx : cwd[i] /= folder

Init ==
  /\ folder = Old
  /\ cwd = [i \in Idx |-> Old]
  /\ last = "none"

TypeOK ==
  /\ folder \in {Old, New}
  /\ cwd \in [Idx -> {Old, New}]
  /\ last \in {"none", "ok", "err"}

\* One user move to target t. Mirrors moveProject in main.go.
Move(t) ==
  \/ \* refused: "that is the project's current path" (newKey == project)
     /\ t = folder
     /\ last' = "err"
     /\ UNCHANGED <<folder, cwd>>
  \/ \* the folder rename fails: nothing changes
     /\ t /= folder
     /\ last' = "err"
     /\ UNCHANGED <<folder, cwd>>
  \/ \* renamed; no transcript points at the folder, so nothing is rewritten
     /\ t /= folder
     /\ ~(\E i \in Idx : cwd[i] = folder)
     /\ folder' = t
     /\ last' = "ok"
     /\ UNCHANGED cwd
  \/ \* renamed; each transcript pointing at the folder is rewritten, any may fail
     /\ t /= folder
     /\ \E i \in Idx : cwd[i] = folder
     /\ \E F \in SUBSET {i \in Idx : cwd[i] = folder} :
          /\ folder' = t
          /\ cwd' = [i \in Idx |-> IF cwd[i] = folder /\ i \notin F THEN t ELSE cwd[i]]
          /\ last' = IF F = {} \/ Mode = "swallow" THEN "ok" ELSE "err"

Next == \E t \in {Old, New} : Move(t)

Spec == Init /\ [][Next]_vars

\* P1 success-is-complete: a successful move leaves no transcript on another path.
P1 == (last = "ok") => ~Stale

\* P2 retry-finishes: in a stalled state at New, a move to New can end with every
\* transcript at New and a success.
CanFinishNew ==
  ENABLED (Move(New) /\ last' = "ok" /\ folder' = New /\ \A i \in Idx : cwd'[i] = New)
P2 == (folder = New /\ Stale) => CanFinishNew

====
