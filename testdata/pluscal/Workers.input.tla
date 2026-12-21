---- MODULE Workers ----
(* --algorithm Workers {
variables done = {};
fair+ process (worker \in {1, 2}) {
  Wait:- await TRUE;
  Add: done := done \cup {self};
}
} *)
====
