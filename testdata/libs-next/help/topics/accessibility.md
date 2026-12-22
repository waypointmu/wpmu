---
title: Accessibility mode
topics: /accessibility, accessibility, screen reader, blind
section: Start here
order: 42
only: gui
---
# Accessibility mode

Accessibility mode makes the client easy to use with a screen reader. It gives you one simple layout, reads new game text as it arrives, and lets you read back through earlier text. It is off until you turn it on.

Nothing about it changes how the game itself works.

The WaypointMU Client and the web client have this mode, with the same keys and commands. The terminal client, wpmu, has a screen-reader mode of its own, which works differently.

## Turning it on and off

* Press Alt+Shift+A, anywhere, even with a dialog open. The client says the new state.
<!-- gui -->
* Open Preferences, then Accessibility, and use the check box "Accessibility mode".
<!-- end -->
* Type `/accessibility on` or `/accessibility off` in the input line. `/accessibility toggle` switches it. These commands are never sent to the game.

## The /accessibility command

Type `/accessibility` followed by one word.

* on, off and toggle change the mode.
* status says the mode, the world in front, whether it is connected, and which other worlds have new text.
* keys lists the keys.
* review opens the review pane.
* rules opens the announcement rules.
* activity says how many new lines wait in each world.
* last reads the last few lines again. newest reads the newest line. time says the time.
* stop stops speech that is waiting.
* worlds opens Quick Access to switch world. history opens your command history. prefs opens the Accessibility preferences. quick opens Quick Access.
* manager opens the Accessibility manager (filters, verbosity and sounds). menu opens the menu. reconnect reconnects a world that has disconnected. dismiss dismisses the newest message. link opens the last link in the text. table opens the newest table the game sent.
* raw reads the line you are on exactly as the game sent it, why says why the line was changed, and view switches the review pane between clean text and raw lines.
* log turns the accessibility log on and off (`log on`, `log off`, `log show`, `log save`, `log copy`, `log clear`, `log mark`).

## Keys

Every key is Alt, Shift and a letter pressed together. They avoid the keys your screen reader uses.

* A: turn the mode on or off.
* R: open the review pane.
* I: go to the input line.
* O: go to the game output.
* L: read the newest line.
* P: read the previous line. Press it again to go further back.
* N: read the next line.
* B: read the last few lines again. The number is a preference, 10 by default.
* T: say the time and how long this world has been connected.
* S: say the status.
* Q: stop speech that is waiting.
* W: say how many new lines wait in each world, for example "Trek 12 new lines; Home none".
* U: open the announcement rules.
* G: read the newest room description again, all of it.
* C: switch the review pane between the clean text and the raw lines. E: read the line you are on as the game sent it. Y: say why that line was changed.
* F: open the Accessibility manager.
* K: reconnect this world when it has disconnected.
* V: open Switch world. H: open the menu.
* D: open the newest table the game sent as a real table.
* X: dismiss the newest message.
* J: put a marker in the accessibility log, when the log is on.
* Backspace, in the input line: clear the line. Escape does not clear it in this mode.

## What is spoken

New text from the world in front is read as it arrives, in short batches. If a lot arrives at once, only the first lines of the batch are read, and you hear how many more there are. They are all in the review pane.

Your own commands are not read back, unless you ask for that in Preferences. Lines made only of decoration, such as rules and runs of punctuation, are skipped.

Other worlds say little. By default you hear once that a world has new text, and then nothing more until you visit it. Pages, whispers, your character's name and your own important words are always spoken at once, with the world's name first. Preferences, Accessibility, has the choices.

<!-- gui -->
Triggers can say, mute or play a sound for particular lines. See [[/a11y]].
<!-- end -->

## The review pane

Alt+Shift+R opens a plain list of the last lines of output, 2000 by default. You are placed on the newest line.

* Up and Down: previous and next line.
* Home and End: first and last line.
* Page Up and Page Down: ten lines.
* Ctrl+F: search. Then Enter for the next match and Shift+Enter for the previous one.
* Ctrl+C: copy the selected text, or the line you are on.
* Alt+Shift+T: when the line arrived.
* A letter or number: go to the input line and type it.
* Escape: close the search, then the pane, and return to the input line.

New lines are added at the bottom. Your place never moves by itself.

## The toolbar

In this mode a toolbar comes first on the page. It has one button for each of the commands above, and one that turns the mode off. Left and Right move along it, Home and End jump to the ends, Enter or Space presses a button, and Escape goes to the input line. Tab leaves it.

## What the mode turns off

The mode takes away what only works by sight or needs a programmer:

* The File Manager, the Workbench, and the code editors, including the multi-line editor of the input line.
* Maps, vitals, viewscreens, custom layouts, panels and widgets.
* Scene graphics. Pictures are shown as their description.
* The developer tools row and the hint strip.
* Animation and effects, the clock, and timers.

The menu entries for these stay, marked "(not available in accessibility mode)". Choosing one says so. Turn the mode off in Preferences to use them again.

<!-- gui -->
## When a screen reader is running

At start, the client asks the system whether a screen reader is running. This is only a hint: some screen readers do not report themselves, and on Linux it depends on the desktop's settings. The manual switches always work.

The preference "When a screen reader is detected" has three choices.

* Off: never ask.
* Ask me (once): the default. A dialog asks whether to turn the mode on. The answer is remembered and you are not asked again.
* Turn Accessibility mode on automatically: the mode is on at every start, and the client says so.
<!-- end -->

## Telling the game

Some games adjust their output for a screen reader if they are told that one is in use. The preference "Tell games I use a screen reader" controls that. The game is told only that a screen reader is in use. It is not told which one.

* Automatic: the default. The game is told while Accessibility mode is on.
* Always: the game is told whether the mode is on or not.
* Never: the game is never told.

The choice applies to new connections. A game that supports it is also told when you change the mode during a connection. A game that only reads the terminal type learns at your next connection.

## See also

<!-- gui -->
[[/a11y]], [[Connecting]]
<!-- end -->
