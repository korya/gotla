---- MODULE UseLimit ----
EXTENDS Naturals
CONSTANT Bound
VARIABLE n
Ceiling == 3
(* Preserve this comment and the embedded (* comment *). *)
Range == INSTANCE Envelope WITH Max <- Bound
Init == n = 0
Next == n' = (n + 1) % (Bound + 1)
InRange == Range!Valid(n)
THEOREM Bound \in Nat => Bound >= 0
PROOF OMITTED
====
