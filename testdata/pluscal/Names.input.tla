---- MODULE Names ----
(* --algorithm Names
process left = 1
variable v = FALSE;
begin
  Step: v := TRUE;
end process;
process right = 2
variable v = TRUE;
begin
  Step: v := FALSE;
end process;
end algorithm; *)
====
