# Remote control of a running wpmu

[← wpmu README](../README.md)

```
wpmu --remote-inspect instance=<pid|name>     let a tool on this computer (Claude Code) look into it
wpmu --remote-act     instance=<pid|name>     ... and act in it
wpmu --remote-off     instance=<pid|name>
```

`--remote-port N` chooses the port; without it the first free one from 47701 is taken. It prints the URL, the token
file and the `claude mcp add` line, and works while the instance is detached (the screen keeps the last window
size). You confirm it by typing `yes` at that terminal. Requests from anything a wpmu started (`/sh`, `/quote !`,
a pipe, a script) are refused. wpmu shows `REMOTE` on its status line, and says so when you come back. This does
not protect against a program of your own user that sets out to hide where it came from: that program can already
read your files.


