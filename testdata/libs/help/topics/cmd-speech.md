---
title: /speech
topics: /speech
section: Commands
order: 100
---
# /speech

Turns the microphone on or off for speech to text, or shows whether this client can listen.

## Usage

```
/speech [on|off|toggle|cancel|status]
```

## Examples

```
/speech           show whether speech to text works here, and its state
/speech on        start listening (what you say goes to the input bar)
/speech off       stop listening; the last phrase is kept
/speech cancel    stop listening and drop the phrase in progress
```

## Details

* In the WaypointMU Client, `/speech on` does what clicking the microphone button does: it listens until you say `/speech off` or click the button, and each phrase goes where Preferences, Input & editor, Speech says (the input bar, or sent as a command).
* wpmu has no speech to text: there `/speech` says so. A WaypointMU Client built without speech support says so too.
* The first time, you are asked whether WaypointMU may use the microphone. See [[Speech to text]] for privacy, permissions and the script functions.
* It is a WaypointMU command, not part of TinyFugue.

## See also

[[Speech to text]]
