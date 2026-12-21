---- MODULE Comments ----
(* @type: Int; *)
A == 1 \* trailing  spaces inside
(* outer (* nested *) comment *)
B == (* first *) (* second *) A + 1
Literal == "(* not a comment *)"
Marker == "\\* BEGIN TRANSLATION"
====
