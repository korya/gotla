---- MODULE Proof ----
A(x) ==
    IF x
    THEN TRUE
    ELSE FALSE
THEOREM A(TRUE)
PROOF
<1>1. TRUE
    OBVIOUS
<1>2. QED
    BY <1>1
====
