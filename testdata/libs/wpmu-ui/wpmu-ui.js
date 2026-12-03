// SPDX-License-Identifier: GPL-3.0-or-later
// wpmu-ui: the WaypointMU UI API (built from wpmu-ui/src; do not edit).
var __defProp = Object.defineProperty;
var __defNormalProp = (obj, key, value) => key in obj ? __defProp(obj, key, { enumerable: true, configurable: true, writable: true, value }) : obj[key] = value;
var __publicField = (obj, key, value) => __defNormalProp(obj, typeof key !== "symbol" ? key + "" : key, value);

// wpmu-ui/src/index.ts
var raw = wpmu.ui._raw;
var pending = /* @__PURE__ */ new Map();
var scheduled = false;
function queue(tree, ...ps) {
  let l = pending.get(tree);
  if (!l) {
    l = [];
    pending.set(tree, l);
  }
  l.push(...ps);
  if (!scheduled) {
    scheduled = true;
    queueMicrotask(flush);
  }
}
function flush() {
  scheduled = false;
  if (pending.size === 0) return;
  const all = [...pending];
  pending.clear();
  for (const [tree, ps] of all) {
    try {
      raw.wm.patch(tree, ps);
    } catch (e) {
      wpmu.log.error("wpmu-ui: " + String(e));
    }
  }
}
var Computed = class {
  constructor(expr, vars = {}) {
    __publicField(this, "expr", expr);
    __publicField(this, "vars", vars);
  }
};
function computed(expr, vars) {
  return new Computed(expr, vars || {});
}
var Verb = class {
  constructor(template, args = {}) {
    __publicField(this, "template", template);
    __publicField(this, "args", args);
  }
};
function verb(template, args) {
  return new Verb(template, args || {});
}
var data = {
  set(path, v) {
    flush();
    raw.wm.data.set(path, v);
  },
  get(path) {
    return raw.wm.data.get(path);
  }
};
var uiToApi = { click: "press", pick: "pick", select: "select", change: "change", submit: "submit", toggle: "toggle", resize: "resize", key: "key", link: "link" };
var dispatcherId = null;
function dispatcher() {
  if (dispatcherId === null) dispatcherId = raw.callback(onUIEvent);
  return dispatcherId;
}
var catalogue = null;
function eventsOf(widget) {
  if (catalogue === null) catalogue = raw.catalogue();
  return catalogue[widget] || [];
}
var byNode = /* @__PURE__ */ new Map();
var registry = /* @__PURE__ */ new Map();
function onUIEvent(e) {
  const el = byNode.get(e.tree + "|" + e.node) || null;
  let stopped = false;
  const evt = {
    type: uiToApi[e.name] || e.name,
    target: el,
    value: e.value,
    stopPropagation() {
      stopped = true;
    }
  };
  if (evt.type === "pick") evt.contact = e.value;
  if (evt.type === "select") evt.item = e.value;
  let cur = el;
  while (cur && !stopped) {
    cur._emit(evt);
    cur = cur.parent;
  }
  if (!stopped) wm._emit(evt);
}
function len(v) {
  if (v === void 0 || v === null) return void 0;
  return typeof v === "number" ? `${v}c` : String(v);
}
var seq = 0;
var Element = class {
  constructor(kind, widget, props = {}, map = {}) {
    __publicField(this, "id");
    __publicField(this, "kind");
    __publicField(this, "widget");
    __publicField(this, "parent", null);
    __publicField(this, "_tree", null);
    __publicField(this, "_props", {});
    __publicField(this, "_layout", {});
    __publicField(this, "_bind", {});
    __publicField(this, "_scope", {});
    __publicField(this, "_on", {});
    __publicField(this, "_handlers", /* @__PURE__ */ new Map());
    __publicField(this, "_map");
    this.kind = kind;
    this.widget = widget;
    this._map = map;
    this.id = props.id !== void 0 ? String(props.id) : `_${kind}${++seq}`;
    registry.set(this.id, this);
    for (const k of Object.keys(props)) {
      if (k !== "id") this._apply(k, props[k]);
    }
  }
  // --- property plumbing ---
  /** Maps an API property to node changes; returns patches when mounted. */
  _apply(k, v) {
    const ps = [];
    const id = this.id;
    const setProp = (prop, value) => {
      if (value instanceof Computed) return bindProp(prop, value);
      if (value === void 0) delete this._props[prop];
      else this._props[prop] = value;
      ps.push({ op: "set_prop", node: id, prop, value: value === void 0 ? null : value });
    };
    const bindProp = (prop, src) => {
      let path;
      if (src instanceof Computed) {
        path = "=" + src.expr;
        if (Object.keys(src.vars).length) {
          Object.assign(this._scope, src.vars);
          this._props.scope = { ...this._scope };
          ps.push({ op: "set_prop", node: id, prop: "scope", value: this._props.scope });
        }
      } else {
        path = src;
      }
      this._bind[prop] = path;
      ps.push({ op: "bind", node: id, prop, value: path });
    };
    const setLayout = () => ps.push({ op: "set_layout", node: id, layout: { ...this._layout } });
    switch (k) {
      case "visible":
        this._layout.hidden = !v;
        setLayout();
        break;
      case "layout":
        for (const lk of Object.keys(v || {})) this._apply(lk, v[lk]).forEach((p) => ps.push(p));
        break;
      case "size":
        if (v?.w !== void 0) this._layout.w = len(v.w);
        if (v?.h !== void 0) this._layout.h = len(v.h);
        setLayout();
        break;
      case "min":
        if (v?.w !== void 0) this._layout.min_w = len(v.w);
        if (v?.h !== void 0) this._layout.min_h = len(v.h);
        setLayout();
        break;
      case "max":
        if (v?.w !== void 0) this._layout.max_w = len(v.w);
        if (v?.h !== void 0) this._layout.max_h = len(v.h);
        setLayout();
        break;
      case "grow":
        this._layout.weight = Number(v);
        setLayout();
        break;
      case "gap":
      case "pad":
        this._layout[k] = len(v);
        setLayout();
        break;
      case "overflow":
      case "collapse":
      case "order":
        this._layout[k] = v;
        setLayout();
        break;
      case "tooltip":
        setProp("tip", v);
        break;
      case "style": {
        const style = {};
        for (const sk of Object.keys(v || {})) {
          const sv = v[sk];
          if (sv instanceof Computed || typeof sv === "string" && /^(gmcp|data|var|cmcp):/.test(sv)) {
            bindProp(sk === "fill" || sk === "color" ? sk : "style_" + sk, sv);
          } else {
            style[sk] = sv;
          }
        }
        setProp("style", style);
        break;
      }
      case "variants": {
        const out = {};
        for (const vk of Object.keys(v || {})) {
          const o = {};
          for (const pk of Object.keys(v[vk] || {})) o[this._map[pk] || pk] = v[vk][pk];
          out[vk] = o;
        }
        setProp("variants", out);
        break;
      }
      case "verb":
        if (v instanceof Verb) this._setVerb(v);
        else setProp("verb", v);
        break;
      default:
        setProp(this._map[k] || k, v);
    }
    return ps;
  }
  _setVerb(v) {
    const ev = this.widget === "list" || this.widget === "tree" || this.widget === "table" ? "select" : "click";
    const args = {};
    for (const k of Object.keys(v.args)) args[k] = v.args[k];
    this._on[ev] = { command: v.template, args };
    if (this._tree) this._replace();
  }
  /** Replaces this node (after a change to its actions). */
  _replace() {
    if (this._tree) queue(this._tree, { op: "replace", node: this.id, sub: this._node() });
  }
  _get(k) {
    if (k === "visible") return !this._layout.hidden;
    if (k === "tooltip") return this._props.tip;
    return this._props[this._map[k] || k];
  }
  _set(k, v) {
    const ps = this._apply(k, v);
    if (this._tree && ps.length) queue(this._tree, ...ps);
  }
  /** Sets several properties in one patch. */
  set(props) {
    for (const k of Object.keys(props)) this._set(k, props[k]);
    return this;
  }
  /** Binds a property to live data ("gmcp:Char.Vitals.hp", "data:ops.target", "var:x", "cmcp:...")
   * or a computed value; it is evaluated natively whenever the data changes. */
  bind(prop, source) {
    const uiProp = prop === "items" ? this._map.items || "rows" : this._map[prop] || prop;
    let path;
    const ps = [];
    if (source instanceof Computed) {
      path = "=" + source.expr;
      if (Object.keys(source.vars).length) {
        Object.assign(this._scope, source.vars);
        this._props.scope = { ...this._scope };
        ps.push({ op: "set_prop", node: this.id, prop: "scope", value: this._props.scope });
      }
    } else {
      path = source;
    }
    this._bind[uiProp] = path;
    ps.push({ op: "bind", node: this.id, prop: uiProp, value: path });
    if (this._tree) queue(this._tree, ...ps);
    return this;
  }
  unbind(prop) {
    const uiProp = this._map[prop] || prop;
    delete this._bind[uiProp];
    if (this._tree) queue(this._tree, { op: "bind", node: this.id, prop: uiProp, value: "" });
    return this;
  }
  /** Listens to an event (chainable); events bubble from the element through its containers to the
   * window and the WindowManager. off(ev, fn) removes the listener. */
  on(ev, fn) {
    let l = this._handlers.get(ev);
    if (!l) {
      l = [];
      this._handlers.set(ev, l);
    }
    l.push(fn);
    return this;
  }
  off(ev, fn) {
    const l = this._handlers.get(ev);
    const i = l ? l.indexOf(fn) : -1;
    if (i >= 0) l.splice(i, 1);
    return this;
  }
  _emit(e) {
    for (const fn of this._handlers.get(e.type) || []) fn(e);
  }
  /** Per-display adaptations: { tui: {...}, reader: {...}, narrow: {...}, gui: {...} }, chosen by the engine. */
  variants(v) {
    this._set("variants", v);
    return this;
  }
  /** A transition the renderer runs (no JavaScript per frame). */
  animate(prop, to, ms, ease = "ease") {
    const anim = { ...this._props.anim || {} };
    anim[this._map[prop] || prop] = { to, ms, ease };
    this._set("anim", anim);
    return this;
  }
  /** Unmounts and frees the element. */
  dispose() {
    if (this.parent) this.parent.remove(this);
    this._unmount();
    registry.delete(this.id);
  }
  _node() {
    const on = {};
    for (const ev of eventsOf(this.widget)) on[ev] = { callback: dispatcher() };
    for (const ev of Object.keys(this._on)) on[ev] = { ...on[ev] || {}, ...this._on[ev] };
    const n = { id: this.id, widget: this.widget, props: { ...this._props }, on };
    if (Object.keys(this._bind).length) n.bind = { ...this._bind };
    if (Object.keys(this._layout).length) n.layout = { ...this._layout };
    return n;
  }
  _mount(tree) {
    this._tree = tree;
    byNode.set(tree + "|" + this.id, this);
  }
  _unmount() {
    if (this._tree) byNode.delete(this._tree + "|" + this.id);
    this._tree = null;
  }
};
function accessors(cls, names) {
  for (const n of names) {
    Object.defineProperty(cls.prototype, n, {
      get() {
        return this._get(n);
      },
      set(v) {
        this._set(n, v);
      },
      configurable: true
    });
  }
}
accessors(Element, ["visible", "enabled", "label", "role", "tooltip", "style"]);
function toElement(c) {
  if (!c) return null;
  if (typeof c === "string") return Label({ text: c });
  return c;
}
var Container = class _Container extends Element {
  constructor() {
    super(...arguments);
    __publicField(this, "children", []);
  }
  add(...cs) {
    for (const c of cs) this.insert(-1, c);
    return this;
  }
  insert(i, c) {
    const el = toElement(c);
    if (!el) return this;
    el.parent = this;
    if (i < 0 || i >= this.children.length) this.children.push(el);
    else this.children.splice(i, 0, el);
    if (this._tree) {
      queue(this._tree, { op: "insert", node: this.id, sub: el._node(), index: i });
      el._mount(this._tree);
    }
    return this;
  }
  remove(c) {
    const i = this.children.indexOf(c);
    if (i < 0) return this;
    this.children.splice(i, 1);
    c.parent = null;
    if (this._tree) queue(this._tree, { op: "remove", node: c.id });
    c._unmount();
    return this;
  }
  clear() {
    for (const c of [...this.children]) this.remove(c);
    return this;
  }
  _node() {
    const n = super._node();
    n.children = this.children.map((c) => c._node());
    return n;
  }
  _mount(tree) {
    super._mount(tree);
    for (const c of this.children) c._mount(tree);
  }
  _unmount() {
    for (const c of this.children) c._unmount();
    super._unmount();
  }
  /** Finds an element of this package by id, below this container. */
  find(id) {
    for (const c of this.children) {
      if (c.id === id) return c;
      if (c instanceof _Container) {
        const f = c.find(id);
        if (f) return f;
      }
    }
    return void 0;
  }
};
function Stack(props = {}, ...c) {
  const { dir, ...rest } = props;
  const s = new Container("stack", "stack", rest);
  s._apply("layout", {});
  s._layout.dir = dir === "row" ? "row" : "col";
  return s.add(...c);
}
function Grid(props = {}, ...c) {
  const { cols, ...rest } = props;
  const g = new Container("grid", "grid", rest);
  const n = typeof cols === "number" ? cols : String(cols || "").trim().split(/\s+/).filter(Boolean).length || 2;
  g._layout.dir = "grid";
  g._layout.cols = n;
  return g.add(...c);
}
function Split(props, a, b) {
  const s = new Container("split", "split", { ...props, dir: props.dir === "column" ? "col" : props.dir || "row" });
  return s.add(a, b);
}
function Tabs(props = {}, ...pages) {
  return new Container("tabs", "tabs", props).add(...pages);
}
function Frame(props = {}, ...c) {
  const f = new Container("frame", "frame", props);
  f.on("select", (e) => {
    if (typeof e.value === "string") wm.show(e.value);
  });
  return f.add(...c);
}
var ConsoleElement = class extends Element {
  constructor() {
    super(...arguments);
    __publicField(this, "_lines", []);
  }
  /** Appends a line (spans and links are kept by the renderer). */
  append(line) {
    this._lines.push(String(line));
    const max = Number(this._props.max || 1e3);
    if (this._lines.length > max) this._lines = this._lines.slice(-max);
    this._set("lines", [...this._lines]);
    return this;
  }
  clear() {
    this._lines = [];
    this._set("lines", []);
    return this;
  }
};
function Console(p = {}) {
  return new ConsoleElement("console", "console", p, { scrollback: "max" });
}
function Label(p = {}) {
  return new Element("label", "label", p);
}
function Gauge(p = {}) {
  const { vertical, ...rest } = p;
  const g = new Element("gauge", "gauge", { value: 0, ...rest });
  if (vertical) g._apply("orient", "v");
  return g;
}
function Button(p = {}) {
  const { role, ...rest } = p;
  const b = new Element("button", "button", rest);
  if (role) b._apply("style", { ...rest.style || {}, fill: role });
  return b;
}
function Input(p = {}) {
  return new Element("input", "input", p);
}
function rows(items, item) {
  if (!Array.isArray(items)) return items;
  return items.map((it) => typeof item === "function" ? { text: String(item(it)), value: it } : it);
}
function List(p = {}) {
  const { items, item, verbFor, title, ...rest } = p;
  const l = new Element("list", "list", { rows: rows(items || [], item), ...rest }, { items: "rows" });
  if (typeof item === "string") l._apply("columns", [item]);
  if (title) l._apply("label", title);
  if (typeof verbFor === "function") throw new Error("List verbFor is a template like 'look {id}': it runs natively, not as JavaScript");
  if (verbFor) l._setVerb(new Verb(String(verbFor)));
  return l;
}
function Tree(p = {}) {
  const { items, item, ...rest } = p;
  return new Element("tree", "tree", { nodes: rows(items || [], item), ...rest }, { items: "nodes" });
}
function Table(p = {}) {
  const { items, ...rest } = p;
  return new Element("table", "table", { rows: items || [], ...rest }, { items: "rows" });
}
function Map_(p = {}) {
  return new Element("map", "map", p);
}
function Radar(p = {}) {
  return new Element("radar", "radar", p);
}
function Image(p) {
  if (!p || !p.alt) throw new Error("Image needs alt text");
  return new Element("image", "image", p);
}
function Scene(p) {
  return new Element("scene", "scene", { alt: "", ...p });
}
function Editor(p = {}) {
  return new Element("editor", "editor", p, { language: "lang" });
}
function Menubar(menus) {
  return new Element("menubar", "menubar", { menus });
}
function Statusbar(segments) {
  return new Element("statusbar", "statusbar", { segments });
}
function Elbow(p = {}) {
  return new Element("elbow", "elbow", p);
}
function Band(p = {}) {
  return new Element("band", "band", p);
}
accessors(Element, ["text", "value", "max", "items", "fill", "color", "placeholder", "contacts", "lines", "src", "alt"]);
function specOf(o) {
  const size = (s) => s ? { w: len(s.w), h: len(s.h) } : void 0;
  const spec = { ...o, size: size(o.size), min: size(o.min), max: size(o.max) };
  if (o.at) spec.at = { x: len(o.at.x), y: len(o.at.y) };
  if (o.variants) {
    spec.variants = {};
    for (const k of Object.keys(o.variants)) spec.variants[k] = specOf(o.variants[k]);
  }
  return spec;
}
var Window = class extends Container {
  constructor(opts, existing) {
    super("window", "stack", { id: "root" });
    __publicField(this, "windowId");
    __publicField(this, "_opts");
    registry.delete("root");
    this._layout.dir = "col";
    this._opts = { ...opts };
    this.windowId = existing ? existing.id : opts.id || "";
    if (existing) this._mount(existing.tree);
  }
  _open() {
    flush();
    const r = raw.wm.window(specOf(this._opts), this._node());
    this.windowId = r.id;
    this._mount(r.tree);
    windows.set(this.windowId, this);
    return this;
  }
  _info() {
    return raw.wm.info().windows.find((w) => w.id === this.windowId) || {};
  }
  get title() {
    return this._info().title;
  }
  set title(t) {
    raw.wm.op(this.windowId, "title", t);
  }
  get surface() {
    return this._info().surface;
  }
  set surface(s) {
    raw.wm.op(this.windowId, "surface", s);
  }
  get z() {
    return this._info().z;
  }
  minimise() {
    raw.wm.op(this.windowId, "minimise");
  }
  restore() {
    raw.wm.op(this.windowId, "restore");
  }
  maximise() {
    raw.wm.op(this.windowId, "maximise");
  }
  raise() {
    raw.wm.op(this.windowId, "raise");
  }
  focus(head) {
    raw.wm.focus(this.windowId, head || "");
  }
  dockTo(edge) {
    raw.wm.op(this.windowId, "dock", edge);
  }
  float(at) {
    raw.wm.op(this.windowId, "float", at ? { x: len(at.x), y: len(at.y) } : null);
  }
  tabWith(other) {
    raw.wm.op(this.windowId, "tab", other.windowId);
  }
  close() {
    flush();
    raw.wm.op(this.windowId, "close");
  }
  /** Window variants change its surface, dock or size per display. */
  variants(v) {
    this._opts.variants = v;
    raw.wm.op(this.windowId, "spec", specOf(this._opts));
    return this;
  }
  _closed() {
    windows.delete(this.windowId);
    this._unmount();
    this._emit({ type: "close", target: this, value: null, stopPropagation() {
    } });
  }
};
var windows = /* @__PURE__ */ new Map();
var Screen = class {
  constructor(name) {
    __publicField(this, "name", name);
    __publicField(this, "_frame", null);
  }
  get frame() {
    return this._frame;
  }
  set frame(f) {
    flush();
    if (this._frame) this._frame._unmount();
    this._frame = f;
    const tree = raw.wm.frame(this.name, f ? f._node() : null);
    if (f && tree) {
      f._mount(tree);
      f._set("current", wm.current.name);
    }
  }
  /** Sets the tiling root: windows in a row or a column (the console may be one of them). */
  tile(dir, ...ws) {
    flush();
    raw.wm.tile(this.name, dir === "row" ? "row" : "column", ws.map((w) => w.windowId));
    return this;
  }
  get windows() {
    return raw.wm.info().windows.filter((w) => w.screen === this.name && windows.has(w.id)).map((w) => windows.get(w.id));
  }
  dispose() {
    this.frame = null;
  }
};
var Theme = class _Theme {
  constructor(name) {
    __publicField(this, "name", name);
  }
  _get() {
    return raw.wm.theme.get(this.name);
  }
  get roles() {
    return this._get().roles;
  }
  get fonts() {
    return this._get().fonts;
  }
  get shapes() {
    return this._get().shapes;
  }
  get sounds() {
    return this._get().sounds;
  }
  get states() {
    return this._get().states;
  }
  /** The world's theme state; setting it swaps the palette everywhere at once (red alert). */
  get state() {
    return raw.wm.theme.get().state;
  }
  set state(s) {
    flush();
    raw.wm.theme.state(s);
  }
  /** A new theme with parts of this one replaced. */
  extend(over) {
    const name = over.name || this.name + "-" + ++seq;
    return new _Theme(raw.wm.theme.extend(this.name, name, over));
  }
};
var themes = {
  lcars: new Theme("lcars"),
  plain: new Theme("plain"),
  register(t) {
    return new Theme(raw.wm.theme.register(t));
  }
};
var screens = /* @__PURE__ */ new Map();
var WindowManager = class {
  constructor() {
    __publicField(this, "_handlers", /* @__PURE__ */ new Map());
    __publicField(this, "_subscribed", false);
    __publicField(this, "_console", null);
  }
  /** The game text: always present, never removable. */
  get console() {
    if (!this._console) {
      const c = raw.wm.info().console;
      this._console = new Window({ id: c.id }, c);
      windows.set(c.id, this._console);
    }
    return this._console;
  }
  get theme() {
    return new Theme(raw.wm.theme.get().current);
  }
  setTheme(t) {
    flush();
    raw.wm.theme.set(typeof t === "string" ? t : t.name);
  }
  /** Creates or returns a screen; build runs once, when it is created. */
  screen(name, build) {
    let s = screens.get(name);
    if (!s) {
      raw.wm.screen(name);
      s = new Screen(name);
      screens.set(name, s);
      if (build) build(s);
    }
    return s;
  }
  /** Switches the visible screen (for one display, or all). */
  show(s, head) {
    flush();
    const name = typeof s === "string" ? s : s.name;
    raw.wm.show(name, head || "");
    for (const sc of screens.values()) if (sc.frame) sc.frame._set("current", name);
  }
  get current() {
    const name = raw.wm.info().current;
    return screens.get(name) || new Screen(name);
  }
  /** Opens a window on the current screen. */
  window(opts, ...children) {
    const w = new Window(opts);
    w.add(...children);
    return w._open();
  }
  /** Finds an element or window of this package by id. */
  find(id) {
    if (id === "console") return this.console;
    return windows.get(id) || registry.get(id);
  }
  get heads() {
    return raw.wm.info().heads || [];
  }
  /** WM events (screen, focus, theme, head) and element events that bubbled up. */
  on(ev, fn) {
    this._subscribe();
    let l = this._handlers.get(ev);
    if (!l) {
      l = [];
      this._handlers.set(ev, l);
    }
    l.push(fn);
    return () => {
      const i = l.indexOf(fn);
      if (i >= 0) l.splice(i, 1);
    };
  }
  _subscribe() {
    if (this._subscribed) return;
    this._subscribed = true;
    raw.wm.on((e) => this._wmEvent(e));
  }
  _wmEvent(e) {
    if (e.kind === "window" && e.detail === "close") {
      const w = windows.get(e.window);
      if (w) w._closed();
    }
    this._emit({ type: e.kind, target: null, value: e, head: e.head, stopPropagation() {
    } });
  }
  _emit(e) {
    for (const fn of this._handlers.get(e.type) || []) fn(e);
  }
  /** Runs fn and sends its changes as one batch now (every handler already is one). */
  batch(fn) {
    fn();
    flush();
  }
};
var wm = new WindowManager();
wm._subscribe();
var Workspace = class {
  constructor(tree) {
    __publicField(this, "tree", tree);
    __publicField(this, "_handlers", /* @__PURE__ */ new Map());
    __publicField(this, "elements", []);
  }
  on(ev, fn) {
    let l = this._handlers.get(ev);
    if (!l) {
      l = [];
      this._handlers.set(ev, l);
    }
    l.push(fn);
    return () => {
      const i = l.indexOf(fn);
      if (i >= 0) l.splice(i, 1);
    };
  }
  _event(e) {
    const type = e.name.replace(/^workspace\./, "");
    const evt = { type, value: e.value, command: type === "command" ? e.value : void 0 };
    for (const fn of this._handlers.get(type) || []) fn(evt);
  }
  find(id) {
    return registry.get(id);
  }
  status(id, text) {
    raw.workspace.call(this.tree, "status", id, text);
  }
  set title(t) {
    raw.workspace.call(this.tree, "title", t);
  }
  enable(command, on) {
    raw.workspace.call(this.tree, "enable", command, on);
  }
  focus(pane) {
    raw.workspace.call(this.tree, "focus", pane);
  }
  close() {
    raw.workspace.call(this.tree, "close");
  }
  prompt(label, def = "") {
    flush();
    return new Promise((resolve) => raw.workspace.call(this.tree, "prompt", label, def, (v, ok) => resolve(ok ? v : null)));
  }
  confirm(text) {
    flush();
    return new Promise((resolve) => raw.workspace.call(this.tree, "confirm", text, (ok) => resolve(ok)));
  }
};
function paneOf(p, els) {
  if (p.element) {
    els.push(p.element);
    return { id: p.id, node: p.element._node() };
  }
  return {
    id: p.id || "",
    dir: p.dir === "column" ? "col" : p.dir || "row",
    sizes: (p.children || []).map((c) => len(c.size) || "1fr"),
    children: (p.children || []).map((c) => paneOf(c, els))
  };
}
function workspace(spec) {
  flush();
  const els = [];
  const keymap = {};
  const menus = (spec.menus || []).map((m) => ({
    label: m.label,
    items: (m.items || []).map((it) => {
      if (it.key && it.command) keymap[it.key] = it.command;
      return { label: it.label, cmd: it.command || "", key: it.key || "", sep: !!it.sep };
    })
  }));
  let status = [];
  if (spec.status instanceof Element) status = spec.status._props.segments || [];
  else if (Array.isArray(spec.status)) status = spec.status;
  status = status.map((s) => ({ id: s.id || "", text: s.text || "" }));
  let ws = null;
  const tree = raw.workspace.open({ id: spec.id || "", title: spec.title, menus, panes: paneOf(spec.panes, els), status, keymap }, (e) => ws && ws._event(e));
  ws = new Workspace(tree);
  for (const el of els) el._mount(tree);
  return ws;
}
var factories = {
  stack: Stack,
  grid: Grid,
  tabs: Tabs,
  frame: Frame,
  console: Console,
  label: Label,
  gauge: Gauge,
  button: Button,
  input: Input,
  list: List,
  tree: Tree,
  table: Table,
  map: Map_,
  radar: Radar,
  image: Image,
  scene: Scene,
  editor: Editor,
  elbow: Elbow,
  band: Band
};
function from(spec) {
  const kids = (spec.children || []).map((c) => from(c));
  if (spec.window) return wm.window(spec.window, ...kids);
  const kind = Object.keys(spec).find((k) => factories[k]);
  if (!kind) throw new Error("wpmu.ui.from: unknown element " + JSON.stringify(Object.keys(spec)));
  const el = factories[kind](spec[kind] || {}, ...kids);
  for (const prop of Object.keys(spec.bind || {})) el.bind(prop, spec.bind[prop]);
  return el;
}
var api = {
  wm,
  Stack,
  Grid,
  Split,
  Tabs,
  Frame,
  Console,
  Label,
  Gauge,
  Button,
  Input,
  List,
  Tree,
  Table,
  Map: Map_,
  Radar,
  Image,
  Scene,
  Editor,
  Menubar,
  Statusbar,
  Elbow,
  Band,
  computed,
  verb,
  data,
  themes,
  workspace,
  from,
  flush,
  Element,
  Container,
  Window,
  Screen,
  Theme,
  WindowManager
};
Object.assign(wpmu.ui, api);
export {
  Band,
  Button,
  Computed,
  Console,
  ConsoleElement,
  Container,
  Editor,
  Elbow,
  Element,
  Frame,
  Gauge,
  Grid,
  Image,
  Input,
  Label,
  List,
  Map_,
  Menubar,
  Radar,
  Scene,
  Screen,
  Split,
  Stack,
  Statusbar,
  Table,
  Tabs,
  Theme,
  Tree,
  Verb,
  Window,
  WindowManager,
  Workspace,
  computed,
  data,
  flush,
  from,
  themes,
  verb,
  wm,
  workspace
};
