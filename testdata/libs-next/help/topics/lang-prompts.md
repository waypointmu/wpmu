---
title: Prompts
topics: prompts, prompt, lp, diku, lp prompts
section: Scripting language
order: 240
---
# Prompts

Many games end some of their output without a line break: a login question such as `What is your name?`, a password request, or a
status prompt like `HP:42 MV:90 >` after every command. That unfinished line is the **prompt**. It is treated differently from ordinary
lines: it is not matched by triggers, it is shown where you type, and a newer prompt replaces it.

## How a prompt is recognised

Both clients use the same two rules:

1. **The game says so.** When the game marks the end of a prompt with telnet GOAHEAD (GA) or END-OF-RECORD (EOR), the text since the
   last line break becomes the prompt at once. LP-style, Diku-style and most modern games do this.
2. **The game stops talking.** Text without a line break that is still waiting a quarter of a second later (`%prompt_wait`) is treated as a prompt.
   This catches games that send no marker.

When the next complete line arrives, the prompt is cleared. If text that looked like a prompt turns out to continue (the rest of the line
arrives later), the pieces are joined and shown as an ordinary line.

You do not need to set `%lp` or choose a world type for this to work; see "Compatibility" below.

## Where you see it

In wpmu the prompt is shown at the start of the input line, in the game's colours, with your typing after it, until the next line from the
game arrives. When you switch worlds, you see that world's prompt. The WaypointMU Client shows the prompt at the start of its input
line in the same way (as plain text), in place of the `›` mark, until the next line arrives.

## Reacting to a prompt: the PROMPT hook

Triggers only see complete lines, so a prompt fires the `PROMPT` hook instead, with the prompt's text as its argument. Use a hook macro
with a pattern to react to it:

```
/def -mregexp -h'PROMPT ^HP:(\d+) ' hp_prompt = \
  /set hp=%P1%; \
  /test prompt({*})
/trigger -hPROMPT HP:42 MV:90 >
/test echo(strcat("hp=", hp))
```

```
hp=42
```

`/trigger -hPROMPT text` runs the PROMPT hooks as if `text` had arrived as a prompt, which is how you test them without a game.

One rule to remember: when a PROMPT hook macro runs, the client leaves the prompt to it and does not set the prompt itself. That is why the
example ends with `prompt({*})`, which puts the text back as the prompt. A hook that does not do this hides the prompt, which can be what
you want (for example, to replace a long prompt with a short one). See [[Hooks]] for hooks in general.

## Setting the prompt from a script

* `prompt(text)` sets the current world's prompt to `text`.
* `/prompt [-a attrs] text` does the same with display attributes, such as `/prompt -aB Ready>` for a bold prompt. See [[/prompt]].

A prompt set by a script is shown without the game's colours.

## Waiting for a prompt

A process started with `-P` takes one step each time a prompt arrives, rather than on a timer. It is the polite way to send a list of
commands: each one goes only after the game has answered the one before.

```
/quote -P -dsend 'route.txt
```

See [[Timers and processes]].

## World types and logging in

The world type you give with `/addworld -T` (or the shortcuts `/addlp`, `/adddiku`, `/addtelnet`) matters for one thing here: how the
automatic login is sent. For a world of type `lp`, `diku` or `aber` (or a type starting with one of those and a dot), the library's login
answers the name prompt with your character name and then sends the password on its own line, instead of the TinyMUD-style
`connect name password`. Those types also set `%lp` on when the world becomes current.

For a world with no type, the library watches the first prompts after connecting: a `login:` prompt makes it treat the world as a telnet world,
and a prompt ending in `?` or `:` makes it a prompt world. It tells you when it does this and suggests setting the type yourself.

See [[Worlds]], [[/addtiny and the other world shortcuts]] and [[Connecting to a game]].

## Settings

| Variable | Default | Meaning |
|---|---|---|
| `%lp` | `off` | kept for TinyFugue scripts, which set it for prompt-style worlds; the clients find prompts by themselves either way |
| `%prompt_wait` | `0.25` | how many seconds to wait for the rest of a line before treating it as a prompt (rule 2 above) |

`/lp on` and `/lp off` are shortcuts for setting `%lp` (see [[Setting shortcuts]]).

## Common questions

**My prompt appears in the scrollback instead of at the input line.** The game ended the prompt with a line break, so it is an ordinary
line. Match it with a trigger instead of the PROMPT hook.

**A trigger on my prompt never fires.** Prompts are not seen by triggers. Use `/def -h'PROMPT pattern'`.

**The prompt vanished after I added a PROMPT hook.** The hook ran, so the client left the prompt to it. Add `/test prompt({*})` to the
hook.

## Compatibility

TinyFugue-compatible for the PROMPT hook, `prompt()` and `/prompt`. TinyFugue uses `%lp` and the world type to decide whether to show
unterminated text as a prompt after a pause; WaypointMU always does, after a quarter of a second, whatever `%lp` says.

## See also

[[Hooks]], [[Triggers]], [[/prompt]], [[Screen and status functions]], [[Telnet and game protocols]], [[Timers and processes]]
