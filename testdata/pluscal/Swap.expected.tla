---- MODULE Swap ----
(* --algorithm Swap
variables x = 1, y = 2;
macro Exchange(a, b)
begin
  a := b || b := a;
end macro;
begin
  Step: Exchange(x, y);
end algorithm; *)
\* BEGIN TRANSLATION (chksum(pcal) = "773718a8" /\ chksum(tla) = "76fd5be0")
VARIABLES x, y, pc

vars == << x, y, pc >>

Init == (* Global variables *)
        /\ x = 1
        /\ y = 2
        /\ pc = "Step"

Step == /\ pc = "Step"
        /\ /\ x' = y
           /\ y' = x
        /\ pc' = "Done"

(* Allow infinite stuttering to prevent deadlock on termination. *)
Terminating == pc = "Done" /\ UNCHANGED vars

Next == Step
           \/ Terminating

Spec == Init /\ [][Next]_vars

Termination == <>(pc = "Done")

\* END TRANSLATION
====
