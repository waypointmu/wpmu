---
title: Timers and processes
topics: processes, process, proc, tinyprocesses, timer, timers, timing, delay
section: Scripting language
order: 190
---
# Timers and processes

The scripting language has no "sleep": a macro runs from start to finish without pausing. To do something later, or again and again, you
start a **process**. A process is a small scheduled job that the client runs in the background while you keep playing. There are two
kinds:

* `/repeat` runs a command a number of times, with a delay between runs.
* `/quote` takes lines from a file, a shell command or another command, and sends, echoes or runs them one at a time.

`/ps` lists the processes that are waiting, and `/kill` stops one.

## Doing something later

`/repeat -delay count command` waits `delay`, runs `command`, and does that `count` times. With a count of 1 it is a one-shot timer:

```
/repeat -5 1 /echo five seconds have passed
```

The command returns the new process's number, which `/kill` takes. In a macro, `%?` straight after the command gives you that number to
keep:

```
/def -i autosave_on = /repeat -60 i /send save%; /set autosave=%?
/def -i autosave_off = /kill %autosave
```

`i` as the count means "forever", until you kill it or quit.

## Writing the delay

| Written | Means |
|---|---|
| `-5` | 5 seconds |
| `-0.5` | half a second |
| `-0:30` | 30 minutes (hours:minutes) |
| `-1:00:00` | one hour (hours:minutes:seconds) |
| no delay given | the value of `%ptime`, one second unless you change it |

Watch the colon form: `-0:30` is thirty minutes, not thirty seconds. Write `-30` for seconds.

## /repeat options

| Option | Meaning |
|---|---|
| `-delay` | the time between runs, as above |
| `-n` | run the first time straight away instead of after one delay |
| `-S` | synchronous: run all the repetitions now, before the next command (no process is made) |
| `-P` | run each time a prompt arrives from the world, instead of on a timer |
| `-wworld` | send the command's plain lines (text that is not a command) to that world, and wait for that world's prompts with `-P` |

`-S` with `i` is refused, because it would never finish. A count of 0 is also refused.

```
/repeat -S 3 /echo ping
```

```
ping
ping
ping
```

## Substitution in the command

Inside a macro, the `/repeat` line is substituted when the macro runs, and the command is substituted again each time the process runs
it. Double the `%` (and the `$`)
for anything that should be worked out at run time:

```
/def count3 = \
  /set n=1%; \
  /repeat -S 3 /echo n is %%n%%; /set n=$$[n+1]%; \
  /echo after: %n
/count3
```

```
n is 1
n is 2
n is 3
after: 4
```

`%%;` puts a command separator into the repeated command rather than ending the `/repeat` line.

## Waiting inside a macro

A process never runs in the middle of the macro that started it, even with a delay of `-0`: it runs when the client is next idle. So to
"wait, then carry on", put the rest of the work in its own macro and schedule that:

```
/def -i stage2 = /send stand%; /send north
/def -i rest_up = /send sleep%; /repeat -30 1 /stage2
```

## Pacing commands with /quote

`/quote` produces lines and then does something with each one. The source of the lines is given by a character:

| Source | Lines come from |
|---|---|
| `'file` | each line of a file |
| `!command` | the output of a shell command |
| `` `command `` | the output of a scripting-language command |

Text before the source character is a prefix put in front of every line. What happens to each line is chosen with `-d`:

| Option | Effect |
|---|---|
| `-dsend` | send each line to the world (the default when there is no prefix) |
| `-dexec` | run each line as a command (the default when there is a prefix) |
| `-decho` | show each line on your screen |

Without `-S`, `/quote` hands out one line per delay (`%ptime` unless you give `-delay`), which keeps you from flooding a game with a long
list of commands. It takes `-S`, `-P` and `-wworld` like `/repeat`.

```
/quote -S -decho go 'walk.txt
/quote -S -dexec /echo got: `/echo hello
```

With a file `walk.txt` holding the lines `north` and `east`, this shows:

```
go north
go east
got: hello
```

Lines from `/quote` are not substituted again, so text from a file is used exactly as written.

## Prompt-driven processes

With `-P` a process does not use a timer: it takes a step whenever the game sends a prompt. `/quote -P -dsend 'route.txt` sends one move
per prompt, so the next move goes only after the game has answered the last. See [[Prompts]] for how the clients recognise a prompt.

## Listing and stopping

```
/repeat -0:30 2 /echo later
/ps
```

```
% 1 r 1799.999 /echo later
```

Each line shows the process number, its kind (`r` for `/repeat`, `q` for `/quote`), the seconds until its next run, and its command.
`/ps -s` lists the numbers only. `/kill 1 2` stops processes 1 and 2. See [[/repeat]], [[/quote]], [[/ps]] and [[/kill]].

## Other ways to schedule

* [[Running commands at a time]]: `/at` runs a command at a clock time, such as `/at 23:00 /send save`.
* [[Tick timers]]: `/tick` counts down to a game's regular "tick".
* `%ptime` sets the default delay for both commands.
* The [[Time functions]] give the current time and how long you have been idle, for scripts that decide for themselves.

## In the clients

Both wpmu and the WaypointMU Client run processes for as long as the program is open, whichever world is in front. Processes are not
saved: they are gone when you quit. `/repeat` and `/quote` work the same in Lua and JavaScript worlds, which also have timers of their own
(see [[The Lua API]] and [[The JavaScript API]]).

## Compatibility

TinyFugue-compatible. `/quote #` (quoting from history) is not supported: it produces no lines.

## See also

[[/repeat]], [[/quote]], [[/ps]], [[/kill]], [[Prompts]], [[Time functions]], [[Hooks]]
