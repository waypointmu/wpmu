---
title: Using the help
topics: topics, index, help-help, help system, searching help
section: Start here
order: 20
---
# Using the help

The help is a set of short topics, one per command, function or idea. Both clients show the same topics: wpmu prints them in the
output window, and the WaypointMU Client opens them in its help window.

## Asking for a topic

```
/help                  this help's first page
/help topics           every topic, section by section
/help /def             the page for a command
/help strlen()         the page for a function
/help triggers         a page about an idea
```

Every topic answers to several names: its title, and the short names listed for it. Case does not matter. You can leave the slash
off a command and the parentheses off a function, so `/help def` and `/help strlen` work too. A command that shares a page with its
relatives (`/undef`, `/undefn`, `/untrig`...) opens that shared page.

`/help topics` (or `/help index`) lists every topic in its section, with the name to type for it. [[Command reference]] lists every
command, and [[Functions]] every function.
<!-- tui -->

## Pages

In wpmu every help page fits one screen. A longer topic is split into pages: the first is `/help def`, the next `/help def2`, then
`/help def3`, and each page but the last ends with "(continued in /help def2)" naming the next. `/help commands` lists every command
and `/help entries` every name the help answers to; both are split into pages the same way.

When a help page is longer than your window (a small terminal), wpmu stops and shows "(press space to continue or esc to cancel)" with the cursor
on that line: Space shows the next screenful, Esc skips the rest.
<!-- end -->

## When a name is not found: searching

If no topic has the name you typed, `/help` searches all the topics for it. A topic counts as a match when it mentions every word
you typed; one where a word is one of the topic's names comes first, then one where it is in the title, then the rest.

```
/help speedwalk          a name: opens its page
/help hi                 not a name: lists /hilite, /histsize...
/help gag spam           words: lists the topics that mention both
```

wpmu prints the names that begin with what you typed and then the matching topics, best first, each with the name to type for it.
The WaypointMU Client shows the results in its help window, which also has a search box (press `/` inside it).

## How the pages are written

* Commands are named with their slash: `/def`, `/addworld`. Functions are named with parentheses: `strlen()`, `regmatch()`.
* A command page has the same parts in the same order: what the command is for, **Usage** (its syntax), **Options**, **Examples**,
  **Details**, **Compatibility** and **See also**.
* In a usage line, words in square brackets are optional and `|` separates alternatives: `/fg [-n] [world]`.
* Example lines are typed exactly as shown. Where an example shows output, it is what the client really printed.
* **TinyFugue-compatible** under Compatibility means the command behaves as it does in TinyFugue. When it does not, the page says how
  it differs.
* When the two clients behave differently, the page says which is which: "wpmu" is the terminal client, "the WaypointMU Client" is
  the desktop app.

## Links

A link names another topic. In wpmu it shows as the topic's title followed by what to type for it, for example
"Triggers (/help triggers)". In the WaypointMU Client you click it. "See also" at the end of a page lists the topics that go with it.

## Where the help comes from

This help is written by the WaypointMU project for both clients, and it is part of the program, so it works before any library is
downloaded. TinyFugue's own manual is not used. The same pages are also published as wpmu's wiki on GitHub.

See also: [[Welcome to WaypointMU]], [[/help]], [[Glossary]].
