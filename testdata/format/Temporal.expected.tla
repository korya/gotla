---- MODULE Temporal ----
VARIABLES turn, done
vars == <<turn, done>>
Serve(i) == turn = i /\ done' = TRUE /\ UNCHANGED turn
Spec == Init /\ [][Next]_vars /\ WF_vars(Next)
Fair == \A i \in Workers : SF_vars(Serve(i))
Response == [](ready => <>done)
Live == ready ~> done
Step == <<Next>>_vars
====
