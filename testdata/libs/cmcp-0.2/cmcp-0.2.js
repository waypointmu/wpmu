// SPDX-License-Identifier: GPL-3.0-or-later
// cmcp-0.2: the CMCP 0.2 client extension (built from cmcp-0.2/src; do not edit).

// cmcp-0.2/src/model.ts
function negotiate(clientSupports, serverServes, answersPrefix = false) {
  const asked = [
    ...new Set(
      clientSupports.filter((x) => x.split(" ")[0] === "Cobra").map((x) => x.includes(" ") ? parseInt(x.split(" ")[1], 10) : 1)
    )
  ].sort((a, b) => b - a);
  if (asked.length === 0) return { outcome: "text", details: { cmcp: "not offered" } };
  const common = asked.filter((n) => serverServes.includes(n));
  if (common.length) return { outcome: "v" + common[0], details: { serves: common[0] } };
  if (answersPrefix && serverServes.includes(1) && !asked.includes(1)) {
    return { outcome: "text", details: { server_sends: "Cobra.Server", client_sends: "Cobra.Bye:no_common_version", notice: "server_v1_only" } };
  }
  if (serverServes.length === 1 && serverServes[0] === 2 && asked.length === 1 && asked[0] === 1) {
    return { outcome: "text", details: { server_sends: null, upgrade_line: true } };
  }
  return { outcome: "text", details: { server_sends: null, notice: "server_v1_only", after: "cmcp_wait" } };
}
function chooseSurface(prefs, supported, remembered = null) {
  const sup = /* @__PURE__ */ new Set([...supported, "screen"]);
  if (remembered && sup.has(remembered)) return remembered;
  for (const p of [...prefs, "screen"]) {
    if (sup.has(p) && p !== "window") return p;
  }
  return "screen";
}
function effectiveLevel(contextLevel, clientCap) {
  const lv = contextLevel == null ? 3 : Math.trunc(contextLevel);
  const cap = clientCap == null ? 3 : Math.trunc(clientCap);
  return Math.max(1, Math.min(lv, cap, 3));
}
function semverMajor(v) {
  return parseInt(String(v).split(".")[0], 10);
}
function stripNulls(v) {
  if (v === null || typeof v !== "object" || Array.isArray(v)) return v;
  const out = {};
  for (const [k, e] of Object.entries(v)) if (e !== null) out[k] = stripNulls(e);
  return out;
}
var MAX_KEYS = 4096;
function truncateKeys(v, depth) {
  if (v === null || typeof v !== "object" || Array.isArray(v) || depth > 6) return v;
  const m = v;
  let keys = Object.keys(m);
  if (keys.length > MAX_KEYS) keys = keys.sort().slice(0, MAX_KEYS);
  const out = {};
  for (const k of keys) out[k] = truncateKeys(m[k], depth + 1);
  return out;
}
function mergePatch(target, patch) {
  if (patch === null || typeof patch !== "object" || Array.isArray(patch)) return patch;
  const out = target !== null && typeof target === "object" && !Array.isArray(target) ? { ...target } : {};
  for (const [k, v] of Object.entries(patch)) {
    if (v === null) delete out[k];
    else out[k] = mergePatch(out[k], v);
  }
  return out;
}
var Model = class {
  constructor(surfaces) {
    this.cached = /* @__PURE__ */ new Map();
    // sha256 -> document
    this.defs = null;
    this.defsSha = "";
    this.textClient = false;
    this.owners = /* @__PURE__ */ new Map();
    this.retired = /* @__PURE__ */ new Map();
    this.stack = [];
    this.override = /* @__PURE__ */ new Map();
    // key -> layout (Cobra.Layout)
    this.explicit = /* @__PURE__ */ new Map();
    // explicit subscriptions
    this.data = /* @__PURE__ */ new Map();
    // pkg -> current document
    this.seq = /* @__PURE__ */ new Map();
    // pkg -> last applied seq
    this.desync = /* @__PURE__ */ new Set();
    this.lastRev = 0;
    this.serial = 0;
    this.shown = "none";
    /** Called when a package's stream has a gap: Core sends Cobra.Resync. */
    this.onResync = () => {
    };
    this.surfaces = surfaces && surfaces.length ? [...surfaces] : ["screen"];
  }
  // -- helpers
  types() {
    return this.defs?.context_types ?? {};
  }
  scopeOfPkg(pkg) {
    return this.defs?.packages?.[pkg]?.scope;
  }
  /** The main screen is chosen among contexts presented as `screen` (20.14.1a rule 2). */
  active() {
    const cand = this.stack.filter((c) => (c.surface ?? "screen") === "screen");
    if (!cand.length) return null;
    return [...cand].sort((a, b) => a.priority - b.priority || a.ctx - b.ctx || a.serial - b.serial)[cand.length - 1];
  }
  panes() {
    var _a;
    const out = {};
    for (const c of this.stack) {
      if ((c.surface ?? "screen") !== "screen") (out[_a = c.surface] ?? (out[_a] = [])).push(c.key);
    }
    return out;
  }
  layoutOf(e) {
    return this.override.get(e.key) || e.layout;
  }
  screen() {
    const a = this.active();
    return a === null ? "none" : this.layoutOf(a);
  }
  showChange(acts) {
    const s = this.screen();
    if (s !== this.shown) {
      this.shown = s;
      acts.push("show:" + s);
    }
  }
  refcounts() {
    const r = {};
    for (const c of this.stack) for (const p of c.subscribe) r[p] = (r[p] ?? 0) + 1;
    for (const [p, n] of this.explicit) r[p] = (r[p] ?? 0) + n;
    for (const [p, spec] of Object.entries(this.defs?.packages ?? {})) {
      if (spec.always && spec.scope !== void 0 && this.owners.get(spec.scope)) r[p] = (r[p] ?? 0) + 1;
    }
    return r;
  }
  snapshotOwners() {
    const out = {};
    for (const [s, o] of this.owners) out[s] = o === null ? null : `${o[0]}@${o[1]}`;
    return out;
  }
  // -- definition
  onServerDef(ref) {
    return this.cached.has(ref.sha256) ? ["have_defs"] : ["need_defs"];
  }
  /** The definition document arrived: text is its exact bytes, sha256 the announced hash. */
  onDefs(text, sha256, actualSha256) {
    if (actualSha256 !== sha256) {
      this.textClient = true;
      return ["reject_defs:hash"];
    }
    let doc;
    try {
      doc = JSON.parse(text);
    } catch {
      this.textClient = true;
      return ["reject_defs:json"];
    }
    if (doc === null || typeof doc !== "object" || !("id" in doc) || !("context_types" in doc)) {
      this.textClient = true;
      return ["reject_defs:json"];
    }
    if ((doc.format ?? 1) > 1) {
      this.textClient = true;
      return ["reject_defs:format"];
    }
    this.cached.set(sha256, doc);
    return this.applyDefs(doc, sha256);
  }
  applyDefs(doc, sha256) {
    const acts = [];
    const old = this.defs;
    this.defs = doc;
    this.defsSha = sha256;
    this.textClient = false;
    const scopes = doc.scopes ?? {};
    if (old === null) {
      for (const [s, spec] of Object.entries(scopes)) {
        if (!this.owners.has(s)) this.owners.set(s, null);
        const fixed = spec.owner?.fixed;
        if (fixed && this.owners.get(s) === null) {
          this.owners.set(s, [fixed, 1]);
          acts.push(`set_owner:${s}:${fixed}:1`);
        }
      }
      return [...acts, "defs_applied:" + doc.version];
    }
    if (semverMajor(doc.version) === semverMajor(old.version)) {
      for (const s of Object.keys(scopes)) if (!this.owners.has(s)) this.owners.set(s, null);
      return ["defs_applied:" + doc.version];
    }
    const dropped = [];
    const keep = [];
    for (const c of this.stack) {
      const t = doc.context_types[c.type];
      if (t === void 0 || t.scope !== c.scope || !(c.scope in scopes)) dropped.push(c.key);
      else keep.push(c);
    }
    this.stack = keep;
    for (const s of [...this.owners.keys()]) if (!(s in scopes)) this.owners.delete(s);
    for (const s of Object.keys(scopes)) if (!this.owners.has(s)) this.owners.set(s, null);
    acts.push("defs_major_reset:" + (dropped.sort().join(",") || "-"));
    this.showChange(acts);
    return acts;
  }
  // -- scopes
  resetScope(scope) {
    this.stack = this.stack.filter((c) => c.scope !== scope);
    const live = new Set(this.stack.map((c) => c.key));
    for (const k of [...this.override.keys()]) if (!live.has(k)) this.override.delete(k);
    for (const [p, spec] of Object.entries(this.defs?.packages ?? {})) {
      if (spec.scope === scope) {
        this.data.delete(p);
        this.seq.delete(p);
        this.desync.delete(p);
        this.explicit.delete(p);
      }
    }
  }
  onScope(m) {
    if (this.defs === null) return ["ignore_no_defs"];
    if (m.rev <= this.lastRev) return ["ignore_old_rev"];
    const sc = m.scope;
    if (!(sc in (this.defs.scopes ?? {}))) return ["ignore_unknown_scope"];
    this.lastRev = m.rev;
    const nw = m.owner ?? null;
    const cur = this.owners.get(sc) ?? null;
    if (nw !== null) {
      const nid = nw.id;
      const nep = nw.epoch ?? 1;
      const ret = this.retired.get(sc);
      if (ret && ret[0] === nid && nep <= ret[1]) return ["ignore_retired_owner"];
      if (cur !== null && cur[0] === nid && cur[1] === nep) return [];
    } else if (cur === null) {
      return [];
    }
    const acts = [];
    if (cur !== null) this.retired.set(sc, cur);
    this.resetScope(sc);
    acts.push("reset_scope:" + sc);
    if (nw === null) {
      this.owners.set(sc, null);
      acts.push("clear_owner:" + sc);
    } else {
      const ep = nw.epoch ?? 1;
      this.owners.set(sc, [nw.id, ep]);
      acts.push(`set_owner:${sc}:${nw.id}:${ep}`);
    }
    this.showChange(acts);
    return acts;
  }
  // -- contexts
  admit(c) {
    const t = this.types()[String(c.type)];
    if (t === void 0) return [null, "ignore_unknown_type"];
    const scope = t.scope;
    if (c.scope !== void 0 && c.scope !== null && c.scope !== scope) return [null, "ignore_scope_mismatch"];
    if (!this.owners.get(scope)) return [null, "ignore_no_owner"];
    this.serial++;
    const subs2 = Array.isArray(c.subscribe) ? c.subscribe.map((s) => s.pkg) : [];
    return [
      {
        key: String(c.key),
        ctx: Number(c.ctx),
        type: String(c.type),
        scope,
        surface: chooseSurface(t.presentation ?? ["screen"], this.surfaces),
        layout: c.layout || t.layout || "",
        priority: c.priority !== void 0 ? Number(c.priority) : t.priority ?? 50,
        subscribe: subs2,
        serial: this.serial,
        source: c
      },
      ""
    ];
  }
  onContext(m) {
    if (this.defs === null) return ["ignore_no_defs"];
    if (Number(m.rev) <= this.lastRev) return ["ignore_old_rev"];
    const op = m.op;
    const acts = [];
    const orphans = [];
    if (op === "push") {
      const c = m.context;
      const same = this.stack.find((x) => x.key === c.key);
      if (same !== void 0 && Number(c.ctx) < same.ctx) return ["ignore_stale_push"];
      if (same !== void 0 && Number(c.ctx) === same.ctx) {
        this.lastRev = Number(m.rev);
        return [];
      }
      const [e, why] = this.admit(c);
      if (e === null) return [why];
      this.lastRev = Number(m.rev);
      if (same !== void 0) orphans.push(...same.subscribe);
      this.stack = [...this.stack.filter((x) => x.key !== c.key), e];
      this.override.delete(String(c.key));
      acts.push("push:" + c.key);
    } else if (op === "pop") {
      const cur = this.stack.find((x) => x.key === m.key);
      if (cur === void 0 || cur.ctx !== Number(m.ctx)) return ["ignore_stale_pop"];
      this.lastRev = Number(m.rev);
      this.stack = this.stack.filter((x) => x.key !== m.key);
      this.override.delete(String(m.key));
      orphans.push(...cur.subscribe);
      acts.push("pop:" + m.key);
    } else if (op === "set") {
      this.lastRev = Number(m.rev);
      for (const x of this.stack) orphans.push(...x.subscribe);
      const nw = [];
      for (const c of m.stack ?? []) {
        const [e, why] = this.admit(c);
        if (e !== null) nw.push(e);
        else acts.push(why);
      }
      this.stack = nw;
      const keys = new Set(nw.map((c) => c.key));
      for (const k of [...this.override.keys()]) if (!keys.has(k)) this.override.delete(k);
      acts.push("set_stack:" + nw.map((c) => c.key).join(","));
    } else if (op === "clear") {
      this.lastRev = Number(m.rev);
      const sc = m.scope;
      for (const x of this.stack) if (!(sc !== void 0 && sc !== null && x.scope !== sc)) orphans.push(...x.subscribe);
      this.stack = this.stack.filter((c) => sc !== void 0 && sc !== null && c.scope !== sc);
      acts.push("clear:" + (sc || "all"));
    }
    const held = this.refcounts();
    for (const p of orphans) {
      if ((held[p] ?? 0) === 0) {
        this.data.delete(p);
        this.seq.delete(p);
        this.desync.delete(p);
      }
    }
    this.showChange(acts);
    return acts;
  }
  onLayout(m) {
    if (this.defs === null) return ["ignore_no_defs"];
    const cur = this.stack.find((x) => x.key === m.key);
    if (cur === void 0 || cur.ctx !== m.ctx) return ["ignore_unknown_context"];
    this.override.set(m.key, m.layout);
    const acts = [`layout:${m.key}:${m.layout}`];
    this.showChange(acts);
    return acts;
  }
  // -- data (7.1, 7.2)
  onData(pkg, m) {
    if (this.defs === null) return ["ignore_no_defs"];
    const sc = this.scopeOfPkg(pkg);
    if (sc === void 0) return ["ignore_unknown_package"];
    const owner = this.owners.get(sc) ?? null;
    if (owner === null) return ["ignore_no_owner"];
    if (m.owner !== owner[0] || (m.epoch ?? 1) !== owner[1]) return ["ignore_stale_owner"];
    if ((this.refcounts()[pkg] ?? 0) === 0) return ["ignore_unheld"];
    const seq = m.seq;
    if (m.full) {
      this.data.set(pkg, truncateKeys(stripNulls(m.d), 0));
      if (seq !== void 0) this.seq.set(pkg, seq);
      this.desync.delete(pkg);
      return ["apply_full"];
    }
    if (seq !== void 0) {
      if (this.desync.has(pkg)) return ["ignore_desync"];
      const last = this.seq.get(pkg);
      if (last === void 0 || !this.data.has(pkg)) {
        this.desync.add(pkg);
        this.onResync(pkg, 0);
        return ["resync"];
      }
      if (seq <= last) return ["ignore_old_seq"];
      if (seq > last + 1) {
        this.desync.add(pkg);
        this.onResync(pkg, last);
        return ["resync"];
      }
      this.seq.set(pkg, seq);
    }
    this.data.set(pkg, mergePatch(this.data.get(pkg) ?? {}, m.d ?? {}));
    return ["apply_delta"];
  }
  subscribe(pkg) {
    this.explicit.set(pkg, (this.explicit.get(pkg) ?? 0) + 1);
    return [];
  }
};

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

// cmcp-0.2/src/core.ts
var MAX_BODY = 65536;
var CHUNK_TIMEOUT_MS = 3e4;
var REPLY_TIMEOUT_MS = 1e4;
var CLOSE_TIMEOUT_MS = 5e3;
var MAX_DEFS = 1 << 20;
var Core = class {
  constructor(info2, hooks, now = () => Date.now()) {
    this.info = info2;
    this.hooks = hooks;
    this.state = "off";
    this.proto = 0;
    this.welcome = {};
    this.catalogue = /* @__PURE__ */ new Map();
    this.commandsComplete = false;
    // no verb is offered before the Welcome's catalogue is whole (session catalogComplete)
    this.commandParts = /* @__PURE__ */ new Map();
    this.commandPartsTotal = 1;
    this.packs = /* @__PURE__ */ new Map();
    // id -> entry (latest announced)
    this.packData = /* @__PURE__ */ new Map();
    // sha256 -> verified pack
    this.packText = /* @__PURE__ */ new Map();
    // sha256 -> the verified pack's text
    /** The ship's alert as the Go SDK keeps it: the alert member of the latest document of a scope with always-held packages. */
    this.alert = "";
    this.packWanted = /* @__PURE__ */ new Set();
    // sha256 being fetched
    this.chunks = /* @__PURE__ */ new Map();
    // "defs:" or "pack:" + sha256
    this.nextId = 0;
    this.pending = /* @__PURE__ */ new Map();
    this.rate = /* @__PURE__ */ new Map();
    // verb -> recent send times (ms)
    this.resyncAt = /* @__PURE__ */ new Map();
    this.defsRef = null;
    // -- the definition (5.2)
    this.defsAsked = "";
    this.model = new Model(info2.surfaces);
    this.now = now;
    this.model.onResync = (pkg, have) => this.resync(pkg, have);
  }
  /** session.scopeHasAlert: a scope whose always-held packages carry the ship's status (the ship scope of a space game). */
  scopeHasAlert(scope) {
    return Object.values(this.model.defs?.packages ?? {}).some((p) => p.scope === scope && p.always === true);
  }
  /** The verbs of the catalogue in the order the game sent them (session catalogOrder). */
  catalogueOrder() {
    const out = [];
    for (const part of [...this.commandParts.keys()].sort((a, b) => a - b)) for (const v of this.commandParts.get(part) ?? []) if (!out.includes(v.name)) out.push(v.name);
    return out;
  }
  /** A layout pack held and verified (session PackAvailable). */
  packAvailable(id) {
    return [...this.packData.values()].some((p) => p.id === id);
  }
  /** The held pack with this id (the latest verified), without fetching it. */
  heldPack(id) {
    const e = this.packs.get(id);
    if (e) {
      const p = this.packData.get(e.sha256);
      if (p) return p;
    }
    let out;
    for (const p of this.packData.values()) if (p.id === id) out = p;
    return out;
  }
  /** The client kind this core announces (gui, tty, headless). */
  kind() {
    return this.info.kind;
  }
  send(pkg, data) {
    wpmu.gmcp.send(pkg, data);
  }
  /** The gate is declared (Core.Supports has "Cobra 2"): wait for Cobra.Server. */
  declare() {
    if (this.state === "off" || this.state === "closed") this.state = "declared";
  }
  /** Routes one received message. */
  handle(pkg, m) {
    const acts = this.dispatch(pkg, m ?? {});
    if (acts.length) this.hooks.changed(acts);
  }
  dispatch(pkg, m) {
    switch (pkg) {
      case "Cobra.Server":
        return this.onServer(m);
      case "Cobra.Welcome":
        return this.onWelcome(m);
      case "Cobra.Commands":
        this.onCommands(m);
        return [];
      case "Cobra.Bye":
        this.state = "closed";
        this.hooks.notice("The game ended its graphical session" + (m.text ? ": " + m.text : "."));
        return ["bye"];
      case "Cobra.Defs":
        if (m.def) return this.announceDefs(m.def);
        return [];
      case "Cobra.Defs.Ref":
        this.fetchDefs(m);
        return [];
      case "Cobra.Defs.Data":
        this.chunk("defs:", m, (text) => this.defsArrived(text));
        return [];
      case "Cobra.Defs.Fail":
        this.hooks.notice("The game could not send its interface definition: " + (m.reason ?? "unknown") + ". Text mode.");
        return [];
      case "Cobra.Pack.Ref":
        this.fetchPack(m);
        return [];
      case "Cobra.Pack.Data":
        this.chunk("pack:", m, (text) => this.packArrived(String(m.sha256), text));
        return [];
      case "Cobra.Pack.Fail":
        this.packWanted.delete(String(m.sha256 ?? ""));
        this.hooks.notice("Could not download pack " + (m.id ?? "") + ": " + (m.err ?? "failed") + ", using built-in");
        return [];
      case "Cobra.Scope": {
        const acts2 = this.model.onScope(m);
        for (const a of acts2) if (a.startsWith("reset_scope:") && this.scopeHasAlert(a.slice(12))) this.alert = "";
        if (acts2.length && !acts2[0].startsWith("ignore_")) this.wantOwnerPack(m);
        return acts2;
      }
      case "Cobra.Context":
        return this.model.onContext(m);
      case "Cobra.Layout":
        return this.model.onLayout(m);
      case "Cobra.Reply":
      case "Cobra.Error":
        this.onReply(m);
        return [];
      case "Cobra.Event":
        this.hooks.event(m);
        return [];
      case "Cobra.Subscribed":
        return [];
    }
    if (pkg.startsWith("Sound.")) {
      this.hooks.sound(pkg, m);
      return [];
    }
    if (pkg.startsWith("Cobra.")) return [];
    const acts = this.model.onData(pkg, m);
    if (acts[0] === "apply_full" || acts[0] === "apply_delta") {
      const sc = this.model.scopeOfPkg(pkg);
      if (sc !== void 0 && this.scopeHasAlert(sc)) {
        const doc = this.model.data.get(pkg);
        const al = typeof doc?.alert === "string" ? doc.alert : "";
        if (al !== "" && al !== this.alert) this.alert = al;
      }
      this.hooks.data(pkg);
    }
    return [];
  }
  // -- negotiation (3.3 to 3.7)
  onServer(m) {
    if (this.state !== "declared" && this.state !== "hello_sent" && this.state !== "ready") return [];
    const n = negotiate(["Cobra 2"], m.proto ?? []);
    if (n.outcome !== "v2") {
      this.send("Cobra.Bye", { reason: "no_common_version" });
      this.state = "closed";
      this.hooks.notice("This game's graphical console speaks another CMCP edition: text mode.");
      return ["text"];
    }
    this.proto = 2;
    this.sendHello();
    if (m.def) return this.announceDefs(m.def);
    return [];
  }
  /**
   * Sends Cobra.Hello. The members go in the order of the CMCP Go SDK's msg.Hello (proto, client,
   * max, render, widgets, themes, theme, audio, packs, ..., defs) and empty ones are left out as
   * it leaves them out, so a game sees the same bytes from this extension as from wpmu's built-in
   * client. No audio is claimed: wpmu.media.play is not implemented, so no Sound.* is wanted.
   */
  sendHello() {
    const i = this.info;
    const hello = { proto: 2, client: { name: i.name, version: i.version, kind: i.kind }, max: MAX_BODY };
    if (i.render) hello.render = { kind: i.render.kind, fps: i.render.fps, surfaces: i.render.surfaces };
    if (Object.keys(i.widgets).length) hello.widgets = canonical(i.widgets);
    if (i.themes?.length) hello.themes = i.themes;
    const theme = i.theme?.() ?? "";
    if (theme) hello.theme = theme;
    const packs = { formats: [1], inline: true, https: true };
    const cache = [...this.packData.values()].slice(-16).map((p) => ({ id: p.id, version: p.version, sha256: this.shaOf(p) }));
    if (cache.length) packs.cache = cache;
    hello.packs = packs;
    if (this.model.defs) hello.defs = [{ id: this.model.defs.id, version: this.model.defs.version, sha256: this.model.defsSha }];
    this.send("Cobra.Hello", hello);
    this.state = "hello_sent";
  }
  shaOf(p) {
    for (const [sha, q] of this.packData) if (q === p) return sha;
    return "";
  }
  onWelcome(m) {
    this.welcome = m;
    this.state = "ready";
    this.catalogue.clear();
    this.commandParts.clear();
    const parts = Number(m.commands_parts ?? 1);
    this.commandPartsTotal = parts > 1 ? parts : 1;
    this.commandParts.set(1, m.commands ?? []);
    this.rebuildCatalogue();
    for (const p of m.packs ?? []) this.packs.set(p.id, p);
    const acts = ["ready"];
    if (m.def) acts.push(...this.announceDefs(m.def));
    return acts;
  }
  onCommands(m) {
    this.commandParts.set(Number(m.part), m.commands ?? []);
    this.commandPartsTotal = Number(m.parts ?? this.commandPartsTotal);
    this.rebuildCatalogue();
  }
  rebuildCatalogue() {
    this.catalogue.clear();
    for (const vs of this.commandParts.values()) for (const v of vs) this.catalogue.set(v.name, v);
    this.commandsComplete = this.commandParts.size >= this.commandPartsTotal;
  }
  announceDefs(ref) {
    const acts = this.model.onServerDef(ref);
    this.defsRef = ref;
    if (acts[0] === "need_defs") {
      if (this.defsAsked === ref.sha256) return acts;
      this.defsAsked = ref.sha256;
      this.send("Cobra.Defs.Get", { id: ref.id, version: ref.version, sha256: ref.sha256 });
    } else if (this.model.defsSha !== ref.sha256) {
      const doc = this.model.cached.get(ref.sha256);
      acts.push(...this.model.applyDefs(doc, ref.sha256));
      this.send("Cobra.Defs.Have", { id: ref.id, version: ref.version, sha256: ref.sha256 });
    }
    return acts;
  }
  fetchDefs(ref) {
    if (!ref.url) return;
    wpmu.fetch(ref.url, { sha256: ref.sha256, maxSize: ref.size || MAX_DEFS }).then(
      (r) => this.defsArrived(r.text),
      (e) => this.hooks.notice("Could not download the interface definition: " + String(e) + ". Text mode.")
    );
  }
  defsArrived(text) {
    const ref = this.defsRef;
    if (!ref) return;
    const acts = this.model.onDefs(text, ref.sha256, wpmu.crypto.sha256(text));
    if (acts[0]?.startsWith("reject_defs")) {
      this.hooks.notice(
        acts[0] === "reject_defs:format" ? "This game needs a newer client for its graphical console: text mode." : "The game's interface definition is invalid: text mode."
      );
    } else {
      this.send("Cobra.Defs.Have", { id: ref.id, version: ref.version, sha256: ref.sha256 });
    }
    this.hooks.changed(acts);
  }
  // -- inline transfers (10.2): base64 chunks, verified at the end
  chunk(kind, m, done) {
    const sha = String(m.sha256 ?? "");
    const key = kind + sha;
    const parts = Number(m.parts ?? 1);
    const part = Number(m.part ?? 1);
    if (!sha || parts < 1 || parts > 64 || part < 1 || part > parts) return;
    let c = this.chunks.get(key);
    if (!c) {
      c = { sha256: sha, parts: new Array(parts).fill(""), got: 0, total: parts, timer: 0, done: () => {
      } };
      this.chunks.set(key, c);
    }
    const cur = c;
    if (cur.parts[part - 1]) {
      if (cur.parts[part - 1] !== m.data) this.abortChunks(key, "a conflicting duplicate part");
      return;
    }
    cur.parts[part - 1] = String(m.data ?? "");
    cur.got++;
    if (cur.timer) wpmu.timer.cancel(cur.timer);
    cur.timer = wpmu.timer.after(CHUNK_TIMEOUT_MS, () => this.abortChunks(key, "a missing part"));
    if (cur.got < cur.total) return;
    wpmu.timer.cancel(cur.timer);
    this.chunks.delete(key);
    if (wpmu.crypto.sha256({ base64: cur.parts }) !== sha) {
      this.hooks.notice("A download failed its integrity check and was discarded.");
      return;
    }
    let text;
    try {
      text = wpmu.encoding.base64ToText(cur.parts);
    } catch {
      this.hooks.notice("A download was not valid text and was discarded.");
      return;
    }
    done(text);
  }
  abortChunks(key, why) {
    const c = this.chunks.get(key);
    if (!c) return;
    wpmu.timer.cancel(c.timer);
    this.chunks.delete(key);
    this.hooks.notice("A transfer ended early (" + why + ").");
  }
  // -- packs (10)
  /**
   * Gets a pack the client needs now, once (session maybeWant): a held one (by sha256) or one
   * already on its way is not asked again. An inline pack is asked for with Cobra.Pack.Get, any
   * other is downloaded from its url (session wpmu's packFetch order).
   */
  want(p) {
    if (!p?.sha256 || this.packData.has(p.sha256) || this.packWanted.has(p.sha256)) return;
    this.packWanted.add(p.sha256);
    if (!this.packs.has(p.id) || this.packs.get(p.id).sha256 !== p.sha256) this.packs.set(p.id, p);
    if (p.inline || !p.url) {
      this.progress(p);
      this.send("Cobra.Pack.Get", { id: p.id, version: p.version, sha256: p.sha256 });
      return;
    }
    this.fetchPack(p);
  }
  /** The packs needed now (session refreshWanted2): the layout pack of the active context's layout, from the Welcome or the definition. */
  refreshWanted(activeLayout) {
    if (this.state !== "ready") return;
    const i = activeLayout.indexOf("/");
    if (i <= 0) return;
    const id = activeLayout.slice(0, i);
    const inWelcome = (this.welcome.packs ?? []).filter((p) => p.id === id);
    for (const p of inWelcome) if (p.kind !== "theme" && p.kind !== "sounds") this.want(p);
    if (!inWelcome.length) {
      for (const l of this.model.defs?.layouts ?? []) if (l.id === id && l.sha256) this.want({ id: l.id, kind: "layout", version: l.version, sha256: l.sha256 });
    }
  }
  /** A new scope owner names its own layout pack (session wantOwnerPack): it is wanted at once. */
  wantOwnerPack(m) {
    const o = m.owner;
    if (!o?.pack?.sha256) return;
    for (const p of o.packs ?? []) if (p.sha256 === o.pack.sha256) this.want(p);
  }
  /** Makes sure the pack with this id is held; fetches it lazily. Returns it when present. */
  pack(id) {
    const e = this.packs.get(id);
    if (!e) return void 0;
    const have = this.packData.get(e.sha256);
    if (have) return have;
    if (this.packWanted.has(e.sha256)) return void 0;
    this.packWanted.add(e.sha256);
    if (e.url && !e.inline) this.fetchPack(e);
    else {
      this.progress(e);
      this.send("Cobra.Pack.Get", { id: e.id, version: e.version, sha256: e.sha256 });
    }
    return void 0;
  }
  fetchPack(e) {
    if (!e.url) return;
    this.progress(e);
    wpmu.fetch(e.url, { sha256: e.sha256, maxSize: e.size || 1 << 20 }).then(
      (r) => this.packArrived(e.sha256, r.text),
      (err) => {
        this.packWanted.delete(e.sha256);
        this.packFailed(e, String(err));
      }
    );
  }
  /** The SDK's notice texts for a pack transfer (session PackProgress, PackDownloaded, PackFailed). */
  packNotice(e) {
    const kind = e.kind || "layout";
    return { id: "pack:" + kind + ":" + e.id, name: e.id + " " + kind + " pack" };
  }
  progress(e) {
    const n = this.packNotice(e);
    this.hooks.notice("Downloading " + n.name, { id: n.id, kind: "download", state: "active", text: "Downloading " + n.name, done: 0, total: e.size ?? 0 });
  }
  packFailed(e, why) {
    const n = this.packNotice(e);
    const text = "Could not download " + n.name + ": " + why + ", using built-in";
    this.hooks.notice(text, { id: n.id, kind: "download", state: "failed", text });
  }
  packArrived(sha256, text) {
    this.packWanted.delete(sha256);
    let p;
    try {
      p = JSON.parse(text);
    } catch {
      this.hooks.notice("A pack was not valid JSON and was discarded.");
      return;
    }
    const why = checkPack(p);
    if (why) {
      this.hooks.notice("Pack " + p.id + " was refused: " + why);
      return;
    }
    this.packData.set(sha256, p);
    this.packText.set(sha256, text);
    const kind = [...this.packs.values()].find((x) => x.sha256 === sha256)?.kind || "layout";
    const n = this.packNotice({ id: p.id, kind });
    this.hooks.notice("Downloaded " + n.name, { id: n.id, kind: "download", state: "done", text: "Downloaded " + n.name });
    this.hooks.packReady(p);
  }
  /** Adds a verified pack directly (tests, a local cache). */
  addPack(sha256, p) {
    const why = checkPack(p);
    if (!why) this.packData.set(sha256, p);
    return why;
  }
  // -- commands (8.4)
  /** The verbs the player may use now: the active context's, plus verbs usable anywhere. */
  offered() {
    const out = /* @__PURE__ */ new Set();
    const a = this.model.active();
    if (a && (a.source.readonly === true || this.model.types()[a.type]?.readonly === true && a.source.readonly !== false)) return out;
    for (const c of a?.source.commands ?? []) out.add(c);
    for (const v of this.catalogue.values()) if (Array.isArray(v.consoles) && v.consoles.length === 0) out.add(v.name);
    return out;
  }
  /** Checks a command against the catalogue and its argument specs; "" when it may be sent. */
  check(cmd, args) {
    if (this.state !== "ready" || !this.commandsComplete) return "not_ready";
    const v = this.catalogue.get(cmd);
    if (!v) return "unknown_cmd";
    if (!this.offered().has(cmd)) return "not_available";
    for (const [name, spec] of Object.entries(v.args ?? {})) {
      const why = checkArg(spec, args[name]);
      if (why) return "bad_args:" + name + ":" + why;
    }
    return "";
  }
  /** Sends Cobra.Cmd; the promise settles with the reply (or a local refusal). */
  command(cmd, args = {}, text) {
    const why = this.check(cmd, args);
    if (why) return Promise.resolve({ ok: false, err: why.split(":")[0], hint: why });
    const v = this.catalogue.get(cmd);
    if (!this.allowRate(cmd, v)) return Promise.resolve({ ok: false, err: "rate_limited" });
    if (v.mutating && v.text) this.hooks.echo(fillTemplate(v.text, args));
    const id = this.nextId = this.nextId % 4294967295 + 1;
    const msg = { id, cmd, args: canonical(args) };
    if (text) msg.text = text;
    const scope = this.verbScope(cmd);
    const owner = scope ? this.model.owners.get(scope) : void 0;
    if (owner) msg.epoch = owner[1];
    this.send("Cobra.Cmd", msg);
    return new Promise((resolve) => {
      const timer = wpmu.timer.after(REPLY_TIMEOUT_MS, () => {
        this.pending.delete(id);
        resolve({ id, ok: false, err: "timeout" });
      });
      this.pending.set(id, { resolve, timer });
    });
  }
  verbScope(cmd) {
    const a = this.model.active();
    if (a && (a.source.commands ?? []).includes(cmd)) return a.scope;
    return void 0;
  }
  allowRate(cmd, v) {
    const now = this.now();
    const limits = [];
    const lim = this.welcome.limits ?? {};
    if (lim.cmd_rate_per_s) limits.push(["*", lim.cmd_rate_per_s]);
    if (v.rate_per_s) limits.push([cmd, v.rate_per_s]);
    for (const [k, perS] of limits) {
      const ts = (this.rate.get(k) ?? []).filter((t) => now - t < 1e3);
      if (ts.length >= perS) return false;
      this.rate.set(k, ts);
    }
    for (const [k] of limits) this.rate.get(k).push(now);
    return true;
  }
  onReply(r) {
    const id = Number(r.id);
    const p = this.pending.get(id);
    if (!p) return;
    wpmu.timer.cancel(p.timer);
    this.pending.delete(id);
    if (!r.ok && r.hint) this.hooks.notice(r.hint);
    p.resolve(r);
  }
  /** The player closed the active screen: tell the game, which decides (8.2). */
  close(reason = "user") {
    const a = this.model.active();
    if (!a) return Promise.resolve({ ok: false, err: "not_found" });
    const id = this.nextId = this.nextId % 4294967295 + 1;
    this.send("Cobra.Context.Close", { id, key: a.key, ctx: a.ctx, reason });
    return new Promise((resolve) => {
      const timer = wpmu.timer.after(CLOSE_TIMEOUT_MS, () => {
        this.pending.delete(id);
        resolve({ id, ok: false, err: "timeout" });
      });
      this.pending.set(id, { resolve, timer });
    });
  }
  // -- live data (7.2): at most one Resync per package per second
  resync(pkg, have) {
    const now = this.now();
    if (now - (this.resyncAt.get(pkg) ?? -Infinity) < 1e3) return;
    this.resyncAt.set(pkg, now);
    this.send("Cobra.Resync", { pkg, have });
  }
};
function canonical(v) {
  if (Array.isArray(v)) return v.map(canonical);
  if (v && typeof v === "object") {
    const out = {};
    for (const k of Object.keys(v).sort()) out[k] = canonical(v[k]);
    return out;
  }
  return v;
}
function fillTemplate(t, args) {
  return t.replace(/\{([a-z_][a-z0-9_]*)\}/g, (_, k) => args[k] === void 0 ? "" : String(args[k]));
}
function checkArg(spec, v) {
  if (v === void 0 || v === null) return spec.required ? "required" : "";
  const isInt = (x) => typeof x === "number" && Number.isInteger(x);
  switch (spec.type) {
    case "int":
      if (!isInt(v)) return "not an integer";
      break;
    case "number":
      if (typeof v !== "number" || !Number.isFinite(v)) return "not a number";
      break;
    case "bool":
      if (typeof v !== "boolean") return "not a boolean";
      break;
    case "enum":
      if (spec.values && !spec.values.includes(v)) return "not one of the values";
      break;
    case "list":
      if (!Array.isArray(v)) return "not a list";
      if (spec.maxitems !== void 0 && v.length > spec.maxitems) return "too many items";
      if (spec.items) {
        for (const x of v) if (checkArg(spec.items, x)) return "bad item";
      }
      return "";
    case "string":
    case "text":
    case "id":
    case "cid":
      if (typeof v !== "string") return "not a string";
      break;
  }
  if (typeof v === "number") {
    if (spec.min !== void 0 && v < spec.min) return "below min";
    if (spec.max !== void 0 && v > spec.max) return "above max";
  }
  if (typeof v === "string") {
    if (spec.maxlen !== void 0 && v.length > spec.maxlen) return "too long";
    if (spec.pattern && !new RegExp("^(?:" + spec.pattern + ")$").test(v)) return "does not match";
  }
  return "";
}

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
var SCREEN = "cmcp";
var FRAME_NODE = "cmcp.frame";
var raw = () => wpmu.ui._raw;
var View = class {
  constructor(core2) {
    this.core = core2;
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
    /** The ship's state the frame shows: set by the extension from Cobra.Scope and Cobra.Event. */
    this.scopes = /* @__PURE__ */ new Map();
    this.alert = "";
    this.noticeText = "";
    // the notice the frame shows (06 6.16), until noticeTimer clears it
    this.noticeTimer = 0;
  }
  cb() {
    if (!this.callback) this.callback = raw().callback((e) => this.onEvent(e));
    return this.callback;
  }
  /** Publishes every package document to the "cmcp" data root. */
  publishData() {
    const doc = {};
    for (const [pkg, d] of this.core.model.data) doc[pkg] = d;
    raw().setData("cmcp", doc);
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
    const a = this.core.model.active();
    if (!a) return;
    if (name) this.screenChoice.set(a.key, name);
    else this.screenChoice.delete(a.key);
    this.render();
  }
  /** Brings the screen in line with the model after a control change. */
  render() {
    const m = this.core.model;
    const active = m.active();
    const tty = this.core.kind() === "tty";
    const wanted = (e) => this.isShownSurface(e) && (e.surface === "screen" ? e === active : !tty);
    for (const [key, s] of this.shown) {
      const e = m.stack.find((x) => x.key === key);
      if (!e || e.ctx !== s.ctx || this.layoutName(e) !== s.layout || !wanted(e)) this.drop(key);
    }
    for (const e of m.stack) {
      if (wanted(e) && !this.shown.has(e.key)) this.open(e, e === active);
    }
    const info2 = raw().wm.info();
    if (active && this.shown.has(active.key)) {
      if (suggestTheme(active.source.theme ?? this.ship()?.theme)) this.syncState();
      if (info2.current !== SCREEN) {
        this.before = info2.current;
        raw().wm.show(SCREEN, "");
      }
    } else if (info2.current === SCREEN && this.before) {
      raw().wm.show(this.before, "");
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
    return this.screenChoice.get(e.key) || this.core.model.layoutOf(e);
  }
  /** The owner record of the active context's scope (the ship: name, class, theme), if any. */
  ship() {
    const a = this.core.model.active();
    return a && this.scopes.get(a.scope) || void 0;
  }
  /** Resolves a layout name to a pack screen: "pack/screen", "by:<field>" or a bare screen name. */
  resolve(e, name) {
    const src = e.source;
    let want = name;
    if (want.startsWith("by:")) want = String(src[want.slice(3)] ?? "");
    const title = String(src.title ?? src.name ?? src.id ?? e.key);
    let packId = "";
    let screen = want;
    if (want.includes("/")) [packId, screen] = want.split("/", 2);
    if (!packId && (want === "" || want.startsWith("std."))) return { title };
    const layouts = [...this.core.packs.values()].filter((p) => p.kind === "layout").map((p) => p.id);
    const ids = [.../* @__PURE__ */ new Set([...(this.core.model.defs?.layouts ?? []).map((l) => l.id), ...layouts])];
    for (const id of packId ? [packId] : ids) {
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
    raw().wm.data.set(dataKey, { ctx: { key: e.key, kind: e.type, id: e.source.id ?? null, name: e.source.name ?? null, title: e.source.title ?? null, data: e.source.data ?? {} }, ui: this.ui.get(e.key) ?? {} });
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
      raw().wm.screen(SCREEN);
      spec = { id: "cmcp.main." + this.seq, title: r.title, surface: "tile" };
    } else {
      const t = this.core.model.types()[e.type] ?? { scope: "" };
      const surface = e.surface === "float" ? "float" : "dock";
      spec = { id: "cmcp." + e.key + "." + this.seq, title: r.title, surface, dock: String(t.dock ?? "right") };
    }
    const w = raw().wm.window(spec, root);
    if (main) raw().wm.tile(SCREEN, "column", hasWidget(root, "textport") ? [w.id] : [w.id, info().console.id]);
    this.shown.set(e.key, { key: e.key, ctx: e.ctx, layout, title: r.title, window: w.id, tree: w.tree, actions, dataKey });
  }
  drop(key) {
    const s = this.shown.get(key);
    if (!s) return;
    this.shown.delete(key);
    try {
      raw().wm.op(s.window, "close");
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
    const a = this.core.model.active();
    const s = a ? this.shown.get(a.key) : void 0;
    if (!a || !s) return null;
    const alert = this.alertText();
    const ship = this.ship();
    const top = [s.title.toUpperCase()];
    const shipName = String(ship?.name ?? a.source.ship ?? "");
    if (shipName) top.push(shipName.toUpperCase());
    top.push(this.core.model.stack.length + (this.core.model.stack.length === 1 ? " CONTEXT" : " CONTEXTS"));
    if (alert) top.push(alert);
    top.push("TAB: SCREEN KEYS");
    if (this.noticeText) top.push(this.noticeText);
    const nav = [];
    const t = this.core.model.types()[a.type];
    let allowed = (Array.isArray(a.source.layouts) ? a.source.layouts : t?.layouts) ?? [];
    if (!allowed.length && a.layout && !a.layout.startsWith("by:")) allowed = [a.layout];
    for (const id of [...new Set(allowed)]) {
      if (!id || id.startsWith("by:")) continue;
      const r = this.resolve(a, id);
      nav.push({ label: String(r.root ? r.title : id.slice(id.indexOf("/") + 1)).toUpperCase(), show: id });
    }
    return { top, bottom: this.statusStrip(alert), nav, current: s.layout };
  }
  alertText() {
    const level = this.core.alert;
    return level && level !== "green" && level !== "normal" ? level.toUpperCase() + " ALERT" : "";
  }
  statusStrip(alert) {
    const d = (pkg) => this.core.model.data.get(pkg);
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
      raw().wm.frame(SCREEN, props ? { id: FRAME_NODE, widget: "frame", props } : null);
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
        ctx: raw().wm.data.get(s.dataKey + ".ctx"),
        value: e.value
      };
      if (e.value && typeof e.value === "object" && "row" in e.value) locals.row = e.value.row;
      for (const a of acts) this.run(s, a, locals);
      return;
    }
  }
  evalArg(v, locals) {
    if (typeof v === "string" && v.startsWith("=")) return raw().cmcpEval(v.slice(1), locals);
    if (Array.isArray(v)) return v.map((x) => this.evalArg(x, locals));
    return v;
  }
  run(s, a, locals) {
    if ("cmd" in a) {
      const args = {};
      for (const [k, v] of Object.entries(a.args ?? {})) args[k] = this.evalArg(v, locals);
      void this.core.command(a.cmd, args, a.text);
    } else if ("set" in a) {
      if (!a.set.startsWith("ui.")) return;
      const ui = { ...this.ui.get(s.key) ?? {} };
      setPath(ui, a.set.slice(3).split("."), this.evalArg(a.to, locals));
      this.ui.set(s.key, ui);
      locals.ui = ui;
      raw().wm.data.set(s.dataKey + ".ui", ui);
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
function setPath(o, path, v) {
  let cur = o;
  for (const k of path.slice(0, -1)) {
    if (cur[k] === null || typeof cur[k] !== "object") cur[k] = {};
    cur = cur[k];
  }
  cur[path[path.length - 1]] = v;
}

// cmcp-0.2/src/host.ts
var raw2 = () => wpmu.ui._raw;
var SCREEN2 = "cmcp";
function entryOf(e, t) {
  const s = e.source;
  const str = (v) => typeof v === "string" ? v : "";
  const amb = typeof s.ambient === "boolean" ? s.ambient : null;
  return {
    key: e.key,
    ctx: e.ctx,
    type: e.type,
    scope: e.scope,
    id: str(s.id),
    name: sanitize(str(s.name)),
    title: sanitize(str(s.title)),
    layout: str(s.layout) || str(t?.layout),
    layouts: Array.isArray(s.layouts) ? s.layouts : null,
    level: typeof s.level === "number" && s.level !== 0 ? Math.trunc(s.level) : typeof t?.level === "number" ? Math.trunc(t.level) : 0,
    priority: e.priority,
    commands: Array.isArray(s.commands) ? s.commands : null,
    data: s.data ?? null,
    readonly: s.readonly === true || t?.readonly === true,
    manned_by: sanitize(str(s.manned_by)),
    theme: str(s.theme) || str(t?.theme),
    ambient: amb,
    ambient_on: amb !== null ? amb : t?.ambient === true
  };
}
function sanitize(s) {
  return s.replace(/[\u0000-\u0008\u000a-\u001f\u007f-\u009f]/g, "");
}
function effectiveLevel2(ctx, cap) {
  const clamp = (n) => n === 0 || n > 3 ? 3 : n < 0 ? 1 : n;
  return Math.min(clamp(ctx), clamp(cap));
}
var HostView = class {
  constructor(core2) {
    this.core = core2;
    this.seq = 0;
    this.callback = "";
    this.mounted = null;
    this.uiState = /* @__PURE__ */ new Map();
    // $ui per screen id, cleared with the generation
    this.generation = 0;
    this.local = "";
    // the player's local screen choice (the screen menu), session.ModelV2.local
    this.packsSent = /* @__PURE__ */ new Set();
    // sha256 of packs handed to the host
    this.snapKey = "";
    this.catKey = "";
    this.levelCap = 0;
    /** The full owner records of the scopes (Cobra.Scope), for the frame (name, class, theme). */
    this.scopes = /* @__PURE__ */ new Map();
    /** The scope of the active context before a message is applied (a reset of it clears the local screen choice). */
    this.activeScopeBefore = "";
    this.dataKey = "";
  }
  cb() {
    if (!this.callback) this.callback = raw2().callback((e) => this.onEvent(e));
    return this.callback;
  }
  /** The model's actions after a message: a scope reset is a new generation (session.applyActions2). */
  actions(acts) {
    for (const a of acts) {
      if (a.startsWith("reset_scope:")) {
        const scope = a.slice("reset_scope:".length);
        this.generation++;
        this.uiState.clear();
        if (this.activeScopeBefore === scope) this.local = "";
      } else if (a.startsWith("defs_major_reset:")) {
        this.generation++;
        this.uiState.clear();
      }
    }
  }
  noteBefore() {
    this.activeScopeBefore = this.core.model.active()?.scope ?? "";
  }
  /** Publishes every package document to the "cmcp" data root (the bindings and the host read it). */
  publishData() {
    const doc = {};
    for (const [pkg, d] of this.core.model.data) doc[pkg] = d;
    const key = JSON.stringify(doc);
    if (key === this.dataKey) return;
    this.dataKey = key;
    raw2().setData("cmcp", doc);
  }
  /** Hands verified packs to the host once (their text, for the pictures and the screen choice). */
  sendPacks() {
    for (const [sha, text] of this.core.packText) {
      if (this.packsSent.has(sha)) continue;
      this.packsSent.add(sha);
      const p = this.core.packData.get(sha);
      if (p) wpmu.events.raise("cmcp.pack", { id: p.id, sha256: sha, kind: this.packKind(sha), text });
    }
  }
  packKind(sha) {
    for (const e of this.core.packs.values()) if (e.sha256 === sha) return e.kind || "layout";
    return "layout";
  }
  // ---- the snapshot (session.UI) ----
  layoutRef(e, active) {
    if (e === active && this.local) return this.local;
    const over = this.core.model.override.get(e.key);
    if (over) return over;
    return entryOf(e, this.core.model.types()[e.type]).layout;
  }
  allowed(e) {
    const t = this.core.model.types()[e.type];
    const en = entryOf(e, t);
    const src = en.layouts ?? (t?.layouts ?? null);
    if (!src || src.length === 0) {
      if (!en.layout || en.layout.startsWith("by:")) return [];
      return [en.layout];
    }
    return [...src];
  }
  /** The SDK's active(): the highest priority among the contexts presented as screen, then ctx, then arrival. */
  active() {
    let best = null;
    for (const e of this.core.model.stack) {
      if ((e.surface ?? "screen") !== "screen") continue;
      if (best === null || e.priority > best.priority || e.priority === best.priority && (e.ctx > best.ctx || e.ctx === best.ctx && e.serial > best.serial)) best = e;
    }
    return best;
  }
  /** The interpreted state as session.UI holds it (the fields the host's renderer reads). */
  snapshot() {
    const c = this.core;
    const m = c.model;
    const types = m.types();
    const act = this.active();
    const sorted = [...m.stack].sort((a, b) => a.priority - b.priority || a.ctx - b.ctx || a.serial - b.serial);
    const stack = sorted.map((e) => ({
      ...entryOf(e, types[e.type]),
      active: e === act,
      effective_layout: this.layoutRef(e, act),
      surface: e.surface ?? "screen"
    }));
    const owner = (scope) => {
      const o = m.owners.get(scope);
      if (!o) return null;
      const rec = this.scopes.get(scope);
      if (rec && rec.id === o[0]) return { ...rec, epoch: o[1] };
      return { id: o[0], epoch: o[1] };
    };
    const scopes = {};
    for (const [name, s] of Object.entries(m.defs?.scopes ?? {})) scopes[name] = { title: s.title ?? "", owner: owner(name) };
    const snap = {
      proto: c.proto,
      state: c.state,
      generation: this.generation,
      text_client: m.textClient,
      alert: c.alert,
      catalogue_complete: c.commandsComplete,
      stack,
      scopes,
      def_layouts: (m.defs?.layouts ?? []).map((l) => ({ id: l.id, version: l.version ?? "", sha256: l.sha256 ?? "" })),
      theme_packs: [...c.packs.values()].filter((p) => p.kind === "theme").map((p) => ({ id: p.id, version: p.version ?? "" })),
      packs: [...new Set([...c.packData.values()].map((p) => p.id))].sort(),
      local_screen: this.local,
      ship_theme: String(owner("ship")?.theme ?? ""),
      ambience: false,
      readonly: false,
      title: "",
      console_theme: "",
      commands: null,
      layouts: null,
      screens: [],
      panes: {},
      ctx: null,
      screen: { id: "", resolved: "", pack_id: "", fallback: false },
      ctx_level: 3,
      effective_level: effectiveLevel2(0, this.levelCap)
    };
    const panes = {};
    for (const e of m.stack) {
      const sf = e.surface ?? "screen";
      if (sf === "screen") continue;
      const t = types[e.type];
      const en = entryOf(e, t);
      (panes[sf] ?? (panes[sf] = [])).push({
        surface: sf,
        key: e.key,
        ctx: e.ctx,
        type: e.type,
        scope: e.scope,
        id: en.id,
        name: en.name,
        title: en.title || String(t?.title ?? "") || en.name,
        layout: this.layoutRef(e, act),
        priority: e.priority,
        readonly: en.readonly,
        commands: en.commands ?? [],
        data: en.data,
        layouts: this.allowed(e)
      });
    }
    snap.panes = panes;
    if (act) {
      const t = types[act.type];
      const en = entryOf(act, t);
      const lay = this.layoutRef(act, act);
      const ctx = {
        type: act.type,
        scope: act.scope,
        key: act.key,
        id: en.id,
        layout: lay,
        surface: act.surface ?? "screen",
        layout_by: "",
        layout_by_value: "",
        layout_fallback: "",
        data: en.data,
        ambient: en.ambient_on,
        level: effectiveLevel2(en.level, 0)
      };
      if (lay.startsWith("by:")) {
        ctx.layout_by = lay.slice(3);
        let v = en.id;
        if (ctx.layout_by !== "id") {
          const i = act.key.indexOf(":");
          if (i >= 0) v = act.key.slice(i + 1);
        }
        ctx.layout_by_value = v;
        ctx.layout_fallback = "std." + v;
      }
      snap.ctx = ctx;
      snap.ctx_level = ctx.level;
      snap.effective_level = effectiveLevel2(en.level, this.levelCap);
      const ref = { id: lay, resolved: lay, pack_id: "", fallback: false };
      const slash = lay.indexOf("/");
      if (slash > 0) {
        ref.pack_id = lay.slice(0, slash);
        if (!c.packAvailable(ref.pack_id)) {
          ref.fallback = true;
          ref.resolved = String(t?.fallback ?? "") || "std.frame";
        }
      }
      snap.screen = ref;
      snap.title = en.title || en.name;
      snap.console_theme = en.theme;
      snap.readonly = en.readonly;
      if (!en.readonly && c.commandsComplete) snap.commands = en.commands !== null ? [...en.commands] : c.catalogueOrder();
      const al = this.allowed(act);
      snap.layouts = al.length ? al : null;
      snap.ambience = m.owners.get(act.scope) ? en.ambient_on : false;
      const seen = /* @__PURE__ */ new Set();
      const screens = [];
      for (const id of this.allowed(act)) {
        if (!id || seen.has(id) || id.startsWith("by:")) continue;
        seen.add(id);
        screens.push({ id, active: id === lay });
      }
      snap.screens = screens;
    }
    return snap;
  }
  /** The layout of the active context in force (session layoutRef), "" when none. */
  activeLayout() {
    const a = this.active();
    return a ? this.layoutRef(a, a) : "";
  }
  /** Publishes the snapshot when it changed. */
  publish() {
    this.sendPacks();
    const c = this.core;
    const ck = c.catalogueOrder().join(",") + "|" + c.commandsComplete;
    if (ck !== this.catKey) {
      this.catKey = ck;
      wpmu.events.raise("cmcp.catalogue", c.catalogueOrder().map((n) => c.catalogue.get(n)));
    }
    const snap = this.snapshot();
    const key = JSON.stringify(snap);
    if (key === this.snapKey) return;
    this.snapKey = key;
    wpmu.events.raise("cmcp.ui", snap);
  }
  // ---- the mounted screen ----
  /** Shows the layout the host asks for (id), its tree given by the host or found in a held pack. */
  mount(req) {
    const id = typeof req?.id === "string" ? req.id : "";
    this.unmount();
    if (!id) {
      wpmu.events.raise("cmcp.screen", null);
      return;
    }
    let root = req.root && typeof req.root === "object" ? req.root : void 0;
    if (!root) {
      const slash = id.indexOf("/");
      if (slash > 0) {
        const p = this.core.heldPack(id.slice(0, slash));
        const s = p?.screens?.[id.slice(slash + 1)];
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
    const a = this.active();
    const ctx = a ? this.ctxLocal(a) : null;
    raw2().wm.data.set(dataKey, { ctx, ui: this.uiState.get(id) ?? {} });
    const t = translate(root, prefix, dataKey, this.cb(), has, "cell");
    raw2().wm.screen(SCREEN2);
    const w = raw2().wm.window({ id: "cmcp.host." + seq, title: id, surface: "tile" }, t.root);
    this.mounted = { id, window: w.id, tree: w.tree, actions: t.actions, meta: t.meta, dataKey };
    wpmu.events.raise("cmcp.screen", { id, window: w.id, tree: w.tree, meta: t.meta, ui: this.uiState.get(id) ?? {} });
  }
  unmount() {
    const s = this.mounted;
    this.mounted = null;
    if (!s) return;
    try {
      raw2().wm.op(s.window, "close");
    } catch {
    }
  }
  /** $ctx of the active context (session.UI.CtxLocal). */
  ctxLocal(a) {
    const en = entryOf(a, this.core.model.types()[a.type]);
    const out = { key: a.key, type: a.type, scope: a.scope, id: en.id, layout: this.layoutRef(a, this.active()) };
    if (en.name) out.name = en.name;
    if (en.title) out.title = en.title;
    out.data = en.data && typeof en.data === "object" ? en.data : {};
    return out;
  }
  /** Keeps $ctx of the mounted screen current (it follows the active context). */
  syncCtx() {
    const s = this.mounted;
    const a = this.active();
    if (!s) return;
    const ctx = a ? this.ctxLocal(a) : null;
    const cur = raw2().wm.data.get(s.dataKey + ".ctx");
    if (JSON.stringify(cur ?? null) !== JSON.stringify(ctx)) raw2().wm.data.set(s.dataKey + ".ctx", ctx);
  }
  /** The screen menu's choice (session.Client.ShowScreen in protocol 2): a layout the active context allows; its own layout clears it. */
  showLocal(id) {
    const a = this.active();
    if (!a) return false;
    if (!this.allowed(a).includes(id)) return false;
    const own = entryOf(a, this.core.model.types()[a.type]).layout;
    this.local = id === own && !this.core.model.override.get(a.key) ? "" : id;
    return true;
  }
  /** A $ui write the host's renderer made (the team-assigner's first step writes $ui.team). */
  setUI(id, key, value) {
    const ui = { ...this.uiState.get(id) ?? {} };
    ui[key] = value;
    this.uiState.set(id, ui);
    if (this.mounted?.id === id) raw2().wm.data.set(this.mounted.dataKey + ".ui", ui);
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
      return { ui, ctx: raw2().wm.data.get(s.dataKey + ".ctx"), value: e.value };
    };
    for (const a of acts) {
      if ("cmd" in a) {
        const args = {};
        for (const [k, v] of Object.entries(a.args ?? {})) {
          const r = evalArg(v, locals());
          if (r !== null && r !== void 0) args[k] = r;
        }
        void this.core.command(a.cmd, args, a.text);
      } else if ("set" in a) {
        if (!a.set.startsWith("ui.")) continue;
        const key = a.set.slice(3);
        ui = { ...ui };
        setPath2(ui, key.split("."), evalArg(a.to, locals()));
        this.uiState.set(s.id, ui);
        raw2().wm.data.set(s.dataKey + ".ui", ui);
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
  if (typeof v === "string" && v.startsWith("=")) return raw2().cmcpEval(v.slice(1), locals);
  return v;
}
function setPath2(o, path, v) {
  let cur = o;
  for (const k of path.slice(0, -1)) {
    if (cur[k] === null || typeof cur[k] !== "object") cur[k] = {};
    cur = cur[k];
  }
  const last = path[path.length - 1];
  if (v === null || v === void 0) delete cur[last];
  else cur[last] = v;
}

// cmcp-0.2/src/index.ts
var VERSION = "0.3.0";
var core = null;
var view = null;
var host = null;
var hostCells = false;
var claims = [];
var subs = [];
function clientInfo(display) {
  const front = String(display.Frontend || "headless");
  const kind = front === "gui" ? "gui" : front === "tui" ? "tty" : "headless";
  const surfaces = front === "gui" ? ["screen", "panel", "dock", "float"] : front === "tui" ? ["screen", "panel"] : ["screen"];
  const name = String(display.Client?.Name || "WaypointMU");
  const version = String(display.Client?.Version || VERSION);
  const ci = { name, version, kind, surfaces, widgets: front === "gui" ? { ...OPTIONAL_WIDGETS } : {} };
  if (front !== "headless") ci.render = { kind: front === "gui" ? "gpu" : "cell", fps: front === "gui" ? 60 : 4, surfaces };
  if (front !== "headless") {
    ci.themes = THEME_NAMES;
    ci.theme = currentTheme;
  }
  return ci;
}
var THEME_NAMES = ["plain", "tng", "klingon", "romulan", "ferengi"];
function currentTheme() {
  try {
    const t = wpmu.ui._raw.wm.theme.get("");
    if (t.player && THEME_NAMES.includes(t.player)) return t.player;
  } catch {
  }
  return "plain";
}
function start() {
  let claimData = () => {
  };
  const hostChanged = (acts) => {
    const h = host;
    h.actions(acts);
    h.publishData();
    const a = c.model.active();
    if (a) c.refreshWanted(h.activeLayout());
    h.syncCtx();
    h.publish();
  };
  const c = new Core(clientInfo(wpmu.display()), {
    changed: (acts) => {
      claimData();
      if (hostCells) hostChanged(acts);
      else view.render();
    },
    data: () => {
      if (hostCells) {
        host.publishData();
        host.publish();
      } else view.publishData();
    },
    notice: (t, n) => {
      wpmu.log.info("cmcp: " + t);
      if (!hostCells) view?.notice(t);
      wpmu.events.raise("cmcp.notice", n ?? { id: "", kind: "info", text: t });
    },
    event: (e) => {
      if (!hostCells && e.type === "alert" && typeof e.level === "string") {
        view.alert = e.level;
        view.syncState();
        view.render();
      }
      wpmu.events.raise("cmcp.event", e);
    },
    sound: (pkg, m) => wpmu.events.raise("cmcp.sound", pkg, m),
    echo: (t) => wpmu.events.raise("cmcp.echo", t),
    packReady: () => {
      if (hostCells) hostChanged([]);
      else view.packReady();
    }
  });
  core = c;
  view = new View(c);
  host = new HostView(c);
  claims.push(wpmu.gmcp.claim("Cobra", (pkg, data) => c.handle(pkg, data)));
  claims.push(wpmu.gmcp.claim("Sound", (pkg, data) => c.handle(pkg, data)));
  const claimed = /* @__PURE__ */ new Set(["Cobra", "Sound"]);
  const pending = /* @__PURE__ */ new Set();
  const claim = (pkg) => {
    try {
      claims.push(wpmu.gmcp.claim(pkg, (p, data) => c.handle(p, data)));
      claimed.add(pkg);
    } catch (e) {
      wpmu.log.warn("cmcp-0.2: cannot receive " + pkg + ": " + String(e));
    }
  };
  claimData = () => {
    const pkgs = Object.keys(c.model.defs?.packages ?? {});
    for (const pkg of pkgs) {
      const under = pkgs.some((p) => pkg.startsWith(p + "."));
      const top = [...claimed].some((p) => pkg === p || pkg.startsWith(p + "."));
      if (under || top || pending.has(pkg)) continue;
      if (wpmu.perm.has("gmcp:" + pkg)) {
        claim(pkg);
        continue;
      }
      pending.add(pkg);
      wpmu.perm.request("gmcp:" + pkg, "a data package of this game's CMCP definition").then(
        (ok) => {
          pending.delete(pkg);
          if (ok && core === c) claim(pkg);
          else if (!ok) wpmu.log.warn("cmcp-0.2: " + pkg + " was not granted");
        },
        (e) => {
          pending.delete(pkg);
          wpmu.log.warn("cmcp-0.2: cannot receive " + pkg + ": " + String(e));
        }
      );
    }
  };
  const handle = c.handle.bind(c);
  c.handle = (pkg, m) => {
    if (pkg === "Cobra.Scope" && typeof m?.scope === "string") {
      view.scopes.set(m.scope, m.owner ?? null);
      host.scopes.set(m.scope, m.owner ?? null);
    }
    host.noteBefore();
    handle(pkg, m);
    if (pkg.startsWith("Cobra.Defs") || pkg === "Cobra.Welcome" || pkg === "Cobra.Server") claimData();
  };
  registerThemes();
  subs.push(wpmu.events.on("cmcp.show", (name) => view?.show(typeof name === "string" ? name : "")));
  subs.push(
    wpmu.events.on("cmcp.host", (cfg) => {
      hostCells = true;
      const o = cfg ?? {};
      host.levelCap = typeof o.level_cap === "number" ? o.level_cap : 0;
      host.publish();
    })
  );
  subs.push(
    wpmu.events.on("cmcp.cmd", (name, args) => {
      if (typeof name === "string") void c.command(name, args ?? {});
    })
  );
  subs.push(wpmu.events.on("cmcp.close", (reason) => void c.close(typeof reason === "string" ? reason : "user")));
  subs.push(wpmu.events.on("cmcp.mount", (req) => host?.mount(req ?? {})));
  subs.push(
    wpmu.events.on("cmcp.local", (id) => {
      if (host && typeof id === "string" && host.showLocal(id)) hostChanged([]);
    })
  );
  subs.push(
    wpmu.events.on("cmcp.uiset", (id, key, value) => {
      if (host && typeof id === "string" && typeof key === "string") host.setUI(id, key, value);
    })
  );
  wpmu.gmcp.supports.add("Cobra 2");
  c.declare();
}
function stop() {
  for (const h of claims.splice(0)) wpmu.gmcp.release(h);
  for (const h of subs.splice(0)) wpmu.events.off(h);
  try {
    wpmu.gmcp.supports.remove("Cobra 2");
  } catch {
  }
  host?.unmount();
  core = null;
  view = null;
  host = null;
  hostCells = false;
}
function current() {
  return core;
}
export {
  Core,
  Model,
  THEME_NAMES,
  VERSION,
  checkPack,
  chooseSurface,
  clientInfo,
  current,
  effectiveLevel,
  fillTemplate,
  mergePatch,
  negotiate,
  start,
  stop,
  translate
};
