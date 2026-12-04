---
title: /hook
topics: /hook
section: Commands
order: 100
---
# /hook

Runs commands when the client does something (connects to a world, loses a connection, is about to send a line, loads a file...) rather
than when the game sends text. `/hook` is a short form of `/def -h`; it also turns all hooks on and off.

## Usage

```
/hook EVENT[|EVENT...] [pattern] [= body]
/hook on
/hook off
/hook
```

* With an event, it defines a nameless hook macro. The optional pattern must match the event's arguments for the hook to run.
* `/hook on` and `/hook off` switch every hook on or off (they set the `%hook` variable).
* `/hook` alone reports `% Hooks enabled` or `% Hooks disabled`.

## Examples

These lines are written as they would appear in a script file:

```
/hook CONNECT = /echo Hello again, %1
/hook DISCONNECT|CONFAIL = /echo lost %1
/hook SEND quit = /echo -e type /quit to leave
/listhook
```

```
% 751: /def -p0 -hCONNECT = /echo Hello again, %1
% 752: /def -p0 -hCONFAIL|DISCONNECT = /echo lost %1
% 753: /def -p0 -mglob -h'SEND quit' = /echo -e type /quit to leave
```

Try them without a connection:

```
/trigger -hCONNECT Arcadia
/trigger -hSEND quit
```

```
Hello again, Arcadia
type /quit to leave
```

The `SEND` hook also stops the word `quit` from being sent: a `SEND` hook that runs takes over the line, unless it was defined with
`-q`.

## Details

* The event's arguments are the macro's `%1`, `%2`, ... and `%*`. Each event passes its own: the world's name for `CONNECT`, the line for
  `SEND`, the file name for `LOAD`. [[Hooks]] lists every event and its arguments.
* An unknown event name is refused: `% HOOK -h: invalid hook event "NAME"`.
* The pattern uses the current `%matching` style (normally glob) and is read when the hook is defined.
* Hooks made with `/hook` have priority 0 and no name. For a name, a priority, fall-through, a world or a shot count, use `/def -h`
  with the options you want.
* Each `/hook` adds another macro; several hooks on one event run by priority, like triggers.
* With `%hook` off no hook macros run at all, including the ones the library defines.
* The return value is the new macro's number, or 0.

## Compatibility

TinyFugue-compatible. The clients fire some events of their own (such as `GMCP` and `MSDP`); see [[Hooks]].

## See also

[[Hooks]], [[/def]], [[/undef and related]], [[/listdef and the other lists]], [[/trigger]]
