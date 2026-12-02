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

Cases write scratch files under `/tmp/`. `scripts/compat.py` gives every run its own directory and maps `/tmp/` in the case to it (and back in the output), so two gate runs at once do not interfere and goldens stay the same everywhere.
