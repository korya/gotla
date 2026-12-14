---- MODULE Choices ----
EXTENDS Naturals, FiniteSets
VARIABLE chosen
Pool == {1, 2}
Init == chosen = {}
Next == \E i \in Pool : chosen' = chosen \cup {i}
Subset == chosen \in SUBSET Pool
Partition == Cardinality(chosen) + Cardinality(Pool \ chosen) = 2
====
