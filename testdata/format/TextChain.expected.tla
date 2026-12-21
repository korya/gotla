---- MODULE TextChain ----
A ==
    "header" \o ToString(first) \o " separator " \o ToString(second)
        \o " trailing text"
====
