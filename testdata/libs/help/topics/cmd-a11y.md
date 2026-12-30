---
title: /a11y
topics: /a11y
section: Commands
order: 100
only: gui
---
# /a11y

Tells a screen reader what to say, play or keep quiet for a line of game text. You use it in triggers and hooks. It is an extension of the WaypointMU Client, not part of TinyFugue.

It only has an effect while [[Accessibility mode|accessibility]] is on. With the mode off, the commands are accepted and do nothing.

## Usage

```
/a11y say [-i] [-a] <text>   speak <text> for this line
/a11y sound [<name>]         play the accessibility sound
/a11y category <name>        tag the line (page, combat, ...)
/a11y mute                   do not speak this line
/a11y unmute                 undo a mute set by an earlier trigger
/a11y off                    stop all of the above
/a11y on                     start them again
/a11y list [-j]              show the announcement rules
/a11y save                   keep the announcement rules
/a11y load                   read the saved rules again
```

## What each command does

* **say** speaks your text for the line. Without `-a`, your text takes the place of the line when it is read out. With `-a` the line is read as well, after your text. With `-i` the say is important: it is spoken at once, it is not batched with other new text, and it is spoken even when the line arrives in a world that is not in front (the world's name comes first). The two options can be combined: `-ia`. A say is at most 500 characters.
* **sound** plays the accessibility sound. The name is optional. Today there is one sound, so any name plays it; it plays at the cue volume set in Preferences, Accessibility, and it stays silent while the client's sound is muted.
* **category** tags the line with a one-word name such as `page`, `channel`, `combat` or `system`, or a word of your own. The tag is kept with the line. It does not change what is spoken yet.
* **mute** keeps the line out of the speech. The line still appears on screen, goes to your log, is in the review pane, and still matches your other triggers.
* **unmute** takes back a mute that an earlier trigger set on the same line.
* **off** and **on** switch all of these commands off and on. While they are off, say, sound, category, mute and unmute do nothing. list, save, load, on and off still work.
* **list** shows the announcement rules, which are the macros named `a11y_` followed by a number. With `-j` the rules go to the window instead, which uses them for its rule list.
* **save** and **load** keep and restore those rules. See "How rules are kept" below.

## Inside a trigger, and outside one

Inside a trigger, the commands mark the line that is being handled. Several commands on one line add up, in the order the triggers ran:

* Says are joined, with a space between them.
* Important and `-a` are on if any of the says asked for them.
* The last category wins, and the last sound wins.
* Mute follows the last mute or unmute.

Outside a line, in a hook such as CONNECT or DISCONNECT, in a macro, or typed at the prompt, say and sound are announced at once. Mute, unmute and category mean nothing there.

A line that a trigger gags is not shown, but its say and its sound are still announced.

## Limits

To keep a flood of lines from burying you in speech, the window limits itself.

* At most 5 important says are spoken in any 3 seconds. The rest are not lost: the lines are in the review pane.
* At most one sound plays in any 300 milliseconds.

## Things in TinyFugue that catch people out

* `%{P1}`, `%{P2}` and so on are set only by a trigger made with `-mregexp`. A glob trigger gives you no `%{P1}`.
* `%*` is the whole line.
* TinyFugue runs only the best matching trigger for a line, unless the trigger has `-F` (fall through). Put `-F` on every announcement trigger. Without it, an announcement can hide your other triggers, and your other triggers can hide it.
* Separate several commands in one body with ` %; `.
* `(?i)` at the start of a regular expression ignores case.

## Examples

Announce a page, with the sender's name, as soon as it arrives:

```
/def -F -mregexp -t'^(.+?) pages: ' = /a11y say -i Page from %{P1}
```

Keep a noisy channel on screen but out of the speech:

```
/def -F -mregexp -t'^<Public>' = /a11y mute
```

Play a sound when your name is mentioned, and say the line:

```
/def -F -mregexp -t'(?i)rowan' = /a11y sound %; /a11y say %*
```

Say when the connection is lost:

```
/def -F -hDISCONNECT = /a11y say -i Connection lost
```

Say a short summary of a long combat line:

```
/def -F -mregexp -t'hits you for (\d+)' = /a11y say -i Hit %{P1}
```

Switch all of them off for a while, and on again:

```
/a11y off
/a11y on
```

## How rules are kept

A rule is an ordinary macro. Its name starts with `a11y_`, so `/list -mglob a11y_*` shows them all, and you can edit them like any macro.

`/a11y save` writes only the `a11y_` macros to the file `a11y-rules.tf` in the client's data folder. The client reads that file when it starts. `/a11y load` reads it again at any time. Macros that you wrote by hand are kept the next time you save.

If you use the rule builder, you do not need to type any of this. In Accessibility mode, the toolbar button "Announcement rules" (Alt+Shift+U, or `/accessibility rules`) opens a dialog that asks what you want announced, writes the trigger for you, and saves it.

## Compatibility

`/a11y` is an addition of the WaypointMU Client. TinyFugue has no such command. The triggers, patterns and options around it behave as in TinyFugue.

## See also

[[Accessibility mode|accessibility]], [[/def]], [[/hook]], [[/list]], [[/trigger]]
