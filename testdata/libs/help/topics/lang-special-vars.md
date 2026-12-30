---
title: Special variables
topics: special, special variable, special variables, enumerated variable, enumerated variables, flags, %always_echo, always_echo, %catch_ctrls, catch_ctrls, %paste_prefix, paste_prefix
section: Scripting language
order: 80
---
# Special variables

Special variables are global variables that the client itself reads: they are its settings. You change them with `/set`, read them
with `%name` like any other variable, and put the ones you always want in your startup file ([[Startup files]]).

```
/set matching=regexp
/set sigfigs=4
/set kecho=on
```

This page lists every special variable of the scripting language, grouped by what it affects, with its default and meaning. Each
client also has settings of its own (screen, terminal, console protocol...), described on its own pages: [[client]]. For ordinary
variables, see [[Variables]].

## Kinds of special variable

A special variable checks what you give it, and refuses a value of the wrong kind with a message, keeping the old value:

| Kind | Holds | Example |
|---|---|---|
| flag | `off` or `on` | `/set borg=off` |
| enumerated | one of a fixed list of words | `matching`: `simple`, `glob`, `regexp` or `substr` |
| number | a whole number, 0 or more | `max_recur` |
| positive number | a whole number, 1 or more; it cannot be unset | `histsize`, `isize` |
| time | seconds, or hours:minutes:seconds | `ptime`, `alert_time` |
| text | anything | `time_format` |

Flags are enumerated variables with the two values `off` and `on`. You may set any enumerated variable by its word (in any case) or
by its position in the list, counting from 0, so `on`, `ON` and `1` are the same. In an expression the variable is both: its word
as text and its position as a number. So `/if (borg)` is true when `borg` is on, and `matching == 2` and `matching =~ "regexp"` are
both true after `/set matching=regexp`.

`/set matching=bogus` is refused with `% Invalid matching value "bogus".`, followed by the valid values and their positions:
`simple (0), glob (1), regexp (2), substr (3)`.

```
/set histsize=0
% histsize must be an integer greater than or equal to 1
/set matching=2
/def m = /echo %matching $[matching == 2] $[matching =~ "regexp"]
/m
regexp 1 1
```

Many flags have a command of the same name that sets them: `/borg off`, `/kecho on`, `/quiet on` ([[Setting shortcuts]]).

**About "no effect".** WaypointMU accepts every variable TinyFugue has, so old scripts and startup files keep working. Some of them
control things WaypointMU does differently (its own networking, its own window); those are marked **no effect** below. Setting one
is harmless and it keeps its value, but nothing reads it.

These 46 are accepted and have no effect in either client: `atcp`, `auto_fg`, `background`, `bamf`, `bg_output`, `binary_eol`,
`cecho`, `cecho_attr`, `cleardone`, `clearfull`, `connect`, `defcompile`, `emulation`, `expand_tabs`, `gethostbyname`, `gmcp`,
`iecho`, `iecho_attr`, `interactive`, `istrip`, `kecho_attr`, `keepalive`, `keypad`, `max_iter`, `mccp`, `meta_esc`, `msdp`,
`oldslash`, `optimize`, `option102`, `proxy_host`, `proxy_port`, `quitdone`, `refreshtime`, `sidescroll`, `snarf`, `sockmload`,
`ssl_ca_dir`, `ssl_ca_file`, `ssl_continue`, `ssl_depth`, `ssl_insecure`, `ssl_verbose`, `telopt`, `tfhost`, `tfpy_debug`.

## Triggers, hooks and macros

| Variable | Default | Meaning |
|---|---|---|
| `borg` | on | Triggers run. `off` stops every trigger; `/borg` switches it. |
| `hook` | on | Hooks run. `off` stops every hook. |
| `gag` | on | Triggers with the gag attribute hide lines. `off` shows them anyway. |
| `hilite` | on | Triggers with display attributes change how lines look. `off` shows lines plainly. |
| `matching` | glob | The pattern style used when `/def` has no `-m`: `simple`, `glob`, `regexp` or `substr` ([[Patterns]]). |
| `gpri` | 0 | The priority of triggers made by `/gag`. |
| `hpri` | 0 | The priority of triggers made by `/hilite`. |
| `max_trig` | 1000 | If more triggers than this run within about ten seconds, the client turns `borg` off and says so. 0 means no limit. |
| `max_hook` | 1000 | The same for hooks, which turns `hook` off. |
| `max_recur` | 100 | How deeply macros may call macros ([[How a macro body runs]]). |
| `max_instr` | 1000000 | How many statements one typed line, or one event, may run before it is stopped. |
| `max_iter` | | Accepted for old scripts and ignored: loops are limited by `max_instr`. |
| `mecho` | off | Print a line each time a trigger or hook runs a macro. `all` includes invisible (`-i`) macros. |
| `mprefix` | + | What `mecho` lines start with, repeated once for each level of nesting. |
| `redef` | on | `/def` may replace a macro that exists. `off` refuses with `macro ... already exists`. |
| `sigfigs` | 15 | Significant digits shown for floating-point numbers ([[Expressions]]). |
| `ptime` | 1.0 | The pause between lines sent by `/quote` and `/repeat` when you give no time ([[Timers and processes]]). |
| `backslash` | on | `\` is an escape in substitution. `off` keeps backslashes as they are ([[Substitution]]). |
| `pedantic` | off | Extra warnings about doubtful but legal code, such as `=` used for comparison. |
| `warn_curly_re` | on | Warn about a `{` in a regular expression that may not mean what you think. |
| `warn_def_B` | on | Warn when `/def -B` (an old way of binding keys) is used. |
| `mecho_attr` | | The look of `mecho` lines ([[Display attributes and colours]]). |
| `qecho` | off | Show each line `/quote` handles, after `qprefix`, in `qecho_attr`. |
| `secho` | off | Show each line a script sends to a world (`/send`, `send()`, `/quote`, a plain line in a macro), after `sprefix`, in `secho_attr`. |
| `qprefix`, `qecho_attr`, `sprefix`, `secho_attr` | | The prefix and look of `qecho` and `secho` lines. |
| `cecho`, `iecho`, `cecho_attr`, `iecho_attr` | off | Show lines as they are processed in other stages. No effect. |
| `defcompile`, `optimize`, `oldslash` | | Accepted for old scripts. No effect. |

## What you type

| Variable | Default | Meaning |
|---|---|---|
| `kecho` | off | Show each line you type in the output, as you sent it. |
| `kprefix` | | Text put before each line `kecho` shows. |
| `kecho_attr` | | The look of `kecho` lines. No effect. |
| `sub` | off | Substitution in what you type: `off` runs typed lines as they are; `on` and `full` substitute them like a macro body ([[Lines, commands and statements]]). |
| `insert` | on | Typing inserts characters; `off` types over them. |
| `wordpunct` | `_` | Punctuation that counts as part of a word for the word-by-word editing keys. |
| `histsize` | 1000 | How many lines a new history keeps ([[History]], [[/histsize]]). |
| `kbnum` | | The number typed so far as a repeat count for the next key (set by the keys, cleared after use). |
| `max_kbnum` | 999 | The largest repeat count. |
| `paste_prefix` | | The text `/paste` puts before each pasted line when you give none; when unset, `/paste` uses `:\|` ([[/paste]]). |
| `meta_esc`, `istrip`, `keypad` | | How the terminal sends special keys. No effect: wpmu reads its terminal itself ([[keys]]) and the WaypointMU Client has no terminal. |
| `warn_5keys` | on | The library warns when you bind a key that some terminals cannot send. |

## The screen

These describe TinyFugue's split screen. **wpmu** reads them, as described on [[Screen, paging and scrolling]] and
[[The status line]]. **The WaypointMU Client** draws its own window, with its own scrolling and status bar: it follows `wrap`, `wrapsize`, `wrapspace` and `more` and ignores the rest.

| Variable | Default | Meaning |
|---|---|---|
| `visual` | off | The split screen: output, status line, input. wpmu turns it on when it starts. |
| `isize` | 3 | Lines in the input area. |
| `status_height` | 1 | Lines in the status area. |
| `status_fields` | | What the status line shows ([[The status line]]). |
| `status_attr` | | The look of the status line. |
| `status_pad` | `_` | The character that fills the gaps in the status line. |
| `status_int_clock`, `status_int_more`, `status_int_world` | | Expressions that, when set, replace what the built-in status fields of those names show. |
| `warn_status` | on | Warn when the status fields are too wide for the screen. |
| `more` | off | Pause output after each screenful, with a `--More--` prompt. |
| `scroll` | on | How output moves when the window is full: `on` scrolls, `off` wraps back to the top. |
| `wrap` | on | Break long lines at the screen edge. |
| `wrapsize` | 0 | The column lines break at; wpmu sets it to the width of your terminal. The WaypointMU Client wraps at 80 columns by default (the Preferences setting "Wrap long lines at" sets it at start; 0 is the window's width). While `wrap` is on and `wrapsize` is set, it is also the width the game is told (NAWS): [[The width the game is told (NAWS)]]. |
| `wrapspace` | 4 | Indent for the second and later parts of a broken line. |
| `wrappunct` | 10 | How far back to look for a blank or punctuation to break at, rather than mid-word. |
| `tabsize` | 8 | Width of a tab stop. |
| `expand_tabs`, `sidescroll` | | No effect. |
| `virtscreen` | on | Each world keeps its own output. Changing it gives a warning. |
| `expnonvis` | off | Used with the screen when visual mode is off. |
| `textdiv` | on | Print a divider before text that arrived while you were in another world: `on`, `off`, `always` or `clear`. |
| `textdiv_str` | ===== | The divider. |
| `alert_attr` | Br | The look of alerts on the status line. |
| `alert_time` | 5.0 | How many seconds an alert stays. |
| `cleardone`, `clearfull`, `refreshtime` | | No effect. |
| `emulation` | ansi_attr | How control codes from the game are shown. No effect: both clients always show colours and attributes. |

## How messages look

Both clients use these.

| Variable | Default | Meaning |
|---|---|---|
| `hiliteattr` | B | The attributes `/def -ah` and `/hilite` apply when no others are given ([[Display attributes and colours]]). |
| `error_attr` | | The look of the client's error messages. |
| `warning_attr` | | The look of warnings. |
| `info_attr` | | The look of other messages. |
| `beep` | on | `/beep` and bell characters sound. `off` keeps quiet. |
| `quiet` | off | `on` makes every `/connect` quiet, as `/connect -q` does: after an automatic login the game's welcome text is hidden until it says `Use the WHO command` or `### end of messages ###`, or for 25 lines. |

## Worlds and connections

| Variable | Default | Meaning |
|---|---|---|
| `login` | on | Log in automatically, with the character and password of the world, when you connect ([[Connecting to a game]]). |
| `default_charset` | UTF-8 | The character set of worlds that do not name one ([[Characters and encodings]]). |
| `lp` | off | The library sets it for LP and Diku worlds, whose prompts end without a newline ([[Prompts]]). |
| `lpquote` | off | Every `/quote` and `/repeat` waits for a prompt between lines, as if given `-P` ([[Timers and processes]]). |
| `prompt_wait` | 0.25 | How many seconds to wait before treating an unfinished line as a prompt ([[Prompts]]). |
| `prompt_sec`, `prompt_usec` | | Old names for `prompt_wait`; setting them gives a warning. |
| `bamf` | off | Follow "portals" that tell you to connect to another world. No effect. |
| `background` | on | Worlds keep running in the background. No effect. |
| `bg_output`, `auto_fg`, `quitdone`, `sockmload` | | No effect. |
| `connect`, `gethostbyname` | nonblocking | No effect: connections never block the client. |
| `keepalive` | on | No effect. |
| `proxy_host`, `proxy_port` | (none), 23 | No effect; see [[Connecting through a proxy]]. |
| `binary_eol`, `telopt`, `snarf` | | No effect. |
| `mccp`, `gmcp`, `msdp`, `atcp`, `option102` | on | Allow those telnet options. No effect: the clients decide which game protocols to use ([[Telnet and game protocols]]). |
| `ssl_ca_dir`, `ssl_ca_file`, `ssl_continue`, `ssl_depth`, `ssl_insecure`, `ssl_verbose` | | Certificate checking. No effect: the clients check certificates per world, with `/worldset world tls=verify\|pin\|insecure` ([[Connecting to a game]], "Certificates"). |
| `tfhost` | | No effect. |

## Logs, time and mail

| Variable | Default | Meaning |
|---|---|---|
| `log_prefix` | `%t # ` | Text put before every line written to a log. `%t` in it becomes the time, in `log_time_format`. |
| `log_time_format` | `%H:%M:%S` | How `%t` in `log_prefix` shows the time. |
| `ansi_log` | off | Write colours and attributes to logs as ANSI codes. |
| `wraplog` | off | Break long lines in logs as they would be broken on screen. |
| `time_format` | `%H:%M` | How times are shown, for example by `/recall -t` ([[Time functions]]). |
| `TZ` | | The time zone for times; unset means your system's. |
| `MAIL` | | The mailbox to watch ([[Mail checking]]). |
| `TFMAILPATH` | | Several mailboxes to watch, separated by blanks. |
| `maildelay` | 60.0 | Seconds between mail checks. |
| `watchdog` | off | Hide a line that has already appeared several times lately ([[/watchdog and /watchname]]). |
| `watchname` | off | Hide lines from a speaker who has spoken many times lately. |

## Set by the client

These are set when the client starts. You can read them; changing them is pointless.

| Variable | Holds |
|---|---|
| `version` | The client's name and version. |
| `TFVERSION` | The version of the engine, what `/ver` returns. Not a TinyFugue release number. |
| `TFLIBDIR` | The folder of the standard script library ([[The script library]]). |
| `HOME` | Your home folder. |
| `TERM` | The terminal type. |
| `gtf_front` | `tui` in wpmu, `gui` in the WaypointMU Client (also named `wpmu_front`), so one startup file can do different things in each. |
| `TFPATH` | Accepted; `/load` looks in the current folder and the library folder ([[/load and related]]). |
| `LANG`, `LC_ALL`, `LC_CTYPE`, `LC_TIME` | Locale settings; wpmu reads `LANG` and `LC_*` when it decides how to draw. |
| `interactive` | No effect. |
| `tfpy_debug` | No effect (Python is not supported). |

## Old names

Some variables of older TinyFugue versions are gone. `always_echo` and `catch_ctrls` are now ordinary variables with no meaning to the
client: use `kecho` to see what you type, and the client always handles control codes from the game itself. Setting
`prompt_sec`, `prompt_usec` or `virtscreen` prints a warning.

## Compatibility

TinyFugue-compatible: every TinyFugue special variable exists, with TinyFugue's kinds, defaults, checks and messages. The ones that
control TinyFugue's own networking or terminal are accepted but have no effect, as marked above, and the WaypointMU Client ignores
the screen variables.

## See also

[[Variables]] · [[/set and /unset]] · [[Setting shortcuts]] · [[Startup files]] · [[The status line]] ·
[[Screen, paging and scrolling]]
