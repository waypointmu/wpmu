---
title: Expressions
topics: expressions, expression, math, arithmetic, logic, strings, operators
section: Scripting language
order: 60
---
# Expressions

Expressions are the language's calculator: arithmetic, comparisons, text tests, assignments and function calls. You use them in
`$[...]` inside a macro body, in the conditions of `/if` and `/while`, with `/test`, `/return` and `/result`, in numeric options such
as `/def -p`, and in `/def -E`.

```
/set hp=42
/echo hp is $[hp], double that is $[hp * 2]
hp is 42, double that is 84
/test hp := hp - 10
/echo now $[hp]
now 32
```

## Writing values

| Write | For | Example |
|---|---|---|
| digits | a whole number | `42`, `010` (which is ten) |
| digits with a point | a decimal number | `1.5`, `.5`, `1.` |
| digits with an exponent | a floating-point number | `1e3`, `2.5e-2` |
| hours:minutes[:seconds] | a time, in seconds | `1:30` is 5400.0, `0:00:01.5` is 1.5 |
| `"text"`, `'text'`, `` `text` `` | a string | `"hello"` |
| a bare name | a variable's value | `hp`, `target` |
| braces | a substitution selector | `{1}`, `{*}`, `{#}`, `{L}`, `{P1}`, `{name-default}` |
| `name(arguments)` | a function or macro call | `strlen(target)`, `dbl(21)` |

* **Variables have no `%` inside an expression.** Write `hp`, not `%hp`. A `%hp` does work, but only because it is substituted into
  the text first, and an empty variable then leaves a hole (`$[ + 1]`); the client warns about it.
* **Positional parameters need braces:** `{1}`, `{*}`, `{#}`. See [[Substitution]].
* **Inside a string**, write the quote itself as `\"` (or `\'`). Other backslashes stay as they are: `"a\nb"` is four characters.
  To put a newline into text, use `char(10)`.
* Numbers are decimal: there are no hexadecimal literals.

```
/def total = /echo $[{1} + {2}] items, tax $[{1} * rate / 100]
/set rate=8
/total 50 25
75 items, tax 4
```

## Types

Every value is a string, a whole number (int), a decimal or a float. Most of the time you need not think about it; when a result
surprises you, the type is usually why. `whatis()` tells you a value's type.

| Type | Comes from | Shown as |
|---|---|---|
| int | whole number literals; `+`, `-`, `*` and `/` of two ints; most functions that count | `42` |
| decimal | literals with up to six digits after the point; times; `+` and `-` with a decimal | `1.5`, `3.0` |
| float | exponent literals, or seven or more digits after the point; `*` and `/` with a decimal or float; `sqrt()`, `pow()` and most math functions | `3.`, `4.`, `1e+20` |
| string | quoted text; every variable set with `/set` or `/let` | as it is |

```
/echo $[7 / 2] $[7 / 2.0] $[1.5 + 1.5] $[1.5 * 2] $[sqrt(16)] $[-7 / 2]
3 3.5 3.0 3. 4. -3
```

* **Dividing two ints gives an int**, cut off towards zero: `7 / 2` is `3`. Make one side a decimal (`7 / 2.0`) to get a fraction.
* **Decimals add exactly.** `0.1 + 0.2 == 0.3` is true, because `+` and `-` on decimals work to six places. `*` and `/` give a float.
* **Ints are 64-bit.** A result that does not fit becomes a float: `$[2147483647 + 1]` is `2147483648`, and
  `$[9223372036854775807 + 1]` is `9.22337203685478e+18`.
* **Floats show `%sigfigs` significant digits** (15 unless you change it). A float that looks like a whole number gets a trailing
  point (`3.`), which is how you can tell it from an int. `0 / 0.0` is `nan`.
* Dividing an int by zero is an error, `% division by zero`, and so is a float result that is infinite.

### Strings as numbers

When an operator needs a number and gets a string, it uses the number the string starts with and ignores the rest. A string that does
not start with a number counts as 0. Unary `+` is the way to say "use this as a number".

```
/echo $["12abc" + 1] $["abc" + 1] $["1.5" + 1] $[+"7"]
13 1 2.5 7
```

### True and false

A value is false when it is zero as a number, and true otherwise. So the empty string is false, and **so is any text that does not
start with a non-zero number**:

```
/def truth = /echo "%1" is $[{1} ? 'true' : 'false']
/truth yes
"yes" is false
/truth 5apples
"5apples" is true
```

To test whether a variable holds any text, use `strlen(name)` or `name !~ ""`, not `name` alone. Comparisons and `!` give 1 for
true and 0 for false.

## Operators

From the tightest-binding to the loosest. Operators on one row bind equally and work from left to right, except assignments, which
work from right to left.

| Operators | Meaning |
|---|---|
| `( )` | grouping; also a function call, `name(...)` |
| `!` `+` `-` `++` `--` | not; as a number; minus; add or take one, then use the variable (`++n`) |
| `*` `/` | multiply, divide |
| `+` `-` | add, subtract |
| `==` `=` `!=` `<` `<=` `>` `>=` | compare **as numbers** (`=` is the same as `==`) |
| `=~` `!~` | compare **as text**: equal, not equal (case matters) |
| `=/` `!/` | text matches, or does not match, a glob pattern (case does not matter) |
| `&` | and: stops at the first false value |
| `\|` | or: stops at the first true value |
| `c ? a : b`, `c ?: b` | if `c` is true then `a`, else `b`; `c ?: b` gives `c` itself when it is true |
| `:=` `+=` `-=` `*=` `/=` | assign, or change, a variable |
| `,` | work out both sides; the value is the right one |

There is no remainder operator (use `mod()`), no `&&`, `||` or `^`, and no operator that joins strings (use `strcat()`).

### Comparing text

`==`, `<` and the other plain comparisons always compare numbers, so two words compare as 0 and 0:

```
/echo $["abc" == "abd"] $["abc" =~ "abd"] $[5 == "+5"] $[5 =~ "+5"]
1 0 1 0
/echo $["10" < "9"] $[strcmp("10", "9") < 0]
0 1
```

Use `=~` and `!~` to test text for equality, `strcmp()` to put text in order, and `=/` to match a pattern:

```
/echo $["Orcish" =/ "orc*"] $["Elf" !/ "orc*"]
1 1
```

The comparisons all bind equally and work left to right, so `1 < 2 == 1` means `(1 < 2) == 1`. Use parentheses.

### And, or, and the conditional

`&` and `|` give the value of the last operand they looked at, and skip the rest once the answer is known. `?:` works out only the side
it picks.

```
/echo $[0 | 7] $[3 & 4] $[1 ? "yes" : "no"] $[0 ?: "fallback"]
7 4 yes fallback
```

**Put blanks around the `:`.** A digit straight before a colon is read as a time, so `1 ? 2:3` is an error; write `1 ? 2 : 3`.

### Assignment

`:=` stores a value in a variable and gives that value; `+=`, `-=`, `*=` and `/=` change it; `++n` and `--n` add or take one first.
The comma lets you do something and then use another value:

```
/test n := 5
/echo $[n += 2] $[++n] $[n * 2] $[(a := 3, a * a)]
7 8 16 9
```

An assignment changes the nearest variable of that name, local or global; if there is none, it makes a **global** one. Unlike `/set`
and `/let`, which store text, `:=` keeps the value's type ([[Variables]]).

## Functions

`name(arguments)` calls a built-in function, or any macro. The arguments are separated by commas, and each can be an expression.

```
/echo $[strlen("dragon")] $[toupper("hi")] $[substr("treasure", 2, 3)]
6 HI eas
/def hypot = /return sqrt({1} * {1} + {2} * {2})
/echo $[hypot(3, 4)]
5.
```

A macro called this way gets each argument as one positional parameter and gives back its return value ([[Macros]]). [[Functions]]
lists every built-in function. A name that is neither gives `% nosuchfunc: no such function`.

## Where expressions are used

| Where | Example |
|---|---|
| `$[...]` in a macro body | `/echo $[hp * 2]` |
| `/test expr` | `/test count := count + 1` |
| `/if (expr)`, `/elseif (expr)`, `/while (expr)` | `/if (hp < 20) flee%; /endif` |
| `/return expr`, `/result expr` | `/return {1} * 2` |
| `/expr expr` (prints the value) | `/expr 6 * 7` |
| numeric options (no blanks, or quote it) | `/def -p(base+1) ...` |
| `/def -E'expr'` | a trigger that works only while `expr` is true |

In a macro body, `%name` and `$[...]` inside these commands are substituted before the expression is read, so `$[...]` inside an
expression is never needed; the client warns that it is redundant. See [[/test]], [[/expr]] and [[/if]].

## Compatibility

TinyFugue-compatible, with deliberate differences: whole numbers are 64-bit, where TinyFugue cuts them to 32 bits, and integer results
too big for 64 bits become floats. [[TinyFugue compatibility]] has the list.

## See also

[[Functions]] · [[Substitution]] · [[Variables]] · [[Math functions]] · [[String functions]] · [[Patterns]]
