---- MODULE Workers ----
(* --algorithm Workers {
variables done = {};
fair+ process (worker \in {1, 2}) {
  Wait:- await TRUE;
  Add: done := done \cup {self};
}
} *)
\* BEGIN TRANSLATION (chksum(pcal) = "6753ce9e" /\ chksum(tla) = "a76219fc")
VARIABLES done, pc

vars == << done, pc >>

ProcSet == ({1, 2})

Init == (* Global variables *)
        /\ done = {}
        /\ pc = [self \in ProcSet |-> "Wait"]

Wait(self) == /\ pc[self] = "Wait"
              /\ TRUE
              /\ pc' = [pc EXCEPT ![self] = "Add"]
              /\ done' = done

Add(self) == /\ pc[self] = "Add"
             /\ done' = (done \cup {self})
             /\ pc' = [pc EXCEPT ![self] = "Done"]

worker(self) == Wait(self) \/ Add(self)

(* Allow infinite stuttering to prevent deadlock on termination. *)
Terminating == /\ \A self \in ProcSet: pc[self] = "Done"
               /\ UNCHANGED vars

Next == (\E self \in {1, 2}: worker(self))
           \/ Terminating

Spec == /\ Init /\ [][Next]_vars
        /\ \A self \in {1, 2} : SF_vars((pc[self] # "Wait") /\ worker(self))

Termination == <>(\A self \in ProcSet: pc[self] = "Done")

\* END TRANSLATION
====
