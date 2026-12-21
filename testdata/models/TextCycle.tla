---- MODULE TextCycle ----
EXTENDS Naturals, Sequences, TLC
VARIABLE x
Init == x = "a"

NextValue ==
    IF Len(x) = 3
    THEN Head(x)
    ELSE x \o "b"

Next == x' = NextValue
Valid == x \in {"a", "ab", "abb"}
Emit == PrintT("state " \o x)
====
