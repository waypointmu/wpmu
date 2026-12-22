---
title: Commands that are not supported
topics: /python, /python_call, /python_kill, /python_load, /calllua, /purgelua, /control, /squat, python, tf module, tf python, tf.err, tf.eval, tf.getvar, tf.out, tf.send, tf.tfrc, tf.world, unsupported commands
section: Commands
order: 100
---
# Commands that are not supported

A few TinyFugue commands and functions have no place in WaypointMU. They still exist, so a script that uses them loads, but running one prints a message such as:

```
/python 1+1
% PYTHON: not supported by this client
```

and returns 0. The same goes for the functions `python()`, `calllua()`, `atcp()` and `option102()`. This page says what to use instead.

## Python

| Name | Was for |
|---|---|
| `/python` | Run a line of Python. |
| `/python_load` | Load a Python module. |
| `/python_call` | Call a Python function, passing it text. |
| `/python_kill` | Stop the Python interpreter. |
| `python()` | Evaluate Python in an expression. |

Python code written for TinyFugue imports a module called `tf`, with `tf.eval()` (run a command), `tf.out()` and `tf.err()` (print), `tf.send()` (send to a world), `tf.getvar()` (read a variable), `tf.world()` (the current world) and `tf.tfrc()` (the startup file's name). None of this is available.

**Instead:** WaypointMU runs Lua and JavaScript next to its TinyFugue-compatible language, both sandboxed and both able to run commands, send text and read variables. Most Python helpers translate directly:

| Python with tf | Lua | JavaScript |
|---|---|---|
| `tf.eval("/echo hi")` | `wpmu.tf("/echo hi")` | `wpmu.tf.eval("/echo hi")` |
| `tf.send("look")` | `wpmu.send("look")` | `wpmu.tf.eval("/send look")` |

See [[Lua scripting]] and [[JavaScript scripting]].

## TinyFugue's Lua plug-in

Some TinyFugue builds had a Lua plug-in with `/loadlua`, `/calllua` and `/purgelua` and functions such as `tf_eval`. WaypointMU's Lua is different and richer: `/loadlua` is WaypointMU's own command (it loads a script into the current world's Lua), while `/calllua` is not supported, and neither is `/purgelua` except in the web client, where it stops the world's Lua.

**Instead:** call a Lua function from a trigger with `/lua myfunction("%*")`, and start a world's Lua afresh with `/lua_reload`. See [[/lua]].

## Remote control: /squat and /control

`/squat` and `/control` are commands of the squat build of TinyFugue, which paired with a remote client and decided who could type into each world. WaypointMU accepts them so old scripts load, and does nothing with them. **Instead:** wpmu's remote relay does this work with `/relay` (`/relay on`, `/relay pair`, `/relay who`).
<!-- tui -->
See [[squatter]].
<!-- end -->

## See also

[[TinyFugue compatibility]], [[Lua scripting]], [[JavaScript scripting]], [[Protocol functions]]
