---
title: Command reference
topics: commands, builtins, command index, list commands, command-list
section: Commands
order: 1
---
# Command reference

Every command of WaypointMU's TinyFugue-compatible language, grouped by what it is for. Both clients, wpmu and the WaypointMU Client,
understand all of them. Each client also has a few commands of its own (its screen, its windows, its updates): see [[client]].

Type `/help` and a command's name, such as `/help /def`, to go straight to its page.

## Macros and triggers

* [[/def]]: define a macro, trigger, hook or key binding; every option
* [[/edit]]: change an existing macro in place
* [[/undef and related]]: remove macros by name, number, trigger pattern or hook event
* [[/list]]: show macros, all or a selection
* [[/listdef and the other lists]]: list one kind of macro (triggers, gags, hilites, bindings, hooks)
* [[/purge and related]]: remove every macro matching a description
* [[/trigger]]: run your triggers on a line of text, to test them
* [[/trig and its shortcuts]]: quick triggers from a pattern and a body
* [[/hook]]: run commands when the client does something; switch hooks on and off
* [[/gag and /nogag]]: hide lines that match a pattern
* [[/hilite and /nohilite]]: make matching lines, or parts of them, stand out
* [[/bind and /unbind]]: attach commands to keys
* [[/ismacro and /isvar]]: test whether a macro or variable exists

## Variables

* [[/set and /unset]]: set, show and remove global variables; export them to programs
* [[/let]]: local variables inside a macro
* [[/listvar]]: list variables matching a pattern
* [[/toggle]]: flip a variable between 0 and 1
* [[Setting shortcuts]]: one-word commands such as `/wrap`, `/more`, `/borg` and `/sub` that set a special variable

## Control flow

* [[/if]]: run commands only when a condition holds
* [[/while]]: repeat commands while a condition holds
* [[/for]]: count from one number to another
* [[/break]]: leave a loop early
* [[/return and /result]]: end a macro and give it a value
* [[/exit]]: stop loading a script file
* [[/true, /false and /:]]: commands that only succeed or fail
* [[/not]]: run a command and negate its result

## Evaluation and text

* [[/test]]: evaluate an expression for its effect or value
* [[/expr]]: evaluate an expression and print the value
* [[/eval]]: run text as a macro body, substituting it first
* [[/echo]]: show a line on your screen
* [[/send]]: send a line to a game exactly as it is
* [[/substitute]]: replace the line a trigger matched
* [[/replace]]: replace text inside a string
* [[/shift]]: drop a macro's first arguments
* [[/first, /last, /nth and /rest]]: pick words from a list
* [[/split]]: split `name = value` text in two
* [[/rand]]: a random number
* [[/escape]]: put backslashes before chosen characters

## Worlds and connections

* [[/addworld]]: define a world (a game to connect to)
* [[/addtiny and the other world shortcuts]]: define a world of a given type
* [[/world]]: connect to a world, or switch to it
* [[/connect]]: open a connection
* [[/reconnect]]: connect again to a world that was disconnected
* [[/dc]]: disconnect
* [[/fg and /bg]]: bring a connection to the front, or send all to the back
* [[/unworld and /purgeworld]]: remove world definitions
* [[/renameworld]]: rename a world
* [[/saveworld]]: save world definitions to a file
* [[/listworlds]]: list defined worlds
* [[/listsockets]]: list open connections
* [[/worldset]]: per-world settings
* [[Game type]]: show or choose what kind of game a world is (`/gametype`)
* [[/telnet]]: connect to any host and port, telnet style
* [[Connecting through a proxy]]: reach a game through a proxy server
* [[/reply and /retry]]: old trigger switch, and retrying a failed connection

## Input, history and display

* [[/input and /grab]]: put text on the input line
* [[/paste]]: send pasted text line by line
* [[/cat]]: type several lines and run them as one
* [[/recall]]: look back through history
* [[/recordline]]: add a line to history
* [[/histsize]]: change the size of a history
* [[/limit and /unlimit]]: show only lines that match a pattern
* [[/localecho]]: control whether what you type is echoed, for passwords
* [[/prompt]]: set the prompt shown above the input line
* [[/status_add and the status commands]]: change the status line
* [[/dokey]]: perform an editing key's action from a script
* [[/beep]]: ring the bell
* [[/emoji]]: find emoji and their shortcodes
* [[/speech]]: turn the microphone on or off for speech to text
* [[/command]]: list, run and remove addon commands (/commands lists them)

## Processes and system

* [[/repeat]]: run a command repeatedly or later
* [[/ps]]: list running processes
* [[/kill]]: stop a process
* [[/quote]]: send a file, a command's output or a program's output to a game
* [[/sh and /sys]]: run a shell command
* [[/time and /runtime]]: show the time; time a command
* [[/signal]]: send a signal to the client
* [[/suspend]]: suspend the client
* [[/quit]]: leave the client
* [[/restrict]]: switch off dangerous features for the rest of the session
* [[/watchdog and /watchname]]: stop repeated lines and spammers
* [[/core and /reboot]]: TinyFugue's debugging and restart commands
* [[/version and /ver]]: the client's version
* [[/features]]: what this build supports
* [[/bugreport]]: collect a bug report (version, terminal, recent errors) into a zip for an issue
* [[/help]]: this help

## Logging and files

* [[/log]]: record a session to a file
* [[/load and related]]: run a script file; load once; load saved macros
* [[/save and related]]: write macros to a file
* [[/liststreams]]: list open files
* [[/lcd, /cd and /pwd]]: change and show the current folder

## Lua, JavaScript and packages

* [[/lua]]: run and load Lua
* [[/js and /loadjs]]: run and load JavaScript
* [[/scripts]]: the scripts and packages that are loaded
* [[/devtools]]: the Developer Tools: console, protocol inspector, events
* [[/copy]]: put text on the clipboard; selecting with the mouse
* [[/package]]: install, update and remove packages
* [[/mudletrepo]]: get Mudlet packages from the Mudlet repository
* [[/extensions]]: the built-in extensions
* [[/fetch_libs]]: download the script libraries

## Not supported

* [[Commands that are not supported]]: TinyFugue commands WaypointMU does not have (Python, and a few others), and what to use instead

## See also

[[The scripting language]], [[Functions]], [[Special variables]], [[The TinyFugue library]], [[client]]
