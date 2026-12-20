---- MODULE Dispatch ----
EXTENDS Naturals
VARIABLES epoch, completed, authorized
Jobs == 1..11
Init == /\ epoch = 0 /\ completed = [j \in Jobs |-> FALSE]
        /\ authorized = [i \in Jobs |-> i <= 7]
Finish(i,j) == /\ (authorized[i] /\ i > 0)
               /\ completed' = [completed EXCEPT ![j] = TRUE]
               /\ UNCHANGED <<epoch, authorized>>
Next == (\E i,j \in Jobs : Finish(i,j)) \/ UNCHANGED <<epoch,completed,authorized>>
TypeOK == completed \in [Jobs -> BOOLEAN]
====
