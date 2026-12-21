---- MODULE DoubleWrite ----
(* --algorithm DoubleWrite
variable x = FALSE;
begin
  Step: x := TRUE;
        x := FALSE;
end algorithm; *)
====
