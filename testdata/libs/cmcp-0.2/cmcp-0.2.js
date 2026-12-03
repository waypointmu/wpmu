// SPDX-License-Identifier: GPL-3.0-or-later
// cmcp-0.2: the CMCP 0.2 client extension (built from cmcp-0.2/src; do not edit).

// cmcp-0.2/src/layout.ts
var CORE_WIDGETS = /* @__PURE__ */ new Set([
  "textport",
  "label",
  "bar",
  "bar-list",
  "list",
  "table",
  "gauge",
  "graph",
  "button",
  "toggle",
  "slider",
  "helm-controls",
  "radar",
  "schematic",
  "viewscreen",
  "contact-picker",
  "team-assigner",
  "group-picker",
  "sector-map",
  "portrait",
  "log",
  "pad-diagram"
]);
var OPTIONAL_WIDGETS = { scope: 1, joystick: 1 };
function checkPack(p) {
  if ((p.format ?? 1) > 1) return "format " + p.format + " is newer than this client";
  let bad = "";
  const check = (expr, where) => {
    if (bad || typeof expr !== "string") return;
    const e = expr.startsWith("=") ? expr.slice(1) : expr;
    const why = wpmu.ui._raw.cmcpCheck(e);
    if (why) bad = where + ": " + why;
  };
  const walk = (n, path) => {
    if (!n || bad) return;
    for (const [k, v] of Object.entries(n.bind ?? {})) check(v, path + ".bind." + k);
    if (n.show_if) check(n.show_if, path + ".show_if");
    for (const [ev, a] of Object.entries(n.on ?? {})) {
      for (const act of Array.isArray(a) ? a : [a]) {
        const args = act.args ?? {};
        for (const [k, v] of Object.entries(args)) {
          for (const x of Array.isArray(v) ? v : [v]) if (typeof x === "string" && x.startsWith("=")) check(x, `${path}.on.${ev}.${k}`);
        }
        const to = act.to;
        if (typeof to === "string" && to.startsWith("=")) check(to, `${path}.on.${ev}.to`);
      }
    }
    (n.children ?? []).forEach((c, i) => walk(c, `${path}.${i}`));
  };
  for (const [name, s] of Object.entries(p.screens ?? {})) walk(screenRoot(s), name);
  return bad;
}
function screenRoot(s) {
  if (s.root) return s.root;
  if (typeof s.widget === "string") return s;
  return void 0;
}
var units = (n) => typeof n === "number" ? `${n}px` : void 0;
function layoutOf(l, parentDir) {
  if (!l) return {};
  const out = {};
  if (l.dir) out.dir = l.dir === "column" ? "col" : l.dir;
  if (l.gap !== void 0) out.gap = units(l.gap);
  if (l.pad !== void 0) out.pad = units(l.pad);
  if (l.weight) out.weight = l.weight;
  if (l.size !== void 0) out[parentDir === "row" ? "w" : "h"] = units(l.size);
  if (l.cols) out.cols = l.cols;
  if (l.hidden) out.hidden = true;
  if (typeof l.order === "number") out.order = l.order;
  if (l.cell) out.tui = layoutOf(l.cell, parentDir);
  if (l.gpu) out.gui = layoutOf(l.gpu, parentDir);
  return out;
}
var num = (v) => typeof v === "number" ? v : 0;
var int = (v) => typeof v === "number" ? Math.trunc(v) : 0;
var strOf = (v) => typeof v === "string" ? v : "";
function classLayout(l, cls) {
  const b = l ?? {};
  const out = {
    dir: strOf(b.dir),
    gap: num(b.gap),
    pad: num(b.pad),
    weight: num(b.weight),
    size: num(b.size),
    has_size: "size" in b,
    cols: int(b.cols),
    rows: int(b.rows),
    col: int(b.col),
    row: int(b.row),
    colspan: int(b.colspan),
    rowspan: int(b.rowspan),
    align: strOf(b.align)
  };
  const h = cls === "cell" ? b.cell : cls === "gpu" ? b.gpu : void 0;
  if (h === null || typeof h !== "object") return { layout: out, order: null, hidden: false };
  if (typeof h.dir === "string") out.dir = h.dir;
  if (typeof h.align === "string") out.align = h.align;
  for (const k of ["gap", "pad", "weight"]) if (typeof h[k] === "number") out[k] = h[k];
  if (typeof h.size === "number") {
    out.size = h.size;
    out.has_size = true;
  }
  for (const k of ["cols", "rows", "col", "row", "colspan", "rowspan"]) if (typeof h[k] === "number") out[k] = Math.trunc(h[k]);
  return { layout: out, order: typeof h.order === "number" ? Math.trunc(h.order) : null, hidden: h.hidden === true };
}
function sortByOrder(kids, orderOf) {
  if (!kids.some((k) => orderOf(k) !== null)) return kids;
  const keyed = kids.map((k, i) => ({ k, i, key: orderOf(k) ?? i }));
  keyed.sort((a, b) => a.key - b.key || a.i - b.i);
  return keyed.map((x) => x.k);
}
function actionKind(a) {
  if ("cmd" in a) return { kind: "cmd", cmd: a.cmd };
  if ("set" in a) return { kind: "set" };
  if ("sound" in a) return { kind: "sound" };
  return { kind: "show" };
}
function translate(root, prefix, dataPrefix, callback, supported, cls = "cell") {
  const actions = /* @__PURE__ */ new Map();
  const meta = {};
  const scope = { $ui: `data:${dataPrefix}.ui`, $ctx: `data:${dataPrefix}.ctx` };
  const pick = (p) => {
    if (supported(p.widget)) return p.widget;
    for (const f of p.fallback ?? []) if (supported(f)) return f;
    return "";
  };
  const seen = /* @__PURE__ */ new Set();
  const conv = (p, path, parentDir) => {
    let id = prefix + (p.id || "n" + path);
    if (seen.has(id)) id = prefix + (p.id || "n") + "~" + path;
    seen.add(id);
    const cl = classLayout(p.layout, cls);
    const w = pick(p);
    const dir = (p.layout?.dir === "column" ? "col" : p.layout?.dir) || "col";
    const kids = (p.children ?? []).map((c, i) => ({ c, path: path + "." + i, order: classLayout(c.layout, cls).order }));
    const children = sortByOrder(kids, (k) => k.order).map((k) => conv(k.c, k.path, dir));
    const node = { id, widget: w === "textport" ? "textport" : "cmcp." + (w || "none") };
    if (w !== "textport") node.props = { ...p.props ?? {} };
    const lay = layoutOf(p.layout, parentDir);
    if (Object.keys(lay).length) node.layout = lay;
    const bind = {};
    if (w !== "textport") for (const [k, v] of Object.entries(p.bind ?? {})) bind[k] = "=cmcp:" + v;
    if (p.show_if) bind.show_if = "=cmcp:" + p.show_if;
    if (Object.keys(bind).length) {
      node.bind = bind;
      node.props = { ...node.props ?? {}, scope };
    }
    const on = {};
    const acts = {};
    const kinds = {};
    for (const [ev, a] of Object.entries(p.on ?? {})) {
      const list = (Array.isArray(a) ? a : [a]).slice(0, 4);
      on[ev] = { callback };
      acts[ev] = list;
      kinds[ev] = list.map(actionKind);
    }
    if (Object.keys(on).length && w !== "textport") {
      node.on = on;
      actions.set(id, acts);
    }
    if (children.length) node.children = children;
    meta[id] = {
      path,
      id: p.id ?? "",
      label: p.label ?? "",
      widget: w,
      layout: cl.layout,
      order: cl.order,
      hidden: cl.hidden,
      show_if: !!p.show_if,
      bound: Object.keys(p.bind ?? {}),
      on: kinds
    };
    return node;
  };
  return { root: conv(root, "0", "col"), actions, meta };
}
function fallbackScreen(prefix, title) {
  return {
    id: prefix + "fallback",
    widget: "box",
    layout: { dir: "col" },
    children: [
      { id: prefix + "status", widget: "cmcp.label", props: { text: title, style: "title" } },
      { id: prefix + "text", widget: "textport", layout: { weight: 1 } }
    ]
  };
}

// cmcp-0.2/src/host.ts
var raw = () => wpmu.ui._raw;
var SCREEN = "cmcp";
var HostView = class {
  constructor(core) {
    this.core = core;
    this.seq = 0;
    this.callback = "";
    this.mounted = null;
    this.uiState = /* @__PURE__ */ new Map();
    // $ui per screen id, cleared with the generation
    this.generation = -1;
  }
  cb() {
    if (!this.callback) this.callback = raw().callback((e) => this.onEvent(e));
    return this.callback;
  }
  /** A scope reset is a new generation in the core: the screens' $ui starts again. */
  followGeneration() {
    const g = this.core.st.generation;
    if (g !== this.generation) {
      this.generation = g;
      this.uiState.clear();
    }
  }
  /** Shows the layout the host asks for (id), its tree given by the host or found in a held pack. */
  mount(req) {
    const id = typeof req?.id === "string" ? req.id : "";
    this.unmount();
    this.followGeneration();
    if (!id) {
      wpmu.events.raise("cmcp.screen", null);
      return;
    }
    let root = req.root && typeof req.root === "object" ? req.root : void 0;
    if (!root) {
      const slash = id.indexOf("/");
      if (slash > 0) {
        const s = this.core.pack(id.slice(0, slash))?.screens?.[id.slice(slash + 1)];
        if (s) root = screenRoot(s);
      }
    }
    if (!root) {
      wpmu.events.raise("cmcp.screen", { id, missing: true });
      return;
    }
    const supported = new Set(Array.isArray(req.supported) ? req.supported : []);
    const has = (w2) => CORE_WIDGETS.has(w2) || supported.has(w2);
    const seq = ++this.seq;
    const prefix = `c${seq}.`;
    const dataKey = `cmcp.v${seq}`;
    raw().wm.data.set(dataKey, { ctx: req.ctx ?? null, ui: this.uiState.get(id) ?? {} });
    const t = translate(root, prefix, dataKey, this.cb(), has, "cell");
    raw().wm.screen(SCREEN);
    const w = raw().wm.window({ id: "cmcp.host." + seq, title: id, surface: "tile" }, t.root);
    this.mounted = { id, window: w.id, tree: w.tree, actions: t.actions, meta: t.meta, dataKey };
    wpmu.events.raise("cmcp.screen", { id, window: w.id, tree: w.tree, meta: t.meta, ui: this.uiState.get(id) ?? {} });
  }
  unmount() {
    const s = this.mounted;
    this.mounted = null;
    if (!s) return;
    try {
      raw().wm.op(s.window, "close");
    } catch {
    }
  }
  /** $ctx of the mounted screen: the host gives the core's (session.UI.CtxLocal) when it changes. */
  setCtx(ctx) {
    const s = this.mounted;
    if (s) raw().wm.data.set(s.dataKey + ".ctx", ctx ?? null);
  }
  /** A $ui write the host's renderer made (the team-assigner's first step writes $ui.team). */
  setUI(id, key, value) {
    const ui = { ...this.uiState.get(id) ?? {} };
    ui[key] = value;
    this.uiState.set(id, ui);
    if (this.mounted?.id === id) raw().wm.data.set(this.mounted.dataKey + ".ui", ui);
    wpmu.events.raise("cmcp.uistate", id, ui);
  }
  // ---- events: a pack's actions (06 6.9), as pack.Node.Perform runs them ----
  onEvent(e) {
    const s = this.mounted;
    if (!s || s.tree !== e.tree) return;
    const acts = s.actions.get(e.node)?.[e.name];
    if (!acts) return;
    let ui = { ...this.uiState.get(s.id) ?? {} };
    const locals = () => {
      return { ui, ctx: raw().wm.data.get(s.dataKey + ".ctx"), value: e.value };
    };
    for (const a of acts) {
      if ("cmd" in a) {
        const args = {};
        for (const [k, v] of Object.entries(a.args ?? {})) {
          const r = evalArg(v, locals());
          if (r !== null && r !== void 0) args[k] = r;
        }
        this.core.command(a.cmd, args, a.text);
      } else if ("set" in a) {
        if (!a.set.startsWith("ui.")) continue;
        const key = a.set.slice(3);
        ui = { ...ui };
        setPath(ui, key.split("."), evalArg(a.to, locals()));
        this.uiState.set(s.id, ui);
        raw().wm.data.set(s.dataKey + ".ui", ui);
        wpmu.events.raise("cmcp.uistate", s.id, ui);
      } else if ("sound" in a) {
        wpmu.events.raise("cmcp.sound", "ui", { event: a.sound, params: a.params ?? {} });
      } else if ("show" in a) {
        wpmu.events.raise("cmcp.override", a.show);
      }
    }
  }
};
function evalArg(v, locals) {
  if (typeof v === "string" && v.startsWith("=")) return raw().cmcpEval(v.slice(1), locals);
  return v;
}
function setPath(o, path, v) {
  let cur = o;
  for (const k of path.slice(0, -1)) {
    if (cur[k] === null || typeof cur[k] !== "object") cur[k] = {};
    cur = cur[k];
  }
  const last = path[path.length - 1];
  if (v === null || v === void 0) delete cur[last];
  else cur[last] = v;
}

// cmcp-0.2/src/state.ts
var EMPTY = {
  edition: "",
  state: "none",
  text_client: false,
  generation: 0,
  kind: "headless",
  alert: "",
  title: "",
  readonly: false,
  scopes: {},
  contexts: [],
  active: "",
  layout: "",
  commands: [],
  types: {},
  layouts: [],
  packs: []
};
var Source = class {
  constructor() {
    this.st = EMPTY;
    this.parsed = /* @__PURE__ */ new Map();
  }
  refresh() {
    const s = wpmu.cmcp.state();
    this.st = { ...EMPTY, ...s };
    return this.st;
  }
  active() {
    return this.st.contexts.find((c) => c.active) ?? null;
  }
  types() {
    return this.st.types ?? {};
  }
  data(pkg) {
    return wpmu.cmcp.data(pkg);
  }
  /** A verified layout pack of this connection, parsed (undefined when the core holds none). */
  pack(id) {
    const p = wpmu.cmcp.pack(id);
    if (!p || p.kind !== "layout") return void 0;
    const have = this.parsed.get(id);
    if (have && have.text === p.text) return have.pack ?? void 0;
    let pack = null;
    try {
      pack = JSON.parse(p.text);
    } catch {
      pack = null;
    }
    this.parsed.set(id, { text: p.text, pack });
    return pack ?? void 0;
  }
  /** The layout packs to look a bare screen name up in: the definition's, then any held. */
  layoutIds() {
    return [.../* @__PURE__ */ new Set([...this.st.layouts.map((l) => l.id), ...this.st.packs])];
  }
  /** Sends a catalogue verb through the core; a failed reply's hint becomes a notice. */
  command(cmd, args, text) {
    wpmu.cmcp.cmd(cmd, args, text ? { text } : {}).then(
      (r) => {
        if (!r.ok && r.hint) wpmu.events.raise("cmcp.notice", { id: "", kind: "warn", text: r.hint });
      },
      (e) => wpmu.log.info("cmcp: " + cmd + ": " + String(e))
    );
  }
};

// cmcp-0.2/src/themes.ts
var PALETTES = {
  tng: {
    normal: { p: "#ff9900", s: "#ffcc99", t: "#cc99cc", q: "#9999ff", x: "#ffcc66", r: "#cc6666", k: "#99ccff", bg: "#000000" },
    red: { p: "#ff2a1f", s: "#ff8a7a", t: "#b3202a", q: "#8a1622", x: "#ff5a44", r: "#ff2a1f", k: "#ffb0a0", bg: "#140000" }
  },
  klingon: {
    normal: { p: "#c1121f", s: "#8a8d93", t: "#240709", q: "#3a0a0f", x: "#c9a84c", r: "#e63946", k: "#d4b86a", bg: "#050102" },
    red: { p: "#ff2a2a", s: "#b0b4ba", t: "#4a0a0c", q: "#5a0d10", x: "#ffd24a", r: "#ff5a5a", k: "#ffe08a", bg: "#120204" }
  },
  romulan: {
    normal: { p: "#4fe39a", s: "#9fd9b8", t: "#2f9f78", q: "#1f6a52", x: "#e8a63a", r: "#c47a2c", k: "#7fc7a5", bg: "#020805" },
    red: { p: "#ff7a3a", s: "#ffb48a", t: "#c4542a", q: "#7a2a18", x: "#ffcf5a", r: "#ff5a2a", k: "#ffa070", bg: "#0e0502" }
  },
  ferengi: {
    normal: { p: "#d4a017", s: "#e8c872", t: "#8c5a2b", q: "#7a2236", x: "#f0d98c", r: "#b5651d", k: "#e6b655", bg: "#12060a" },
    red: { p: "#e0561c", s: "#f0a060", t: "#7a2a18", q: "#6a1010", x: "#ffd9a0", r: "#e0561c", k: "#ffb070", bg: "#1a0605" }
  }
};
var INSET = [13, 4, 0, 2];
var YELLOW = { primary: "#ffcc00", secondary: "#ffee99", tertiary: "#cc9933", quaternary: "#ffdd66", text: "#ffcc00" };
function roles(p) {
  return { primary: p.p, secondary: p.s, tertiary: p.t, quaternary: p.q, accent: p.x, alert: p.r, info: p.k, text: p.p, background: p.bg };
}
function registerThemes() {
  const out = [];
  for (const [name, pal] of Object.entries(PALETTES)) {
    try {
      wpmu.ui._raw.wm.theme.get(name);
      out.push(name);
      continue;
    } catch {
    }
    try {
      const red = roles(pal.red);
      delete red.background;
      wpmu.ui._raw.wm.theme.extend("lcars", name, { name, roles: roles(pal.normal), states: { red, yellow: YELLOW }, inset: INSET });
      out.push(name);
    } catch {
    }
  }
  return out;
}
function suggestTheme(name) {
  if (typeof name !== "string" || !(name in PALETTES)) return false;
  try {
    const t = wpmu.ui._raw.wm.theme.get("");
    if (t.current === name) return false;
    wpmu.ui._raw.wm.theme.set(name);
    return true;
  } catch {
    return false;
  }
}

// cmcp-0.2/src/view.ts
var SCREEN2 = "cmcp";
var FRAME_NODE = "cmcp.frame";
var raw2 = () => wpmu.ui._raw;
var View = class {
  constructor(core) {
    this.core = core;
    this.shown = /* @__PURE__ */ new Map();
    // context key -> what is on screen
    this.callback = "";
    this.before = "";
    // the screen that was showing before CMCP took the main screen
    this.seq = 0;
    this.ui = /* @__PURE__ */ new Map();
    // per data key: the screen's $ui state
    this.screenChoice = /* @__PURE__ */ new Map();
    // per context key: a local "show" (06 6.9)
    this.frameKey = "";
    // the frame's props as last set (JSON), "" when there is none
    /** The alert level the theme shows (the core's, from the status documents). */
    this.alert = "";
    this.noticeText = "";
    // the notice the frame shows (06 6.16), until noticeTimer clears it
    this.noticeTimer = 0;
  }
  cb() {
    if (!this.callback) this.callback = raw2().callback((e) => this.onEvent(e));
    return this.callback;
  }
  /** Data changed: the bindings follow the engine's "cmcp" data root by themselves; the frame's status strip is redrawn. */
  publishData() {
    this.updateFrame();
  }
  /**
   * Shows a notice in the frame's title band, replacing the one shown: a finished download lingers
   * 5.5 s, a failure 8 s, anything else 5 s (the times wpmu's built-in client keeps its notice line).
   */
  notice(text) {
    this.noticeText = text;
    if (this.noticeTimer) wpmu.timer.cancel(this.noticeTimer);
    const ms = text.startsWith("Downloaded") ? 5500 : /^(Could not|A download|A pack|Pack .* was refused)/.test(text) ? 8e3 : 5e3;
    this.noticeTimer = wpmu.timer.after(ms, () => {
      this.noticeTimer = 0;
      if (this.noticeText === text) this.noticeText = "";
      this.updateFrame();
    });
    this.updateFrame();
  }
  /** Shows a screen of the active context locally (the menu, /cmcp screen); "" returns to the game's choice. */
  show(name) {
    const a = this.core.active();
    if (!a) return;
    if (name) this.screenChoice.set(a.key, name);
    else this.screenChoice.delete(a.key);
    this.render();
  }
  /** Brings the screen in line with the model after a control change. */
  render() {
    const stack = this.core.st.contexts;
    const active = this.core.active();
    const tty = this.core.st.kind === "cell";
    const wanted = (e) => this.isShownSurface(e) && (e.surface === "screen" ? e.key === active?.key : !tty);
    for (const [key, s] of this.shown) {
      const e = stack.find((x) => x.key === key);
      if (!e || e.ctx !== s.ctx || this.layoutName(e) !== s.layout || !wanted(e)) this.drop(key);
    }
    for (const e of stack) {
      if (wanted(e) && !this.shown.has(e.key)) this.open(e, e.key === active?.key);
    }
    const info2 = raw2().wm.info();
    if (active && this.shown.has(active.key)) {
      if (suggestTheme(active.theme || this.ship()?.theme)) this.syncState();
      if (info2.current !== SCREEN2) {
        this.before = info2.current;
        raw2().wm.show(SCREEN2, "");
      }
    } else if (info2.current === SCREEN2 && this.before) {
      raw2().wm.show(this.before, "");
    }
    this.updateFrame();
  }
  /** Puts the theme in the alert's state (red, yellow) or back to normal; a theme without that state stays as it is. */
  syncState() {
    const level = this.alert === "green" || this.alert === "" ? "normal" : this.alert;
    try {
      wpmu.ui._raw.wm.theme.state(level);
    } catch {
    }
  }
  isShownSurface(e) {
    return e.surface !== "window";
  }
  layoutName(e) {
    return this.screenChoice.get(e.key) || e.effective_layout;
  }
  /** The owner record of the active context's scope (the ship: name, class, theme), if any. */
  ship() {
    const a = this.core.active();
    return a && a.scope && this.core.st.scopes[a.scope]?.owner || void 0;
  }
  /** Resolves a layout name to a pack screen: "pack/screen", "by:<field>" or a bare screen name. */
  resolve(e, name) {
    const src2 = e;
    let want = name;
    if (want.startsWith("by:")) want = String(src2[want.slice(3)] ?? "");
    const title = String(src2.title ?? src2.name ?? src2.id ?? e.key);
    let packId = "";
    let screen = want;
    if (want.includes("/")) [packId, screen] = want.split("/", 2);
    if (!packId && (want === "" || want.startsWith("std."))) return { title };
    for (const id of packId ? [packId] : this.core.layoutIds()) {
      const p = this.core.pack(id);
      const s = p?.screens?.[screen];
      if (p && s) return { pack: p, packId: id, root: screenRoot(s), title: String(s.title ?? title) };
    }
    return { title };
  }
  open(e, main) {
    const name = this.layoutName(e);
    const r = this.resolve(e, name);
    const prefix = `c${++this.seq}.`;
    const dataKey = `cmcp.v${this.seq}`;
    raw2().wm.data.set(dataKey, { ctx: { key: e.key, kind: e.type, id: e.id ?? null, name: e.name ?? null, title: e.title ?? null, data: e.data ?? {} }, ui: this.ui.get(e.key) ?? {} });
    let root;
    let actions = /* @__PURE__ */ new Map();
    let layout = name;
    if (r.root) {
      const t = translate(r.root, prefix, dataKey, this.cb(), (w2) => CORE_WIDGETS.has(w2) || w2 in OPTIONAL_WIDGETS);
      root = t.root;
      actions = t.actions;
    } else {
      root = fallbackScreen(prefix, r.title);
      layout = name || "fallback";
    }
    let spec;
    if (main) {
      raw2().wm.screen(SCREEN2);
      spec = { id: "cmcp.main." + this.seq, title: r.title, surface: "tile" };
    } else {
      const t = this.core.types()[e.type] ?? { scope: "" };
      const surface = e.surface === "float" ? "float" : "dock";
      spec = { id: "cmcp." + e.key + "." + this.seq, title: r.title, surface, dock: String(t.dock ?? "right") };
    }
    const w = raw2().wm.window(spec, root);
    if (main) raw2().wm.tile(SCREEN2, "column", hasWidget(root, "textport") ? [w.id] : [w.id, info().console.id]);
    this.shown.set(e.key, { key: e.key, ctx: e.ctx, layout, title: r.title, window: w.id, tree: w.tree, actions, dataKey });
  }
  drop(key) {
    const s = this.shown.get(key);
    if (!s) return;
    this.shown.delete(key);
    try {
      raw2().wm.op(s.window, "close");
    } catch {
    }
  }
  /** A packed screen arrived: redraw contexts that were waiting for it on the fallback. */
  packReady() {
    for (const [key, s] of this.shown) if (s.layout === "fallback" || !s.actions.size) this.drop(key);
    this.render();
  }
  // -- the frame: the theme's chrome around the main screen
  /**
   * The frame's text: a title band (screen, ship, contexts, alert), a status strip (hull,
   * shields, core, lock, alert: the same items wpmu's built-in client shows) and the screens the
   * console may show as the nav column, the shown one current.
   */
  frameProps() {
    const a = this.core.active();
    const s = a ? this.shown.get(a.key) : void 0;
    if (!a || !s) return null;
    const alert = this.alertText();
    const ship = this.ship();
    const top = [s.title.toUpperCase()];
    const shipName = String(ship?.name ?? "");
    if (shipName) top.push(shipName.toUpperCase());
    const n = this.core.st.contexts.length;
    top.push(n + (n === 1 ? " CONTEXT" : " CONTEXTS"));
    if (alert) top.push(alert);
    top.push("TAB: SCREEN KEYS");
    if (this.noticeText) top.push(this.noticeText);
    const nav = [];
    const t = this.core.types()[a.type];
    let allowed = (Array.isArray(a.layouts) ? a.layouts : t?.layouts) ?? [];
    const own = a.effective_layout;
    if (!allowed.length && own && !own.startsWith("by:")) allowed = [own];
    for (const id of [...new Set(allowed)]) {
      if (!id || id.startsWith("by:")) continue;
      const r = this.resolve(a, id);
      nav.push({ label: String(r.root ? r.title : id.slice(id.indexOf("/") + 1)).toUpperCase(), show: id });
    }
    return { top, bottom: this.statusStrip(alert), nav, current: s.layout };
  }
  alertText() {
    const level = this.core.st.alert;
    return level && level !== "green" && level !== "normal" ? level.toUpperCase() + " ALERT" : "";
  }
  statusStrip(alert) {
    const d = (pkg) => this.core.data(pkg) ?? void 0;
    const out = [];
    const hull = d("Space.Damage.Stat")?.hull;
    if (hull && typeof hull.cur === "number" && typeof hull.max === "number" && hull.max > 0) out.push(`HULL ${pct(hull.cur / hull.max * 100)}%`);
    const fc = d("Space.Shields")?.facings;
    if (fc) {
      const ps = Object.values(fc).map((f) => f?.pct).filter((p) => typeof p === "number");
      if (ps.length) out.push(`SHIELDS ${pct(ps.reduce((x, y) => x + y, 0) / ps.length)}%`);
    }
    const comp = d("Space.Power")?.components?.pct;
    if (typeof comp === "number") out.push(`CORE ${pct(comp)}%`);
    const cid = d("Ship.Target")?.cid;
    out.push(typeof cid === "number" ? `LOCK ${pct(cid)}` : "LOCK -");
    if (alert) out.push(alert);
    return out;
  }
  updateFrame() {
    const props = this.frameProps();
    const key = props ? JSON.stringify(props) : "";
    if (key === this.frameKey) return;
    this.frameKey = key;
    try {
      raw2().wm.frame(SCREEN2, props ? { id: FRAME_NODE, widget: "frame", props } : null);
    } catch {
    }
  }
  // -- events: a pack's actions (06 6.9)
  onEvent(e) {
    for (const s of this.shown.values()) {
      if (s.tree !== e.tree) continue;
      const acts = s.actions.get(e.node)?.[e.name];
      if (!acts) return;
      const locals = {
        ui: this.ui.get(s.key) ?? {},
        ctx: raw2().wm.data.get(s.dataKey + ".ctx"),
        value: e.value
      };
      if (e.value && typeof e.value === "object" && "row" in e.value) locals.row = e.value.row;
      for (const a of acts) this.run(s, a, locals);
      return;
    }
  }
  evalArg(v, locals) {
    if (typeof v === "string" && v.startsWith("=")) return raw2().cmcpEval(v.slice(1), locals);
    if (Array.isArray(v)) return v.map((x) => this.evalArg(x, locals));
    return v;
  }
  run(s, a, locals) {
    if ("cmd" in a) {
      const args = {};
      for (const [k, v] of Object.entries(a.args ?? {})) args[k] = this.evalArg(v, locals);
      this.core.command(a.cmd, args, a.text);
    } else if ("set" in a) {
      if (!a.set.startsWith("ui.")) return;
      const ui = { ...this.ui.get(s.key) ?? {} };
      setPath2(ui, a.set.slice(3).split("."), this.evalArg(a.to, locals));
      this.ui.set(s.key, ui);
      locals.ui = ui;
      raw2().wm.data.set(s.dataKey + ".ui", ui);
    } else if ("sound" in a) {
      wpmu.events.raise("cmcp.sound", "ui", { event: a.sound, params: a.params ?? {} });
    } else if ("show" in a) {
      this.screenChoice.set(s.key, a.show);
      this.render();
    }
  }
};
function info() {
  return wpmu.ui._raw.wm.info();
}
function pct(v) {
  return String(Math.round(v));
}
function hasWidget(n, widget) {
  return n.widget === widget || (n.children ?? []).some((c) => hasWidget(c, widget));
}
function setPath2(o, path, v) {
  let cur = o;
  for (const k of path.slice(0, -1)) {
    if (cur[k] === null || typeof cur[k] !== "object") cur[k] = {};
    cur = cur[k];
  }
  cur[path[path.length - 1]] = v;
}

// cmcp-0.2/src/index.ts
var VERSION = "0.4.0";
var THEME_NAMES = ["plain", "tng", "klingon", "romulan", "ferengi"];
var src = null;
var view = null;
var host = null;
var hostCells = false;
var subs = [];
var csubs = [];
var noticeKey = "";
var packsKey = "";
function start() {
  const s = new Source();
  src = s;
  view = new View(s);
  host = new HostView(s);
  s.refresh();
  const changed = () => {
    const st = s.refresh();
    if (hostCells) {
      host.followGeneration();
      return;
    }
    if (st.alert !== view.alert) {
      view.alert = st.alert;
      view.syncState();
    }
    const nk = st.notice ? JSON.stringify(st.notice) : "";
    if (nk !== noticeKey) {
      noticeKey = nk;
      if (st.notice) {
        view.notice(st.notice.text);
        wpmu.events.raise("cmcp.notice", st.notice);
      }
    }
    const pk = st.packs.join(",");
    if (pk !== packsKey) {
      packsKey = pk;
      view.packReady();
    } else view.render();
  };
  csubs.push(wpmu.cmcp.on("change", changed));
  csubs.push(
    wpmu.cmcp.on("data", () => {
      if (!hostCells) view.publishData();
    })
  );
  csubs.push(
    wpmu.cmcp.on("sound", (reqs) => {
      for (const r of reqs ?? []) {
        if (r.op === "play") wpmu.events.raise("cmcp.sound", "Sound.Play", r.play);
        else if (r.op === "stop") wpmu.events.raise("cmcp.sound", "Sound.Stop", r.stop);
      }
    })
  );
  csubs.push(wpmu.cmcp.on("event", (e) => wpmu.events.raise("cmcp.event", e)));
  csubs.push(wpmu.cmcp.on("echo", (t) => wpmu.events.raise("cmcp.echo", t)));
  registerThemes();
  subs.push(wpmu.events.on("cmcp.show", (name) => view?.show(typeof name === "string" ? name : "")));
  subs.push(
    wpmu.events.on("cmcp.host", () => {
      hostCells = true;
    })
  );
  subs.push(wpmu.events.on("cmcp.mount", (req) => host?.mount(req ?? {})));
  subs.push(wpmu.events.on("cmcp.ctx", (ctx) => host?.setCtx(ctx)));
  subs.push(
    wpmu.events.on("cmcp.uiset", (id, key, value) => {
      if (host && typeof id === "string" && typeof key === "string") host.setUI(id, key, value);
    })
  );
  changed();
}
function stop() {
  for (const h of subs.splice(0)) wpmu.events.off(h);
  for (const h of csubs.splice(0)) wpmu.cmcp.off(h);
  host?.unmount();
  src = null;
  view = null;
  host = null;
  hostCells = false;
  noticeKey = "";
  packsKey = "";
}
function current() {
  return src;
}
export {
  THEME_NAMES,
  VERSION,
  checkPack,
  current,
  start,
  stop,
  translate
};
