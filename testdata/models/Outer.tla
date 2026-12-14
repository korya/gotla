---- MODULE Outer ----
VARIABLE x
Init == x = FALSE
Next == x' = ~x
P == \/ /\ FALSE
        /\ \/ FALSE
     \/ TRUE
====
