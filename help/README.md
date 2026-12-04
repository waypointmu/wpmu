# wpmu documentation: help topics and the wiki

wpmu's help is WaypointMU's help package (the `help` library of waypointmu-libs: the same topics the WaypointMU Client shows: the
commands, the scripting language, functions, the library, Lua and JavaScript, CMCP, reference), plus the few topics only wpmu has, one file
per topic in `topics/` here (installing, the screen and keys, `/restart`, `/attach`, the squatter, panels and canvases). The package is
installed like tf-lib (beside the program by the installers, else at first start into `~/.wpmu/libs`; `$WPMU_HELP` names another folder);
it is not compiled in. `/help` shows the merged set as terminal pages of at most 20 lines (`/help def`, `/help def2`...; the paging rules
are in the waypointmu help module's README), and `go run ./cmd/helpwiki` turns it into the GitHub wiki. Do not edit the wiki by hand.
Package pages are edited in waypointmu-libs' `help/` (its README has the rules, which apply here too) and reach wpmu with a help release.

wpmu requires a minimum help version (`helpMinVersion`, a floor in its library needs): the first that has a page for every wpmu command.
`testdata/libs/help` is that release (`make help-fixture WPK=...`), and the tests read it, so wpmu cannot pass them with help older than
its commands. Raise both when a command is added.

## A topic file

```
---
title: Squatter address and port     # the page title, the wiki page name and a /help name
topics: squatter-address, /bind      # more names /help answers to (optional); the file name and the title always work
section: Remote access               # the group in /help topics and the wiki sidebar
order: 30                            # position in the section (then by title)
help: no                             # optional: wiki only (not shown by /help)
wiki: no                             # optional: /help only (not published to the wiki)
---
# Squatter address and port

Text...
```

* The file starts with the front matter above and then Markdown. The first line of the body is the `# Title` heading (the wiki drops it: it
  shows the title itself).
* A topic here with the same file name as a shared one replaces it; a name may belong to only one topic.
* **Links** between topics are `[[Squatter pairing]]` or `[[how to pair|Squatter pairing]]` (text first, then the target). The target is a
  title, a file name or any `topics:` name. `/help` prints the text followed by `(/help name)`; the wiki gets a real link. A link that does
  not resolve fails the tests (`go run ./cmd/helpwiki -check` checks them too).
* Use only what both renderers handle: `#` / `##` / `###` headings, paragraphs, `*` and `1.` lists, `|` tables, fenced code blocks,
  `> ` quotes, `**bold**`, `` `code` `` and `[text](https://...)` links. No HTML, no images, no italics with `*` or `_`, no nested tables.
  Keep lines in code blocks under about 70 columns: they are not re-wrapped.
* Write for the user, in wpmu's own words. wpmu is TinyFugue-**compatible**; it is not TinyFugue. Say "gtf", not "TF", for what wpmu does, and
  name TinyFugue only when you mean TinyFugue (its language, its library, its manual). Do not copy text from the TinyFugue manual into a topic.
* Use one of the sections of `SectionOrder` in the shared module (a topic here may add its own section; it sorts after those).

## Sections

Start here, Using the client, Remote access, Commands, Scripting language, Functions, Library, Lua and JavaScript, Console protocol,
Layouts and graphics, Reference, About.

## Building the wiki

```
go run ./cmd/helpwiki -check            validate topics and links
go run ./cmd/helpwiki -out build/wiki   write the pages into build/wiki (including _Sidebar.md, _Footer.md and Home.md from the wiki-only Home topic)
```

The command only writes files, and it overwrites a page of the same name, so build into a fresh directory and compare with the published wiki before copying. Publishing is a separate step: copy `build/wiki/*` into a clone of `https://github.com/itsnotyoutoday/wpmu.wiki.git`,
review the diff, commit and push.

## TinyFugue's manual

`/help` does not use TinyFugue's manual (`tf-help` in the tf-lib library). The only text it takes from that library is TinyFugue's original
copyright notice, which `/help copyright` prints after wpmu's own, because tf-lib is TinyFugue's library. Never copy or paraphrase the
manual into a topic.
