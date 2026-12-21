---- MODULE LongRecord ----
Record ==
    [
        originatingAccountIdentifier |-> sender,
        destinationAccountIdentifier |-> receiver,
        amount |-> value
    ]
====
