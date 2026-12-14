---- MODULE Mixed ----
VARIABLE x
Init == x = FALSE
Next == x' = TRUE
Spec == Init /\ [][Next]_x
Advance == ~x /\ x' = TRUE
Correct == Init /\ [][Next]_x /\ WF_x(Advance)
WrongStart == (x = TRUE) /\ [][Next]_x /\ WF_x(Advance)
WrongStep == Init /\ [][~x']_x /\ WF_x(Advance)
FairSpec == Spec /\ WF_x(Advance)
====
