---- MODULE Switch ----
(* --algorithm SwitchOnce
variables flag = FALSE;
begin
  SetFlag: flag := TRUE;
end algorithm; *)
\* BEGIN TRANSLATION (chksum(pcal) = "2dda068" /\ chksum(tla) = "d625d7e3")
VARIABLES flag, pc

vars == << flag, pc >>

Init == (* Global variables *)
        /\ flag = FALSE
        /\ pc = "SetFlag"

SetFlag == /\ pc = "SetFlag"
           /\ flag' = TRUE
           /\ pc' = "Done"

(* Allow infinite stuttering to prevent deadlock on termination. *)
Terminating == pc = "Done" /\ UNCHANGED vars

Next == SetFlag
           \/ Terminating

Spec == Init /\ [][Next]_vars

Termination == <>(pc = "Done")

\* END TRANSLATION
NeverSet == ~flag
TypeOK == flag \in BOOLEAN
====
