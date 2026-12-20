---- MODULE MoveProject ----
EXTENDS Naturals

CONSTANTS Old, New, Mode

Idx == {1, 2}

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

MoveRenameFirst(t) ==
  \/ /\ t = folder
     /\ last' = "err"
     /\ UNCHANGED <<folder, cwd>>
  \/ /\ t /= folder
     /\ last' = "err"
     /\ UNCHANGED <<folder, cwd>>
  \/ /\ t /= folder
     /\ ~(\E i \in Idx : cwd[i] = folder)
     /\ folder' = t
     /\ last' = "ok"
     /\ UNCHANGED cwd
  \/ /\ t /= folder
     /\ \E i \in Idx : cwd[i] = folder
     /\ \E F \in SUBSET {i \in Idx : cwd[i] = folder} :
          /\ folder' = t
          /\ cwd' = [i \in Idx |-> IF cwd[i] = folder /\ i \notin F THEN t ELSE cwd[i]]
          /\ last' = IF F = {} THEN "ok" ELSE "err"

MoveRewriteFirst(t) ==
  \/ /\ t = folder
     /\ last' = "err"
     /\ UNCHANGED <<folder, cwd>>
  \/ /\ t /= folder
     /\ \E F \in SUBSET {i \in Idx : cwd[i] = folder} :
          \/ /\ Mode = "swallow"
             /\ cwd' = [i \in Idx |-> IF cwd[i] = folder /\ i \notin F THEN t ELSE cwd[i]]
             /\ \/ /\ folder' = t
                   /\ last' = "ok"
                \/ /\ folder' = folder
                   /\ last' = "err"
          \/ /\ Mode = "code"
             /\ F = {}
             /\ cwd' = [i \in Idx |-> IF cwd[i] = folder THEN t ELSE cwd[i]]
             /\ \/ /\ folder' = t
                   /\ last' = "ok"
                \/ /\ UNCHANGED <<folder, cwd>>
                   /\ last' = "err"
          \/ /\ Mode = "code"
             /\ F /= {}
             /\ UNCHANGED <<folder, cwd>>
             /\ last' = "err"

Move(t) ==
  /\ target' = t
  /\ IF Mode = "renamefirst" THEN MoveRenameFirst(t) ELSE MoveRewriteFirst(t)

Next == \E t \in {Old, New} : Move(t)

Spec == Init /\ [][Next]_vars

P1 == (last = "ok") => ~Stale

CanFinish ==
  ENABLED (Move(target) /\ last' = "ok" /\ folder' = target /\ \A i \in Idx : cwd'[i] = target)
P2 == (last = "err" /\ Stale) => CanFinish

====
