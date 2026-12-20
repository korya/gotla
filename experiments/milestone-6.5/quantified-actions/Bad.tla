---- MODULE Bad ----
EXTENDS Naturals
VARIABLES active, flag
Node == 1..2
Init == active = <<TRUE>> /\ flag = FALSE
Wake(i,j) == /\ active[i]
             /\ active' = [active EXCEPT ![j] = TRUE]
             /\ UNCHANGED flag
Next == (\E i,j \in Node: Wake(i,j)) \/ (flag /\ UNCHANGED <<active,flag>>)
====
