---- MODULE Branches ----
Value(x) ==
    LET a == x + 1
        b == a * a
    IN
        IF a > 0
        THEN b
        ELSE 0

Mode ==
    CASE x = 0 -> "idle"
      [] x = 1 -> "busy"
      [] OTHER -> "done"
====
