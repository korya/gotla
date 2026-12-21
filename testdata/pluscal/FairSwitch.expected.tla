---- MODULE FairSwitch ----
(* --fair algorithm SwitchOnce {
variables flag = FALSE;
{ SetFlag: flag := TRUE; }
} *)
\* BEGIN TRANSLATION (chksum(pcal) = "2dda068" /\ chksum(tla) = "9d3fe68c")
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

Spec == /\ Init /\ [][Next]_vars
        /\ WF_vars(Next)

Termination == <>(pc = "Done")

\* END TRANSLATION
====
