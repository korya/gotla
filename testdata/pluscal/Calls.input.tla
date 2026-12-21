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
====
