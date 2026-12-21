---- MODULE NestedPredicates ----
Valid ==
    \A i \in S :
        /\ enabled[i]
        /\ queue[i] # <<>>

Matches ==
    {
        p \in People :
        /\ Present[p]
        /\ Active[p]
    }
====
