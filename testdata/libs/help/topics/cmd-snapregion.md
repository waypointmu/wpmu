---
title: /snapregion
topics: /snapregion, /snapregions
section: Commands
order: 100
only: tui
since: wpmu 0.4.0
---
# /snapregion

Choose which regions of the screen the widgets of the world in front sit in, and how big each is. A region is a place along the left, right, top or bottom edge. Arrangements are kept per world.

## Usage

```
/snapregion                     the regions, and what is in them
/snapregion on NAME...          switch regions on
/snapregion off NAME...         switch them off
/snapregion size NAME PERCENT   its share of the screen (5 to 90)
/snapregion add NAME EDGE [PERCENT]   a region of your own
/snapregion remove NAME         take one of yours away
/snapregion edit                draw and size regions on the screen
/snapregion snap | free         drop into regions, or on any side
/snapregion lock | unlock       nothing moves by the mouse while locked
/snapregion reset               the arrangement as at the start
/snapregion help
```

`EDGE` is `left`, `right`, `top` or `bottom`.

## Details

* Built in: `left`, `right` and `top` are on, `bottom` is off. A region with nothing in it takes no room.
* When a region goes off, its widgets move to the nearest region that is on, and come back when it does.
* A region's name is a place for [[/widget]]: `/widget move map top`.
* You need no mouse for any of it. `/snapregion edit` is also on `^X g`.
* Your own regions are kept in `~/.wpmu/snapregions.json`, which you can edit by hand: `{"regions": [{"name": "party", "edge": "left", "size": 25}]}`.
* It needs a world in front: `connect to a world first: regions are kept per world.`
* An arrangement can be chosen when a world connects, for example in your startup file:

```
/def -hCONNECT -w"mygame" mylayout = \
  /snapregion on bottom%; /widget move chat bottom
```

## Compatibility

Not a TinyFugue command: a WaypointMU addition. `/snapregions` is the same command.

## See also

[[/widget]], [[/paths]]
