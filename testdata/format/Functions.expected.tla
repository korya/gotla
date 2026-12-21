---- MODULE Functions ----
EXTENDS Naturals
RECURSIVE Sum(_)
Sum(n) ==
    IF n = 0
    THEN 0
    ELSE n + Sum(n - 1)

Lookup == [i \in 1..N |-> i * i]
Schema == [id : Nat, active : BOOLEAN]
Space == [S -> T]
Change(r) == [r EXCEPT !.items[1] = @ + 1, !.active = FALSE]
Keys == DOMAIN Lookup
====
