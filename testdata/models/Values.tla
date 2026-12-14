---- MODULE Values ----
EXTENDS Naturals, Sequences
VARIABLE r
Init == r = [items |-> <<>>, seen |-> [i \in 1..2 |-> FALSE]]
Next == LET k == Len(r.items) + 1
        IN IF k <= 2 THEN
               r' = [r EXCEPT !.items = Append(@, k), !.seen[k] = TRUE]
           ELSE UNCHANGED r
Shape == DOMAIN r.seen = 1..2
Stored == \A i \in 1..2 : r.seen[i] = (i <= Len(r.items))
====
