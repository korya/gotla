---- MODULE Values ----
EXTENDS Naturals
VARIABLE x
state == [id |-> x, pending |-> <<1, 2>>]
Allowed == {i \in 1..4 : i # x}

F[i \in 1..3] ==
    LET a == i + 1
    IN a * x

Choice ==
    CASE x = 0 -> 1
      [] OTHER -> 2

Set == x' = [x EXCEPT !.pending[1] = @ + 1]
Spec == [][Set]_x /\ WF_x(Set)
====
