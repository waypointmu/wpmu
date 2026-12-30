---
title: File transfer
topics: download, upload, filexfer.tf, /getfile, /getfile_muck, /getfile_lp, /getfile_unix, /putfile, /putfile_muck, /putfile_lp, /putfile_unix
section: Library
order: 100
---
# File transfer

`filexfer.tf` copies a text file between your computer and a game, by driving the game's own line editor: it types the editor
commands for you, and either feeds it your file line by line (upload) or records what the editor prints (download). It needs no
special support from the game beyond the editor. Load it with:

```
/require filexfer.tf
```

## Usage

```
/putfile local [remote]          upload (MUCK editor)
/getfile local [remote]          download (MUCK editor)
/putfile_muck local [remote]     upload with a MUCK's @edit
/getfile_muck local [remote]     download with a MUCK's @edit
/putfile_lp local [remote]       upload with an LP mud's ed
/getfile_lp local [remote]       download with an LP mud's ed
/putfile_unix local [remote]     upload through a Unix shell's ed
/getfile_unix local [remote]     download through a Unix shell
```

`local` is the file on your computer; `remote` is the name on the game, which defaults to the same name. `/putfile` and `/getfile`
are the MUCK versions. Command names ignore case, so `/putfile_MUCK` is the same command.

## Examples

Upload `look.txt` into the MUCK program or list `look-desc`:

```
/putfile look.txt look-desc
```

This sends `@edit look-desc`, the editor's insert command `i`, every line of `look.txt`, a `.` to end the insert and `q` to quit.

Download it again:

```
/getfile look.txt look-desc
```

## Details

* **MUCK** (`_muck`): uploading sends `@edit remote`, `i`, the lines, `.` and `q`. Downloading sends `@edit remote`, `1 99999 l` (list
  every line) and `q`; when the game prints `Entering editor.` the client starts writing everything that follows into `local`, hiding
  it from the screen, and stops at `Editor exited.`
* **LP** (`_lp`): uploading is the same as the Unix version below. Downloading sends `ed remote`, `1,$p` and `q`, and records from
  the first line that starts with `:` (ed's prompt) until `:Exit from ed.`
* **Unix** (`_unix`), for a world that is a shell account: uploading sends `ed remote`, deletes everything (`1,$d`), appends your
  lines with `a` ... `.`, then `w` and `q`, so the remote file is replaced. Downloading sends `cat remote; echo GETFILE DONE` and
  records until the `GETFILE DONE` line.
* A download replaces `local`: it first deletes the old file with a shell command, then writes with `/log -w`. Where shell commands
  are not available (the WaypointMU Client) the old file is not deleted first, so download to a new file name.
* The transfer goes to the current world, and you must be connected. Lines are sent as they are, so a line the editor treats
  specially (a lone `.`, for example) ends the insert early.
* Downloads use triggers that fire once. If the game prints something unexpected and the download never ends, remove the
  leftover triggers with `/purge -i *getfile*` and stop the recording with `/log -w OFF`.

## Compatibility

TinyFugue-compatible: it behaves as TinyFugue's library file of the same name.

## See also

[[/quote]], [[/log]], [[Triggers]], [[The script library]]
