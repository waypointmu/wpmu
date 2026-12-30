---
title: /await and /async
topics: /await, /async
section: Commands
order: 100
---
# /await and /async

Wait for something that takes time (a delay, a web request, a command sent to the game) without stopping the client.

## Usage

```
/await [-t<seconds>] [-d] [var :=] expression
/async [-t<seconds>] [-d] [-o] macro expression
```

## Details

The expression is normally one of the `op_` functions, such as `op_sleep()`, `op_capture()` or `op_http()`.

* `/await` pauses the running macro until the result is there, then goes on with the next statement. Its status is 1 when the operation succeeded. With `var :=` the outcome is kept in `var` as a map with `ok`, `reason` and `result`.
* `/async` returns at once and calls `macro` when the result is there.
* `-t` sets a time limit. `-d` ties the wait to the world's connection. `-o` (only `/async`) calls the macro in the order the waits were started.
* A macro that was called for its result, for example inside an expression, cannot wait. It says "cannot wait here".

## Examples

```
/def later = /await op_sleep(2)%; /echo two seconds have passed
/later
```

## Compatibility

An addition of the script engine. TinyFugue has no such command.

## See also

[[/ondone]], [[/repeat]], [[/quote]]
