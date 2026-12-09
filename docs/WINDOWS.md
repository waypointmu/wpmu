# wpmu on Windows

wpmu runs in a Windows console: Windows Terminal, the classic console window (conhost) and ConPTY
hosts (VS Code's terminal, ssh into Windows), on Windows 10 version 1607 or later and Windows 11,
amd64 and arm64. This page records how, what differs from Unix, and what has been checked.

## The console backend (internal/ui/term_windows.go, conin.go)

| | how |
|---|---|
| output | `ENABLE_VIRTUAL_TERMINAL_PROCESSING` and `ENABLE_PROCESSED_OUTPUT` on standard output, with `DISABLE_NEWLINE_AUTO_RETURN` where the console has it; the same VT stream as on Unix. A console without VT processing (before 1607) is refused with a message. |
| raw mode | input mode without `ENABLE_LINE_INPUT`, `ENABLE_ECHO_INPUT` and `ENABLE_PROCESSED_INPUT` (Ctrl+C is a key, as in a raw tty), with `ENABLE_WINDOW_INPUT` and `ENABLE_VIRTUAL_TERMINAL_INPUT`. |
| restore | `Close` puts back both original modes (deferred in `Main`, as on Unix). Ctrl+Break and closing the console window (Go's `os.Interrupt` and `SIGTERM` on Windows) restore and exit. A Go panic on another goroutine exits without restoring, as on Unix. |
| keys | `ReadConsoleInputW`; with VT input the console already sends xterm sequences (arrows, function keys, Alt as ESC prefix, Ctrl combinations as control characters) one character per key event, and they are passed on unchanged, surrogate pairs joined. On a console without VT input the decoder encodes cursor keys, Home/End/Insert/Delete/PgUp/PgDn, F1-F12, Shift+Tab, Alt and AltGr itself, with xterm's modifier parameters. |
| paste | arrives as typed characters, as on Unix (wpmu does not enable bracketed paste anywhere; a terminal that sends `ESC [200~ … ESC [201~` anyway has it passed through). |
| mouse (`%mouse`) | the same `?1000h ?1006h` request as on Unix: Windows Terminal answers with SGR reports through VT input. For conhost, `ENABLE_MOUSE_INPUT` is turned on (and Quick Edit off) while the mouse is on, and console mouse records become SGR reports (presses, releases, wheel; window coordinates). Once the terminal itself sends an SGR report, mouse records are ignored so nothing is doubled. |
| resize | `WINDOW_BUFFER_SIZE_EVENT` records, plus a 500 ms check of the window rectangle (conhost with a tall buffer changes only the window), both feeding the same `Resized` channel. |
| pause (/restart's key hand-over) | the reader waits on the console handle and an event; `Pause` sets the event and parks it, as the Unix reader parks on its pipe. |
| detection (termdetect.go) | layer 1 reads a Windows console with no `TERM`, `COLORTERM` or `LANG` as xterm-256color, truecolor, UTF-8 (`termEnv`); the DA1 probe runs as on Unix under the 1 s cap (Windows Terminal and conhost answer DA1), and `/set color_depth` overrides. |

## Every system-specific spot

| place | Unix | Windows |
|---|---|---|
| terminal (internal/ui/term_*.go) | termios, `select` | console API (above) |
| SIGWINCH | resize signal | console buffer size events + window check |
| SIGTSTP, `/suspend` | stops the process | no job control: `ui.CanSuspend` is false, `/suspend` says "not supported by this terminal" |
| SIGINT | raw mode: Ctrl+C is a key | the same (processed input off); Ctrl+Break restores the console and exits |
| SIGINT/SIGTERM in `--headless` | stop cleanly | the same (Go maps Ctrl+C/Ctrl+Break and console close to them) |
| `/restart`, `/update -r` | exec in place | not supported, says so (restart_other.go; owner ruling) |
| `/sh`, `/quote !cmd`, `tfopen(cmd, "p")` | `sh -c` | `%COMSPEC%` (cmd.exe) `/d /s /c "cmd"`, command line as typed, CRLF output read as lines (gtfparser v0.0.14) |
| mail check, stream modes (gtfparser `*_other.go`) | stat atime | no mail check; streams `r`/`w` |
| data folder | `~/.wpmu` | `%APPDATA%\WaypointMU` (waypointmu `paths`; `WPMU_HOME` overrides on both) |
| startup files | `~/.tfrc` (or `~/tfrc`, `./.tfrc`, `./tfrc`), then `~/.wpmurc` | `%USERPROFILE%\.tfrc` (or `tfrc`), then `%APPDATA%\WaypointMU\wpmurc.tf` |
| world list | `~/.wpmu/worlds.tf` (`~/tiny.world` while that exists alone) | `%APPDATA%\WaypointMU\worlds.tf`, written with `/` separators in `WORLDFILE` |
| logs | `/log` paths as given; `--headless` in `<data>/logs` | the same |
| libraries | release archive's `lib/wpmu`, or `<data>/libs` | the zip's `lib\wpmu` (with `install.json`), or `%APPDATA%\WaypointMU\libs` |
| start-up library | cairn-tf in the libraries (`stdlib.wpmu-tui.tf` is loaded first) | the same, under `%APPDATA%\WaypointMU\libs\cairn-tf` |
| decisions (ledger) | `~/.wpmu/state.json` (lock file `state.json.lock`) | `%APPDATA%\WaypointMU\state.json`; the lock is a file created exclusively, so it works the same on Windows |
| installer | `install.sh` | none: the zip (below) |
| self-update | replaces binary and library | reports the new version; installing in place returns `update.ErrWindows` (a running .exe cannot be replaced yet) |
| squatter state | `<data>/squatter` | the same folder under `%APPDATA%\WaypointMU` |
| file permissions | 0600 for secrets | Windows ignores the mode; the files are in the user's own profile |

## Packaging

`scripts/dist.sh VERSION windows amd64|arm64` (also `scripts/package.sh --windows VERSION GOARCH`,
`make dist-windows`, and `make dist-all`) writes `dist/wpmu-VERSION-windows-<arch>.zip`:
`bin\wpmu.exe`, `lib\wpmu\` with wpmu's own scripts, `share\waypointmu\libs\` with the signed base libraries
(tf-lib, cairn-tf, help; the first start installs them, nothing is compiled in), `lib\wpmu\install.json`,
`README.md`, `LICENSE`.
`SHA256SUMS` lists the zips too.

MSI (ruling R6: "the Windows MSI installs or fetches them during setup"): not built. The zip is the
layout an MSI would install (program and `lib\wpmu` under one folder); the MSI itself (WiX, a Start
menu entry, PATH) is still to do. Until then the zip's bundled libraries and the first-run prompt
(into `%APPDATA%\WaypointMU\libs`) cover the libraries.

## Verification

No Windows machine, Wine or VM was available. Checked: `GOOS=windows GOARCH=amd64|arm64 go vet ./...`
and builds (`make vet-windows`), the zips, and on macOS the GOOS-independent parts: the console
record decoder (`conin_test.go`: VT pass-through, legacy key encoding, mouse records, raw
`INPUT_RECORD` parsing), the path layout for Windows inputs (`paths_test.go`), the Windows terminal
environment (`termenv_test.go`) and cmd.exe's command line (gtfparser `shell_test.go`).
Not run on real Windows: the console modes, `ReadConsoleInputW` and the wait/pause, resizes, mouse
in conhost and Windows Terminal, the DA1 probe's answers, `/sh` through cmd.exe, and the zip's first
start.

## Speech to text

wpmu has none on any platform (it is a WaypointMU Client feature): its builds never set the `wpmu_speech` tag, and
`/speech` says so.
