---
title: Lists, maps and containers
topics: lists, maps, sets, queues, containers, data structures, json, list_new(), list_push(), list_pop(), list_get(), list_set(), list_len(), list_join(), list_split(), list_sort(), list_find(), map_new(), map_get(), map_set(), map_has(), set_new(), set_add(), set_has(), set_len(), queue_new(), queue_push(), queue_pop(), queue_items(), ring_new(), table_new(), table_put(), table_range(), table_len(), patset_new(), patset_add(), patset_first(), json_encode(), json_decode()
section: Scripting language
order: 205
since: wpmu 0.5.0, waypointmu-client 0.5.0
---
# Lists, maps and containers

Lists, maps, sets, queues, record tables and pattern sets are values, like numbers. TinyFugue does not have them.

## How they work

* Make and keep them with `:=` in an expression: `/test bag := list_new()`. A plain `/set` holds only their JSON text.
* Copying is by value: changing a copy never changes the original.
* A function that **changes** a container takes the variable's **name**: `list_push(bag, "a")`.
* `list_push`, `map_set`, `set_add` and `queue_push` create the variable if needed. The others fail if it is missing.
* A missing key or reading past the end gives an empty string.

## Lists

```
/def lists = \
    /test items := list_new("axe", "rope")%; \
    /test list_push(items, "lamp")%; \
    /test copy := items%; \
    /test list_pop(copy)%; \
    /echo $[list_len(items)] $[list_get(items, -1)]%; \
    /echo $[list_join(copy, ", ")]
/lists
3 lamp
axe, rope
```

Also `list_set`, `list_insert`, `list_del`, `list_find`, `list_concat`, `list_reverse`, `list_slice`, `list_sort`, `list_split`
and `range(a, b)`.

## Maps and loops

```
/def maps = \
    /test hp := map_new("Ann", 90, "Bob", 40)%; \
    /test map_set(hp, "Cid", 70)%; \
    /foreach name,value in hp%; \
        /if (value < 80) /echo %{name} needs healing%; /endif%; \
    /done%; \
    /echo $[map_get(hp, "Dee", "unknown")] $[map_has(hp, "Ann")]
/maps
Bob needs healing
Cid needs healing
unknown 1
```

Keys are text, case matters, and the order you added them is kept.

## Sets, queues and rings

```
/def sets = \
    /test seen := set_new()%; \
    /test set_add(seen, "Ann", "Bob", "Ann")%; \
    /echo $[set_len(seen)] $[set_has(seen, "Bob")]%; \
    /test q := queue_new()%; \
    /test queue_push(q, "north", "east")%; \
    /echo $[queue_pop(q)] then $[queue_pop(q)]%; \
    /test last := ring_new(2)%; \
    /test queue_push(last, 1, 2, 3)%; \
    /echo $[queue_items(last)]
/sets
2 1
north then east
[2,3]
```

A ring keeps only the newest items.

## Record tables and pattern sets

```
/def tables = \
    /test mobs := table_new("name")%; \
    /test table_put(mobs, map_new("name", "rat", "level", 1))%; \
    /test table_put(mobs, map_new("name", "ogre", "level", 9))%; \
    /test strong := table_range(mobs, "level", 5, 99, "num")%; \
    /echo $[table_len(mobs)] $[map_get(list_get(strong, 0), "name")]
/tables
2 ogre
```

A pattern set matches one line against many patterns at once:

```
/def pats = \
    /test p := patset_new()%; \
    /test patset_add(p, "attack", "* hits you*")%; \
    /test patset_add(p, "tell", "* tells you *")%; \
    /echo $[patset_first(p, "Ann tells you hi")]
/pats
tell
```

## JSON

Substituting a container gives its JSON text; `json_decode()` turns JSON back into values.

```
/def json = \
    /test d := json_decode('{"hp": 12, "tags": ["a","b"]}')%; \
    /echo $[map_get(d, "hp")] $[list_len(map_get(d, "tags"))]%; \
    /echo $[json_encode(map_new("x", list_new(1,2)))]
/json
12 2
{"x":[1,2]}
```

## See also

[[/foreach]], [[Variables]], [[Expressions]], [[/async and /await]]
