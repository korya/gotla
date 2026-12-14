---- MODULE Envelope ----
CONSTANT Max
B == INSTANCE Bounds WITH Top <- Max
Valid(i) == B!Inside(i)
====
