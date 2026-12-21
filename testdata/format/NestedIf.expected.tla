---- MODULE NestedIf ----
A ==
    IF b
    THEN 1
    ELSE
        IF c
        THEN 2
        ELSE 3
====
