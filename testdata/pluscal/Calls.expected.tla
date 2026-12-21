---- MODULE Calls ----
EXTENDS Naturals, Sequences
(* --algorithm Calls
variables x = 0;
procedure Inc(a)
begin
  Add: x := x + a;
       return;
end procedure;
begin
  Start: call Inc(1);
  Stop: skip;
end algorithm; *)
\* BEGIN TRANSLATION (chksum(pcal) = "be057350" /\ chksum(tla) = "d977817b")
CONSTANT defaultInitValue
VARIABLES x, pc, stack, a

vars == << x, pc, stack, a >>

Init == (* Global variables *)
        /\ x = 0
        (* Procedure Inc *)
        /\ a = defaultInitValue
        /\ stack = << >>
        /\ pc = "Start"

Add == /\ pc = "Add"
       /\ x' = x + a
       /\ pc' = Head(stack).pc
       /\ a' = Head(stack).a
       /\ stack' = Tail(stack)

Inc == Add

Start == /\ pc = "Start"
         /\ /\ a' = 1
            /\ stack' = << [ procedure |->  "Inc",
                             pc        |->  "Stop",
                             a         |->  a ] >>
                         \o stack
         /\ pc' = "Add"
         /\ x' = x

Stop == /\ pc = "Stop"
        /\ TRUE
        /\ pc' = "Done"
        /\ UNCHANGED << x, stack, a >>

(* Allow infinite stuttering to prevent deadlock on termination. *)
Terminating == pc = "Done" /\ UNCHANGED vars

Next == Inc \/ Start \/ Stop
           \/ Terminating

Spec == Init /\ [][Next]_vars

Termination == <>(pc = "Done")

\* END TRANSLATION
====
