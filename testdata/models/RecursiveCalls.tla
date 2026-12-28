---- MODULE RecursiveCalls ----
EXTENDS Integers

VARIABLE x
Init == x = 0
Next == x' = (x + 1) % 4

RECURSIVE Cost(_), Walk(_)
Cost(z) == IF z = 0 THEN 0 ELSE 1 + Cost(z - 1)
Walk(k) == IF k = 0 THEN x < 2 ELSE Cost(4) = 4 /\ Walk(k - 1)
Check == Walk(255)
====
