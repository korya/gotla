---- MODULE PairSum ----
EXTENDS Naturals
\* Two callback positions with different arities
RECURSIVE Fold(_, _, _)
Fold(F(_), n, G(_, _)) ==
    IF n = 0
    THEN 0
    ELSE F(n) + G(n, 2) + Fold(F, n - 1, G)

Total == Fold(LAMBDA i : i, 3, LAMBDA a, b : a * b)
====
