---- MODULE Instances ----
CONSTANTS N, S
LOCAL B == INSTANCE Bounds WITH Top <- N
Valid(i) == B!Inside(i) /\ i \in S
INSTANCE Other WITH Value <- N, Allowed <- S
====
