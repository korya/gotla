---- MODULE Countdown ----
EXTENDS Naturals, Sequences
(* --algorithm Countdown {
variables done = FALSE;
procedure Count(n) {
  Test: if (n > 0) {
    call Count(n - 1);
    Resume: return;
  } else {
    done := TRUE;
    return;
  }
}
{ Start: call Count(2);
  Stop: skip; }
} *)
\* BEGIN TRANSLATION (chksum(pcal) = "41a211c8" /\ chksum(tla) = "6cc54d90")
CONSTANT defaultInitValue
VARIABLES done, pc, stack, n

vars == << done, pc, stack, n >>

Init == (* Global variables *)
        /\ done = FALSE
        (* Procedure Count *)
        /\ n = defaultInitValue
        /\ stack = << >>
        /\ pc = "Start"

Test == /\ pc = "Test"
        /\ IF n > 0
              THEN /\ /\ n' = n - 1
                      /\ stack' = << [ procedure |->  "Count",
                                       pc        |->  "Resume",
                                       n         |->  n ] >>
                                   \o stack
                   /\ pc' = "Test"
                   /\ done' = done
              ELSE /\ done' = TRUE
                   /\ pc' = Head(stack).pc
                   /\ n' = Head(stack).n
                   /\ stack' = Tail(stack)

Resume == /\ pc = "Resume"
          /\ pc' = Head(stack).pc
          /\ n' = Head(stack).n
          /\ stack' = Tail(stack)
          /\ done' = done

Count == Test \/ Resume

Start == /\ pc = "Start"
         /\ /\ n' = 2
            /\ stack' = << [ procedure |->  "Count",
                             pc        |->  "Stop",
                             n         |->  n ] >>
                         \o stack
         /\ pc' = "Test"
         /\ done' = done

Stop == /\ pc = "Stop"
        /\ TRUE
        /\ pc' = "Done"
        /\ UNCHANGED << done, stack, n >>

(* Allow infinite stuttering to prevent deadlock on termination. *)
Terminating == pc = "Done" /\ UNCHANGED vars

Next == Count \/ Start \/ Stop
           \/ Terminating

Spec == Init /\ [][Next]_vars

Termination == <>(pc = "Done")

\* END TRANSLATION
====
