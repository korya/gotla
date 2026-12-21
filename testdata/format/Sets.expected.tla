---- MODULE Sets ----
ChooseOne == CHOOSE x \in S : x # 0
Pairs == {<<x, y>> : x \in S, y \in T}
Inverse == {<<b, a>> : <<a, b>> \in R}
Below == {x \in Nat : x < 10}
Both == (S \cup T) \cap U
Small == SUBSET (S \ T)
All == \A x, y \in S : \E z \in T : z = x + y
====
