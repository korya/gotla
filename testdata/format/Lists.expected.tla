---- MODULE Lists ----
VARIABLES x, ready
Init == x = 0

Next ==
    \/
        /\ ready
        /\ x' = x + 1
    \/
        /\ ~ready
        /\ UNCHANGED x

Safe ==
        /\ ready
        /\ x > 0
    => x # 0
====
