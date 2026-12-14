---- MODULE Counter ----
EXTENDS Naturals, TLC
VARIABLE n
Init == n = 0
Next == n' = (n + 1) % 3
Bounded == n <= 2
BelowTwo == n < 2
NoWrap == [][n' >= n]_n
Report == PrintT(n)
====
