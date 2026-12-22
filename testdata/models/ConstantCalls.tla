---- MODULE ConstantCalls ----
EXTENDS Naturals, FiniteSets, TLC
VARIABLE x
Nodes == 0..2
Edge == [i, j \in Nodes |-> i # j]
Neighbors(n) == {j \in Nodes : Edge[n,j]}
Degree(n) == Cardinality(Neighbors(n))
RECURSIVE Sum(_)
Sum(n) == IF n = 0 THEN 0 ELSE n + Sum(n-1)
Init == x = 0
Next == x' = (x+1) % 3
Safe == /\ Neighbors(x) = Nodes \ {x}
        /\ \A n \in Nodes : Sum(Degree(n)) + x = 3 + x
====
