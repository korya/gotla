---- MODULE Operators ----
One == Apply( * )
Two == Apply( - )
Labelled == guard :: (x # y)
Part == Labelled!1
Flip == LAMBDA x, y : <<y, x>>
Calc == -(x + y) * z
Range == 1..(N - 1)
====
