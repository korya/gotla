---- MODULE Names ----
(* --algorithm Names
process left = 1
variable v = FALSE;
begin
  Step: v := TRUE;
end process;
process right = 2
variable v = TRUE;
begin
  Step: v := FALSE;
end process;
end algorithm; *)
\* BEGIN TRANSLATION (chksum(pcal) = "a9a6037e" /\ chksum(tla) = "ce2a7f41")
\* Label Step of process left at line 6 col 9 changed to Step_
\* Process variable v of process left at line 4 col 10 changed to v_
VARIABLES pc, v_, v

vars == << pc, v_, v >>

ProcSet == {1} \cup {2}

Init == (* Process left *)
        /\ v_ = FALSE
        (* Process right *)
        /\ v = TRUE
        /\ pc = [self \in ProcSet |-> CASE self = 1 -> "Step_"
                                        [] self = 2 -> "Step"]

Step_ == /\ pc[1] = "Step_"
         /\ v_' = TRUE
         /\ pc' = [pc EXCEPT ![1] = "Done"]
         /\ v' = v

left == Step_

Step == /\ pc[2] = "Step"
        /\ v' = FALSE
        /\ pc' = [pc EXCEPT ![2] = "Done"]
        /\ v_' = v_

right == Step

(* Allow infinite stuttering to prevent deadlock on termination. *)
Terminating == /\ \A self \in ProcSet: pc[self] = "Done"
               /\ UNCHANGED vars

Next == left \/ right
           \/ Terminating

Spec == Init /\ [][Next]_vars

Termination == <>(\A self \in ProcSet: pc[self] = "Done")

\* END TRANSLATION
====
