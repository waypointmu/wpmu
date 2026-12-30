---
title: Text utilities
topics: textutil, textutil.tf, /fgrep, /grep, /egrep, /readfile, /writefile, /head, /wc, /tee, /copyio, /fmt, /uniq, /randline, grep.tf, oldgrep, /tr, tr.tf
section: Library
order: 10
---
# Text utilities

`textutil.tf` gives you small text filters in the style of the Unix tools: search lines, count them, read and write files, tidy
paragraphs. They are most useful at the end of a pipe, where the output of one command becomes the input of the next:

```
/require textutil.tf
/recall 200 %| /fgrep -i dragon
```

That shows the last 200 lines you received that mention "dragon", in any case. `textutil.tf` loads [[List utilities]] for you. How
pipes, `tfin`, `tfout` and stream handles work is explained in [[Files and streams]].

The examples on this page use a file `fruit.txt` containing:

```
apple pie
banana split

Apple tart
cherry
cherry
```

## Searching: /fgrep, /grep, /egrep

```
/fgrep [-cvi] text
/grep [-cv] glob-pattern
/egrep [-cvi] regexp
```

Each reads lines from its input and writes the ones that match. They differ in how they match:

| Command | A line matches when |
|---|---|
| `/fgrep` | it contains the text anywhere |
| `/grep` | the whole line matches the glob pattern (glob matching ignores case) |
| `/egrep` | the regular expression matches somewhere in it |

| Option | Meaning |
|---|---|
| `-c` | write only the number of matching lines |
| `-v` | write the lines that do not match |
| `-i` | ignore case (`/fgrep` and `/egrep`; `/grep` accepts it but always ignores case) |

```
/readfile fruit.txt %| /fgrep -i apple
apple pie
Apple tart
/readfile fruit.txt %| /grep *e*t
Apple tart
/readfile fruit.txt %| /egrep ^c
cherry
cherry
/readfile fruit.txt %| /fgrep -c -i apple
2
```

Each returns the number of matching lines, so `$(...)` or an `/if` can use the count. Patterns are described in [[Patterns]].

## Reading and writing files: /readfile, /writefile, /copyio

```
/readfile file
/writefile [-a] file
/copyio [in [out]]
```

`/readfile` writes every line of a file to its output: on the screen, or into a pipe as in the examples above. `/writefile` writes
the lines of its input to a file, replacing the file, or adding to the end of it with `-a`:

```
/recall 50 %| /writefile -a notes.txt
```

`/copyio` copies every line from one stream to another; the defaults are the input stream `i` and the output stream `o`. With a
handle from `tfopen()` it prints a file:

```
/test h := tfopen("fruit.txt", "r")
/copyio %h o
apple pie
banana split

Apple tart
cherry
cherry
/test tfclose(h)
```

## Looking at text: /head, /wc, /tee

```
/head [-nN] [handle]
/wc [-lwc] [handle]
/tee handle
```

`/head` writes the first N lines (10 by default). `/wc` counts lines, words and characters, and prints the counts you asked for
(`-l`, `-w`, `-c`; all three when you give none). Both read the stream you name, or the input stream `i` when you name none.

```
/test h := tfopen("fruit.txt", "r")
/head -n2 %h
apple pie
banana split
/test tfclose(h)
/test h := tfopen("fruit.txt", "r")
/wc %h
6 8 43
```

`/head` reads one line beyond the ones it prints, so do not use the same open handle for something else afterwards.

`/tee` passes its input through unchanged and also writes each line to the stream you name, for example a file you opened for
writing:

```
/test h := tfopen("copy.txt", "w")
/readfile fruit.txt %| /tee %h %| /fgrep -c a
3
/test tfclose(h)
```

`copy.txt` now holds all six lines.

## Tidying: /uniq, /fmt, /randline

`/uniq` drops a line that is the same as the line before it. `/fmt` joins lines into paragraphs: lines up to a blank line become one
long line (which the screen then wraps), and the blank line is kept.

```
/readfile fruit.txt %| /uniq
apple pie
banana split

Apple tart
cherry
/readfile fruit.txt %| /fmt
apple pie banana split

Apple tart cherry cherry
```

`/randline [handle]` reads every line and is meant to pick one at random. As the library ships it, the value it returns is its own
argument rather than the chosen line, so it is of little use.

## Translating characters: /tr (tr.tf)

```
/tr from to text
```

`tr.tf` defines `/tr`, which replaces each character of `text` that appears in `from` with the character at the same position in
`to`. It returns the result, so use it in `$(...)` or as a function:

```
/require tr.tf
/echo $(/tr abc ABC aabbccdd)
AABBCCdd
/echo $[tr("lo", "01", "hello world")]
he001 w1r0d
```

## The older grep.tf

`grep.tf` is an older, different set of `/fgrep`, `/grep` and `/egrep`: they take the pattern first and then a command, and show the
lines of that command's output that match:

```
/require grep.tf
/fgrep wrap /listvar
/set wrap=on
/set wraplog=off
/set wrappunct=10
/set wrapsize=0
/set wrapspace=4
```

Loading both files gives a warning, because the
names clash; the one loaded last wins. Prefer `textutil.tf` and a pipe.

## Compatibility

TinyFugue-compatible: they behave as TinyFugue's library files of the same names.

## See also

[[Files and streams]], [[File and stream functions]], [[Patterns]], [[/recall]], [[The script library]]
