# wpmu documentation: help topics and the wiki

wpmu's help is WaypointMU's help package (the `help` library of waypointmu-libs): the topics both clients show (the commands, the
scripting language, functions, the library, Lua and JavaScript, reference) and the topics only wpmu has (installing it, its
screen and keys, `/restart`, `/attach`, the squatter, panels and canvases, its world form), which the package marks `only: tui` or
keeps in `<!-- tui -->` blocks. Help content lives in that one place: wpmu compiles in no topics and reads only the installed package
(beside the program by the installers, else at first start into `~/.wpmu/libs`; `$WPMU_HELP` names another folder). `/help` shows it
as terminal pages of at most 20 lines (`/help def`, `/help def2`...; the paging rules are in the waypointmu help module's README),
and `go run ./cmd/helpwiki` turns it into the GitHub wiki. Do not edit the wiki by hand.

Every topic, wpmu's own included, is edited in waypointmu-libs' `help/` (its README has the authoring rules: front matter, links,
front-end blocks, per-topic `since:`/`until:`) and reaches wpmu with a help release.

wpmu requires a minimum help version (`helpMinVersion`, a floor in its library needs): the first that has a page for every wpmu command
and every topic wpmu needs. `testdata/libs/help` is that release (`make help-fixture WPK=...`), kept exactly as released. The tests read
`testdata/libs-next/help` instead: the help repository's files as they are now (`make help-next HELP=...`), so a command cannot pass them
without its page, even before a help release exists. Raise `helpMinVersion` and the pinned release when the release that documents a
command is out.

## Building the wiki

```
go run ./cmd/helpwiki -check            validate topics and links
go run ./cmd/helpwiki -out build/wiki   write the pages into build/wiki (including _Sidebar.md, _Footer.md and Home.md from the wiki-only Home topic)
```

`-help` (or `$WPMU_HELP`) names the help package's files folder; the default is `../waypointmu-libs/help/files`. The command only
writes files, and it overwrites a page of the same name, so build into a fresh directory and compare with the published wiki before
copying. Publishing is a separate step: copy `build/wiki/*` into a clone of `https://github.com/itsnotyoutoday/wpmu.wiki.git`, review
the diff, commit and push.

## TinyFugue's manual

`/help` does not use TinyFugue's manual (`tf-help` in the tf-lib library). The only text it takes from that library is TinyFugue's original
copyright notice, which `/help copyright` prints after wpmu's own, because tf-lib is TinyFugue's library. Never copy or paraphrase the
manual into a topic.
