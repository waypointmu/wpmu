---
title: Math functions
topics: math functions, abs(), acos(), asin(), atan(), cos(), exp(), ln(), log(), log10(), mod(), pow(), rand(), sin(), sqrt(), tan(), trunc()
section: Functions
order: 20
---
# Math functions

The language has two kinds of number: integers (whole numbers, 64 bits wide) and reals (with a fraction). These functions accept
either. Most of them return a real, and a real that happens to be whole prints with a trailing dot (`4.`), so you can tell it from
the integer `4`. Use `trunc()` when you want an integer back. Angles are in radians. Text that is not a number counts as 0.

The arithmetic operators (`+ - * /` and the comparisons) are described in [[Expressions]]. There is no power or remainder
operator: use `pow()` and `mod()`.

## abs()

`abs(n)` returns `n` without its sign. An integer stays an integer and a real stays a real.

```
/set old=120
/set new=95
/echo $[abs(-5)] $[abs(-2.5)] HP changed by $[abs(new - old)]
```

Output:

```
5 2.5 HP changed by 25
```

## sqrt()

`sqrt(n)` returns the square root of `n` as a real. The root of a negative number is `nan` (not a number).

```
/echo $[sqrt(16)] $[sqrt(2)] $[trunc(sqrt(50))] $[sqrt(3*3 + 4*4)]
```

Output:

```
4. 1.4142135623731 7 5.
```

## pow()

`pow(base, exponent)` returns `base` raised to `exponent`, as a real. A negative base needs a whole exponent. Very large results print
in scientific notation.

```
/echo $[pow(2, 10)] $[pow(2, 0.5)] $[pow(10, 20)]
```

Output:

```
1024. 1.4142135623731 1e+20
```

## exp()

`exp(n)` returns e raised to the power `n`.

```
/echo $[exp(0)] $[exp(1)]
```

Output:

```
1. 2.71828182845905
```

## ln(), log() and log10()

`ln(n)` returns the natural logarithm of `n`; `log(n)` is another name for the same function. `log10(n)` returns the logarithm in
base 10. `n` must be positive: 0 gives `-inf` and a negative number gives `nan`. For any other base divide two logarithms:
`ln(n) / ln(base)`.

```
/echo $[ln(1)] $[ln(10)] $[log(10)] $[log10(1000)]
/echo digits in 98765: $[trunc(log10(98765)) + 1]
/echo log2 of 64 is $[trunc(ln(64) / ln(2) + 0.5)]
```

Output:

```
0. 2.30258509299405 2.30258509299405 3.
digits in 98765: 5
log2 of 64 is 6
```

## sin(), cos() and tan()

`sin(r)`, `cos(r)` and `tan(r)` are the trigonometric functions of an angle in radians. To convert from degrees multiply by
`3.14159265 / 180`.

```
/echo $[sin(0)] $[cos(0)] $[tan(0)]
/echo $[trunc(sin(90 * 3.14159265 / 180) * 1000)]
```

Output:

```
0. 1. 0.
1000
```

## asin(), acos() and atan()

`asin(n)`, `acos(n)` and `atan(n)` are the inverse functions; they return an angle in radians. `asin()` and `acos()` need `n` between
-1 and 1 and give `nan` outside that range. `atan(1) * 4` is a quick way to get pi.

```
/echo $[asin(1)] $[acos(1)] $[atan(1) * 4] $[asin(2)]
```

Output:

```
1.5707963267949 0. 3.14159265358979 nan
```

## mod()

`mod(a, b)` returns the remainder when the integer `a` is divided by the integer `b` (reals are cut to integers first). The result
has the sign of `a`. Dividing by 0 is an error that stops the expression.

```
/echo $[mod(10, 3)] $[mod(17, 5)] r=$[mod(-10, 3)]
/echo $[mod(8, 2) == 0 ? "even" : "odd"]
```

Output:

```
1 2 r=-1
even
```

## trunc()

`trunc(n)` drops the fraction and returns an integer. It cuts towards zero; it does not round. To round a positive number, add 0.5
first.

```
/echo $[trunc(3.9)] r=$[trunc(-3.9)] $[trunc(2.5 + 0.5)]
/echo $[trunc(30 / 120.0 * 100)]% but $[30 / 120 * 100]%
```

Output:

```
3 r=-3 3
25% but 0%
```

The last line shows why the `.0` matters: two integers divide as integers, so `30 / 120` is 0.

## rand()

`rand()` returns a random non-negative integer. `rand(n)` returns one from 0 to `n - 1`, and `rand(low, high)` one from `low` to
`high`, both ends included. `rand(0)` is 0, and a range with `high` below `low` returns `low`. The generator is seeded when the
client starts; there is no way to seed it yourself.

```
/echo $[rand(6) < 6] $[rand(5, 5)] $[rand(0)] $[rand(9, 3)]
/def roll = /echo You roll a $[rand(1, 6)].
```

Output:

```
1 5 0 9
```

`/roll` then prints a different number from 1 to 6 each time. The `/rand` command does the same job at the keyboard: see [[/rand]].

## Compatibility

TinyFugue-compatible, except that integers are 64 bits wide (TinyFugue's are 32 bits on many systems, so large results differ).
The `log()` name is an extra.

## See also

[[Functions]], [[Expressions]], [[Time functions]]
