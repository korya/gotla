---- MODULE StructuredProof ----
THEOREM A(TRUE)
<1> USE DEF A
<1>one CASE A(TRUE)
    <2>. SUFFICES ASSUME TRUE PROVE TRUE
        OBVIOUS
    <2>1. QED
        BY DEF A
<1> HIDE DEF A
<1> QED
    BY <1>one
====
