---- MODULE Progress ----
CONSTANT AlwaysReady
VARIABLES turn, done
vars == <<turn, done>>
Init == /\ turn = TRUE
        /\ done = FALSE
Tick == /\ turn' = ~turn
        /\ UNCHANGED done
Serve == /\ ~done
         /\ AlwaysReady \/ turn
         /\ done' = TRUE
         /\ UNCHANGED turn
Next == Tick \/ Serve
Base == Init /\ [][Next]_vars /\ WF_vars(Tick)
Weak == Base /\ WF_vars(Serve)
Strong == Base /\ SF_vars(Serve)
ProgressMade == <>done
====
