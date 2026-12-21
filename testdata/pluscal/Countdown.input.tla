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
====
