-- A hand-written test of compiled art in characters: game lines change the drawing.
function start(api)
  local raw = wpmu.ui._raw
  local state = {states = {}, parts = {}}
  local function frame()
    return raw.mudart.frame("art/ship.mudart", state)
  end
  local fallback = {id = "fb", widget = "label", props = {text = "Hull nominal (fallback widget)"}}
  local win = raw.wm.window({id = "ship", title = "Ship", surface = "float", size = {w = "48c", h = "10c"}, at = {x = "2c", y = "1c"}},
    {id = "c", widget = "canvas", props = {alt = "Ship status", cells = frame().cells}, children = {fallback}})
  local function draw()
    raw.wm.patch(win.tree, {{op = "set_prop", node = "c", prop = "cells", value = frame().cells}})
  end
  api.on("line", function(text)
    if text == "alert" then state.states = {"red_alert"}
    elseif text == "calm" then state.states = {}
    elseif text == "move" then state.parts.probe = {x = 150}
    elseif text == "rename" then state.parts.name = {text = "\27]0;pwned\7\27[2JEVIL\155m", fill = "#ff66ff"}
    elseif text == "turn" then state.parts.needle = {rotate = 90}
    elseif text == "straight" then state.parts.needle = nil
    else return end
    draw()
  end)
end
