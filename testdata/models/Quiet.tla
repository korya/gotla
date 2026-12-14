---- MODULE Quiet ----
VARIABLE x
Init == x = FALSE
Next == FALSE /\ UNCHANGED x
Spec == Init /\ [][Next]_x
Progress == <>x
====
