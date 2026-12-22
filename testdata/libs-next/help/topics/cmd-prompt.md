---
title: /prompt
topics: /prompt
section: Commands
order: 100
---
# /prompt

Sets the current world's prompt: the text shown in front of what you type.

## Usage

```
/prompt [-aattrs] [-p] text
```

## Options

| Option | Meaning |
|---|---|
| `-aattrs` | display attributes for the text, as in [[Display attributes and colours]] |
| `-p` | read `@{attr}` codes inside the text |

## Examples

A trigger that turns a game's prompt line into a prompt:

```
/def -mregexp -t'^<([0-9]+)hp ([0-9]+)mp> *$' -ag hpprompt = \
    /prompt <%{P1}hp %{P2}mp>
```

The `-ag` gags the original line, so it shows only as the prompt. `%{P1}` needs its braces here, because letters follow it.

## Details

* The prompt belongs to the world in front; it is replaced by the next prompt the game sends, or by the next `/prompt`. Text the game sends without a newline at the end becomes the prompt automatically when the world's type asks for it ([[Prompts]]).
* Setting a prompt also wakes processes waiting for one (`/repeat -P`, `/quote -P`; see [[Timers and processes]]).
* Returns 1, or 0 when no world is in front.
* Both clients show the prompt as plain text for now: the attributes from `-a` and `-p` are accepted but not drawn.
* `/prompt` is a library macro for the `prompt()` function, with `decode_attr()` applied to the text.

## Compatibility

TinyFugue-compatible, except that colours in the prompt are not shown.

## See also

[[Prompts]], [[Triggers]], [[Screen and status functions]]
