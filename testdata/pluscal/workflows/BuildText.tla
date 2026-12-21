---- MODULE BuildText ----
EXTENDS Naturals, Sequences, TLC
Keep(c) == c # "!"
(* --algorithm Build
variables result = "", pending = "a" \o "bc" \circ "";
begin
  Loop: while Len(pending) > 0 do
    Copy: result := Append(result, Head(pending));
          pending := Tail(pending);
  end while;
  Verify: assert Len(SelectSeq(SubSeq(result, 1, 3), Keep)) = 3;
end algorithm; *)
====
