---- MODULE Seeds ----
EXTENDS Naturals
VARIABLE n
Init == n \in {0, 1, 2}
Next == UNCHANGED n
BelowTwo == n < 2
====
