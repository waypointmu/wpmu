---
title: Speech to text
topics: speech, speech to text, voice, voice commands, microphone, dictation, wpmu.speech, stt
section: Reference
order: 46
---
# Speech to text

Say a command instead of typing it. The WaypointMU Client listens to your microphone, turns what you say into text on your own computer, and puts it in the input bar or sends it to the game. Scripts can use it too, through `wpmu.speech` in Lua and Mudlet's `stt` functions.

## Where it works

| | |
|---|---|
| WaypointMU Client on macOS 13 or later | yes, with the language's on-device speech model (see below) |
| WaypointMU Client on Windows and Linux | not yet |
| wpmu (the terminal client) | no: speech to text is only in the WaypointMU Client |

Builds made without speech support say "speech to text is not available in this build" and show no microphone button.

## Your voice stays on your computer

* The microphone is off until you turn it on. Nothing listens in the background.
* Recognition runs on your computer. WaypointMU never sends your voice anywhere, and refuses to use a language that only has a server-side recogniser.
* The first time, WaypointMU asks you once whether it may use the microphone, and macOS asks for the microphone and for speech recognition. You can change your mind in Preferences, or in System Settings, Privacy & Security.
* While the microphone is open you can always see it: the microphone button is red, the input bar says "Listening", the tab of the world that is listening has a microphone mark, and the window title ends in "(listening)".

## Talking in the WaypointMU Client

* **Click** the microphone button in the input bar to start listening; click it again to stop. Each phrase is finished when you pause.
* **Hold** the button, or hold **F8**, to talk only while it is held (push to talk). Let go and the phrase is finished.
* What you say appears greyed in the input bar while you speak. Then it either stays in the input bar for you to check and press Enter (the default), or is sent straight away as a command. Choose in Preferences, Input & editor, Speech, where you can also change the key and the language.
* A key bound by your TinyFugue macros or a Mudlet package keeps working: the talk key is skipped when one of those claims it.

On a Mac, recognition needs the language's on-device model. If WaypointMU says it is missing, turn on Dictation and download the language in System Settings, Keyboard.

## Scripts

Lua scripts use `wpmu.speech`:

```
wpmu.on("speech.result", function(e)
  wpmu.echo("You said: " .. e.text)
end)
wpmu.speech.vocabulary({"north", "south", "open door"})
wpmu.speech.start{done = function(ok, err)
  if not ok then wpmu.echo(err) end
end}
```

| Function | Does |
|---|---|
| `wpmu.speech.available()` | true when this client can listen, or false and the reason |
| `wpmu.speech.info()` | the state, the recogniser, its capabilities and settings |
| `wpmu.speech.start{route=, mode=, done=}` | start listening; route "scripts" (only the events, the default), "input" or "send"; mode "continuous" (default) or "ptt" |
| `wpmu.speech.stop()`, `cancel()`, `toggle{}` | stop and keep the last phrase, stop and drop it, or switch |
| `wpmu.speech.listening()` | whether this world is listening |
| `wpmu.speech.vocabulary(words)` | words to expect (exits, verbs, names) |
| `wpmu.speech.sensitivity(s)` | "short", "default" or "long": how long a pause ends a phrase |
| `wpmu.speech.silence(ms)` | stop listening after this much silence (0: never) |

The events are `speech.partial`, `speech.result`, `speech.words`, `speech.state`, `speech.error` and `speech.handover`, each with a table (`text`, `state`, `user`...). `user` is true for a phrase you spoke with the microphone button, so a script can leave those alone.

Mudlet packages use Mudlet's `stt` functions (`stt.start()`, `stt.setVocabulary()`, the `sysSTTResult` event and the rest); they work the same way here. A phrase you speak with the microphone button belongs to the input bar: Mudlet packages are told that the microphone is on, but do not get the text.

## Permission for packages

Only one world listens at a time; a world that starts listening takes the microphone from another, which is told.

Your own scripts may use the microphone. A package you installed must ask first: you see a prompt naming the package, and choose Allow once, Always allow in this world, or Deny. A package the game sent you can never use the microphone. Allowed packages are listed under Security, where you can take the permission back. See [[Security and permissions]].

## See also

[[/speech]], [[Security and permissions]], [[The Lua API]], [[Mudlet compatibility]]
