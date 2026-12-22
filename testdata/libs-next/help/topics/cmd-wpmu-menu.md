---
title: /wpmu_menu
topics: /wpmu_menu
section: Commands
order: 100
only: gui
---
# /wpmu_menu

Adds your own items to the menus of the WaypointMU Client. Put the lines in your startup file (`~/.wpmu/clientrc`): the items last
until the client quits, so the file adds them at every start.

## Usage

```
/wpmu_menu add [-sshortcut] Menu/Item = command
/wpmu_menu del Menu/Item
/wpmu_menu list
```

## Examples

```
/wpmu_menu add Tools/Mudlet Repository... = /mudletrepo
/wpmu_menu add Mine/Who = who
/wpmu_menu add -sCtrl+Shift+W Mine/Where = /where
/wpmu_menu del Mine/Who
```

## Details

* The first part of the path is the menu. `Tools/Mudlet Repository...` goes in **Tools** (so does a path with no menu in it, `Mudlet Repository...`). `Mine/Who` goes in a menu titled Mine; when the client has a menu of that
  title the item is added to it after a separator, otherwise the menu is new, before Window.
* Clicking the item runs the command as a line you typed, in the world in front.
* Adding an item that is already there (the same path) replaces it, so loading the startup file again does not make two.
* A shortcut may not be one the client uses itself or one a TinyFugue `/bind` holds: the item is added without it and a notice
  says why.

## See also

[[/mudletrepo]], [[/wpmu_dialog]], [[How the clients start]]
