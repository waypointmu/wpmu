---
title: JavaScript scripting
topics: javascript, js scripting
section: Lua and JavaScript
order: 40
---
# JavaScript scripting

Both clients run **JavaScript** (modern JavaScript, with modules, promises and `async` functions) next to the scripting language and Lua. It is the language the client's own extensions are written in, such as the CMCP console client, and your scripts use the same `wpmu` API they do.

JavaScript is the same in wpmu and the WaypointMU Client.

## Try it

`/js` runs JavaScript for the world in front:

```
/js console.log("hello from JavaScript")
/js console.log([1, 2, 3].map((n) => n * n).join(" "))
```

`console.log` writes a line starting with `% js:` to your screen. Like `/lua`, `/js` keeps its globals from one command to the next. See [[/js and /loadjs]].

## A script file

A script file is a JavaScript module that exports a function called `start`:

```
// greet.js
export function start(ctx) {
  wpmu.triggers.add({
    pattern: "^(\\w+) says, \"hello\"",
    fn: (m) => wpmu.tf.eval("/send say Hello, " + m.groups[1]),
  });
  console.log("greet.js loaded in " + ctx.world);
}
```

Save it in your JavaScript folder and load it into the world in front:

```
/loadjs greet.js
```

* `start(ctx)` runs once when the file is loaded. `ctx.world` is the world's name.
* An optional `export function stop(reason)` runs when the script is unloaded.
* The functions must be exported under exactly those names; `export default` is not looked at.
* Loading the same file again replaces the copy that was running.
* A script file is one module: `import` reaches only files next to it inside a package, so for a script of your own put everything in one file (a bundler can join several).

## Where scripts live

| client | folder |
|---|---|
| macOS, Linux | `~/.wpmu/js` |
| Windows | `%APPDATA%\WaypointMU\js` |

Both clients share the folder. A name without a folder is looked up there. Nothing runs by itself: load scripts from a startup file or a `CONNECT` hook, as for Lua (see [[Lua scripting]]).

## One set of scripts per world

Each world has its own JavaScript, started the first time that world needs it. Every file you load runs in its own separate space, with its own globals and its own memory limit, so one script cannot break another. They meet through events (`wpmu.events`) and through the game.

## Where JavaScript runs in the order of things

A game line goes through the scripting language's triggers, then Lua's, then JavaScript's; each sees the line as the one before left it, a Lua rewrite or gag included. A JavaScript trigger never stops the ones after it.

What you type goes through the scripting language, then Lua's aliases, then JavaScript's, then to the game. A line starting with `/` is a command and goes no further than the scripting language.

## Talking to the other languages

`wpmu.tf.eval("/echo hi")` runs one line of the scripting language as if you typed it in that world, so it can also reach Lua (`/lua ...`). Only your own scripts may use it: the ones you load with `/loadjs` and the `/js` line. A package or an extension that calls it gets a permission error.

## Timers and the standard globals

`setTimeout`, `setInterval`, `clearTimeout`, `clearInterval`, `queueMicrotask` and `console` (`log`, `info`, `warn`, `error`) work as in a browser. Times are in milliseconds; the shortest timer is 10 ms and a script may have 256 at once.

There is no `document`, no `window` and no access to your files or programs.

## Limits

Each call into a script (a trigger, a timer, loading the file) has a time limit, and each script has a memory limit. A call that goes over is stopped and reported, and the client keeps running. A script that goes over the hard limits three times within a minute is switched off. `/scripts off` stops every Lua and JavaScript state at once. The settings are in [[Security and permissions]].

## See also

[[The JavaScript API]], [[/js and /loadjs]], [[/scripts]], [[Lua scripting]], [[Storing data]], [[Extensions]].
