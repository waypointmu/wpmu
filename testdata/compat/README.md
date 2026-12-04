# Compatibility gate

wpmu must behave like gtf did when the WaypointMU overhaul started. The baseline is **gtf at commit `dc4b40a`** (the last `main` before the rename to wpmu). Stock TinyFugue is not part of this gate; gtfparser keeps its own comparison with real tf.

- `cases/`: TF case files. Everything except `client_*.tf` was copied from gtfparser `testdata/cases` (and `testdata/cases2`, prefixed `cases2_`) on 2026-12-02. `client_*.tf` exercise the client layer the refactor moves: worlds, kecho and /localecho, hooks, the status line, key bindings, client variables, identity. New cases may be added; record their goldens with the baseline binary.
- `golden/`: what the baseline printed for each case.
- `deviations.txt`: cases whose difference is intentional, each with a reason. Anything else that differs fails the gate.

```
make compat                                   # build wpmu, check against the goldens
git worktree add /tmp/gtf-base dc4b40a        # to (re)record goldens
(cd /tmp/gtf-base && GOWORK=off go build -o /tmp/gtf-base/gtf ./cmd/gtf)
scripts/compat.py --record --bin /tmp/gtf-base/gtf
```

Each case runs in a pty with an isolated HOME, `-n` (no autoconnect), the client's own embedded TF library, and output captured through `tfwrite`, the same way gtfparser's `scripts/difftest.py` does.

## Scratch files

Cases write scratch files under `/tmp/`. `scripts/compat.py` gives every run its own directory and maps `/tmp/` in the case to it (and back in the output), so two gate runs at once do not interfere and goldens stay the same everywhere. That directory is always under `/tmp` (never `$TMPDIR`), and the libraries are reached through links in it rather than through the checkout's path, so every path the client prints has the same length on every machine: a longer one wraps the startup messages onto more rows, fills the window, and changes what the `term` case's `moresize()`, `morescroll()` and `nactive()` report.

## wpmu-only cases

`wpmu-only/` holds cases for what gtf never had (Lua and the engine's trigger dispatch, decision C14 in waypointmu `docs/design/01-decisions.md`), so they cannot have gtf goldens. Their goldens are recorded from wpmu and reviewed by hand; a change to one is a behaviour change to explain in the commit. `make compat` runs both sets; `scripts/compat.py --set wpmu-only [--record]` runs only these.

Server cases may use `;;compat-recvlog` (the fake game logs every text line it receives) and `;;compat-on: CUE => LINE|LINE` (the game sends those lines when the client sends CUE), so lines arrive after a case has set up its scripts.
