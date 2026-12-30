---
title: /js and /loadjs
topics: /js, /loadjs
section: Commands
order: 100
---
# /js and /loadjs

Run JavaScript, or load a JavaScript module, for the world you are playing in. Both clients have these commands.

## Usage

```
/js code
/loadjs file
```

## Examples

```
/js console.log("hello from JavaScript")
% js: hello from JavaScript
```

Run a command of the scripting language from JavaScript:

```
/js wpmu.tf.eval("/echo " + (6 * 7))
42
```

A module in `~/.wpmu/js/hello.js`:

```
export function start() {
  wpmu.triggers.add({
    pattern: " waves\\.$",
    fn: () => wpmu.tf.eval("/send wave"),
  });
}
```

Load it into the current world:

```
/loadjs hello.js
```

## Details

* Each world has its own JavaScript, started the first time you use it there. The commands act on the current world: the one whose trigger or hook is running, else the world in front.
* `/js code` runs `code` as plain (not module) code in the world's console, where globals stay from one `/js` to the next. The value of the code is not printed: use `console.log()`, which shows its text after `% js:`, or `wpmu.tf.eval("/echo ...")`.
* `/loadjs file` loads an ES module in a sandbox of its own and calls its exported `start()` function (and `stop()`, when it has one, before it is unloaded). A relative name is looked for in the `js` folder of your data folder (`~/.wpmu/js`, shared by both clients); a full path works too. Loading the same file again replaces the copy that was running.
* JavaScript triggers run after the TinyFugue-compatible ones and Lua's, on the line as they left it; its aliases run after Lua's on what is sent.
* Calls are limited in time and memory, like Lua's; see [[Security and permissions]].
* When scripts are switched off with `/scripts off`, these commands say so and do nothing.
* Without a value, each prints a usage line.

## Compatibility

Not TinyFugue commands: JavaScript is a WaypointMU addition.

## See also

[[JavaScript scripting]], [[The JavaScript API]], [[/lua]], [[/scripts]], [[Extensions]]
