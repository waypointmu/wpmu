# Developing wpmu

[← wpmu README](../README.md)

Building, testing and the compatibility gate. The user-facing overview is the README.

## Building

Needs Go 1.27 or newer.

    go build -o wpmu ./cmd/wpmu      # or: make build / make run

Speech to text is only in the WaypointMU Client: wpmu never sets the `wpmu_speech` build tag (waypointmu's design
doc 18), links no recognizer, and `/speech` says so.

wpmu imports the shared engine module github.com/waypointmu/waypointmu (its connection stack is
`waypointmu/net`) at a tagged release. To change both at once, use a `go.work` listing both checkouts.

The scripting engine is a separate module, [gtfparser2](https://github.com/waypointmu/gtfparser2), pulled in as a
normal dependency (pinned in `go.mod`). To work on both repositories at once, a git-ignored `go.work`
(`use ( . ../gtfparser2 )` with a sibling checkout) gives one compile with engine edits seen immediately. Any change
the client needs in the scripting engine is made in the engine repository, not here.


## Tests

Tests: `GOWORK=off go test ./...`. Against real tf: `python3 scripts/compare_tf.py`
(needs `TF_REF`/`TF_LIB`, see [`scripts/env.sh`](../scripts/env.sh); `conn-*` scenarios drive both clients against local TCP
servers the harness starts; `TF_CACHE=dir` reuses real-tf screens between runs). Against the local Evennia test game:
`python3 scripts/e2e_evennia.py` (skipped when it is not running); remote attach end to end (a headless engine,
two GUI heads, suspend and resume): `GTF_LIVE=127.0.0.1:4101 GOWORK=off go test ./internal/client -run TestHeadlessAttachLive`.

## Compatibility gate

wpmu must behave like gtf at commit `dc4b40a`, the client as it was when the WaypointMU overhaul started. `make compat` runs every case in `testdata/compat/cases` and compares it with goldens recorded from that baseline; intended differences are listed in `testdata/compat/deviations.txt`. See [`testdata/compat/README.md`](../testdata/compat/README.md).

