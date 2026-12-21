---- MODULE Swap ----
(* --algorithm Swap
variables x = 1, y = 2;
macro Exchange(a, b)
begin
  a := b || b := a;
end macro;
begin
  Step: Exchange(x, y);
end algorithm; *)
====
