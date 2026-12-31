---
title: /restart
topics: /restart /reboot
section: Commands
order: 100
only: gui
---
# /restart
<!-- gui -->

Starts the WaypointMU Client again, running the newest installed version (after **/update install**, that is the new one).

## Usage

```
/restart        restart; refuses if a game connection would end
/restart -n     only say which connections would end
/restart -f     restart anyway
/restart --full start from scratch (the same here)
/reboot         another name for /restart
```

## Details

* The client does not carry a connection over to the new copy: **every game this client holds itself is disconnected** and
  you connect again afterwards. That is why a plain `/restart` refuses while one is open and names it.
* A world held by a relay stays connected throughout: the window reattaches when the client is back.
* `--full` is accepted for the other clients' sake: this client carries no saved state over a restart, so every `/restart`
  already starts from scratch. No file of yours is deleted or changed. `/restart --full -f` restarts with a game open.
* Unlike wpmu's `/restart`, this is a real restart of the program: the window closes and opens again.
* `/reboot` takes the same words as `/restart` and does the same.

## See also

[[/update]]
<!-- end -->
