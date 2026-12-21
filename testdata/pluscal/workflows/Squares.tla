---- MODULE Squares ----
EXTENDS Naturals, TLC
RECURSIVE Sum(_, _)
Sum(F(_), n) == IF n = 0 THEN 0 ELSE F(n)+Sum(F,n-1)
Sq(n) == n*n
(* --algorithm Example
variables result = 0;
begin
  Calc: result := Sum(Sq, 3);
end algorithm; *)
====
