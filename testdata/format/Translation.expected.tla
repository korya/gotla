---- MODULE Translation ----
Limit == 1
(* --fair algorithm Example
variables x = 0;
begin
  Add: x := x + 1;
end algorithm; *)
\* BEGIN TRANSLATION (chksum(pcal) = "unchanged" /\ chksum(tla) = "saved")
VARIABLES x,pc
Init==x=0 /\ pc="Add"
Next==x'=x+1 /\ pc'="Done"
\* END TRANSLATION
Inv == x <= Limit
====
