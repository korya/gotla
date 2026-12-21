---- MODULE ConsensusMarkers ----
N == 2
(* --algorithm Simple
variable x = 0;
begin Set: x := 1; end algorithm; *)
\***** BEGIN TRANSLATION
VARIABLES x,pc
Init==x=0 /\ pc="Set"
Next==x'=1 /\ pc'="Done"
\***** END TRANSLATION
Inv == x <= N
====
