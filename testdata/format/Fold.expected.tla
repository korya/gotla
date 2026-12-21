---- MODULE Fold ----
EXTENDS Naturals
VARIABLE x
RECURSIVE Sum(_, _)
Sum(F(_), n) ==
    IF n = 0
    THEN 0
    ELSE F(n) + Sum(F, n - 1)

Outer(i) ==
    LET Add(j) == i + j + x
    IN Sum(Add, 2)

Init == x = 0
Next == x' = (x + 1) % 5
Inv == Sum(Outer, 3) = 21 + 6 * x
====
