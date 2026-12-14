---- MODULE Terminal ----
VARIABLE x
Init == x = FALSE
Next == ~x /\ x' = TRUE
BooleanState == x \in BOOLEAN
====
