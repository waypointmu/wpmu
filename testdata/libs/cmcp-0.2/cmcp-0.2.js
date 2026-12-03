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
    const subs = Array.isArray(c.subscribe) ? c.subscribe.map((s) => s.pkg) : [];
    return [
      {
        key: String(c.key),
        ctx: Number(c.ctx),
        type: String(c.type),
        scope,
        surface: chooseSurface(t.presentation ?? ["screen"], this.surfaces),
        layout: c.layout || t.layout || "",
        priority: c.priority !== void 0 ? Number(c.priority) : t.priority ?? 50,
        subscribe: subs,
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
      this.stack = [...this.stack.filter((x) => x.key !== c.key), e];
      this.override.delete(String(c.key));
      acts.push("push:" + c.key);
    } else if (op === "pop") {
      const cur = this.stack.find((x) => x.key === m.key);
      if (cur === void 0 || cur.ctx !== Number(m.ctx)) return ["ignore_stale_pop"];
      this.lastRev = Number(m.rev);
      this.stack = this.stack.filter((x) => x.key !== m.key);
      this.override.delete(String(m.key));
      acts.push("pop:" + m.key);
    } else if (op === "set") {
      this.lastRev = Number(m.rev);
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
      this.stack = this.stack.filter((c) => sc !== void 0 && sc !== null && c.scope !== sc);
      acts.push("clear:" + (sc || "all"));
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
      this.data.set(pkg, m.d);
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
  if (l.order) out.order = l.order;
  if (l.cell) out.tui = layoutOf(l.cell, parentDir);
  if (l.gpu) out.gui = layoutOf(l.gpu, parentDir);
  return out;
}
function translate(root, prefix, dataPrefix, callback, supported) {
  const actions = /* @__PURE__ */ new Map();
  let n = 0;
  const scope = { $ui: `data:${dataPrefix}.ui`, $ctx: `data:${dataPrefix}.ctx` };
  const pick = (p) => {
    if (CORE_WIDGETS.has(p.widget) || p.widget in OPTIONAL_WIDGETS) return p.widget;
    for (const f of p.fallback ?? []) if (CORE_WIDGETS.has(f) || f in OPTIONAL_WIDGETS) return f;
    return null;
  };
  const conv = (p, parentDir) => {
    const id = `${prefix}${p.id ?? "n" + ++n}`;
    const kids = p.children ?? [];
    const dir = (p.layout?.dir === "column" ? "col" : p.layout?.dir) || "col";
    const children = kids.map((c) => conv(c, dir)).filter((c) => c !== null);
    const w = pick(p);
    if (w === null) {
      return children.length ? { id, widget: "box", layout: layoutOf(p.layout, parentDir), children } : null;
    }
    const isBox = w === "label" && kids.length > 0;
    const node = { id, widget: isBox ? "box" : w === "textport" ? "textport" : "cmcp." + w };
    if (!isBox && w !== "textport") {
      node.props = { ...p.props ?? {} };
      if (p.label) node.props.label = p.label;
    }
    const lay = layoutOf(p.layout, parentDir);
    if (Object.keys(lay).length) node.layout = lay;
    const bind = {};
    if (!isBox && w !== "textport") for (const [k, v] of Object.entries(p.bind ?? {})) bind[k] = "=cmcp:" + v;
    if (p.show_if) bind.show_if = "=cmcp:" + p.show_if;
    if (Object.keys(bind).length) {
      node.bind = bind;
      node.props = { ...node.props ?? {}, scope };
    }
    if (p.on && Object.keys(p.on).length && !isBox) {
      const on = {};
      const acts = {};
      for (const [ev, a] of Object.entries(p.on)) {
        on[ev] = { callback };
        acts[ev] = (Array.isArray(a) ? a : [a]).slice(0, 4);
      }
      node.on = on;
      actions.set(id, acts);
    }
    if (children.length) node.children = children;
    if (supported.size && !supported.has(node.widget) && !node.widget.startsWith("cmcp.")) return null;
    return node;
  };
  const r = conv(root, "col") ?? { id: prefix + "root", widget: "box" };
  return { root: r, actions };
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
    this.commandsComplete = true;
    this.commandParts = /* @__PURE__ */ new Map();
    this.commandPartsTotal = 1;
    this.packs = /* @__PURE__ */ new Map();
    // id -> entry (latest announced)
    this.packData = /* @__PURE__ */ new Map();
    // sha256 -> verified pack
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
      case "Cobra.Scope":
        return this.model.onScope(m);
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
    if (acts[0] === "apply_full" || acts[0] === "apply_delta") this.hooks.data(pkg);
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
  sendHello() {
    const i = this.info;
    const hello = {
      proto: 2,
      client: { name: i.name, version: i.version, kind: i.kind },
      max: 262144,
      widgets: i.widgets,
      audio: { play: false },
      packs: {
        formats: [1],
        inline: true,
        https: true,
        cache: [...this.packData.values()].slice(-16).map((p) => ({ id: p.id, version: p.version, sha256: this.shaOf(p) }))
      },
      defs: this.model.defs ? [{ id: this.model.defs.id, version: this.model.defs.version, sha256: this.model.defsSha }] : []
    };
    if (i.render) hello.render = i.render;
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
  /** Makes sure the pack with this id is held; fetches it lazily. Returns it when present. */
  pack(id) {
    const e = this.packs.get(id);
    if (!e) return void 0;
    const have = this.packData.get(e.sha256);
    if (have) return have;
    if (this.packWanted.has(e.sha256)) return void 0;
    this.packWanted.add(e.sha256);
    if (e.url) this.fetchPack(e);
    else this.send("Cobra.Pack.Get", { id: e.id, version: e.version, sha256: e.sha256 });
    return void 0;
  }
  fetchPack(e) {
    if (!e.url) return;
    this.hooks.notice("Downloading " + e.id + " pack...");
    wpmu.fetch(e.url, { sha256: e.sha256, maxSize: e.size || 1 << 20 }).then(
      (r) => this.packArrived(e.sha256, r.text),
      (err) => {
        this.packWanted.delete(e.sha256);
        this.hooks.notice("Could not download " + e.id + ": " + String(err) + ", using built-in");
      }
    );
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
    this.hooks.notice("Downloaded " + p.id);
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
    const msg = { id, cmd, args };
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

// cmcp-0.2/src/view.ts
var SCREEN = "cmcp";
var raw = () => wpmu.ui._raw;
var View = class {
  // per context key: a local "show" (06 6.9)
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
  }
  /** Brings the screen in line with the model after a control change. */
  render() {
    const m = this.core.model;
    const live = new Set(m.stack.map((e) => e.key));
    for (const [key, s] of this.shown) {
      const e = m.stack.find((x) => x.key === key);
      if (!live.has(key) || !e || e.ctx !== s.ctx || this.layoutName(e) !== s.layout || !this.isShownSurface(e)) this.drop(key);
    }
    const active = m.active();
    for (const e of m.stack) {
      if (!this.isShownSurface(e)) continue;
      if (e.surface === "screen" && e !== active) continue;
      if (!this.shown.has(e.key)) this.open(e, e === active);
    }
    const info2 = raw().wm.info();
    if (active && this.shown.has(active.key)) {
      if (info2.current !== SCREEN) {
        this.before = info2.current;
        raw().wm.show(SCREEN, "");
      }
    } else if (info2.current === SCREEN && this.before) {
      raw().wm.show(this.before, "");
    }
  }
  isShownSurface(e) {
    return e.surface !== "window";
  }
  layoutName(e) {
    return this.screenChoice.get(e.key) || this.core.model.layoutOf(e);
  }
  /** Resolves a layout name to a pack screen: "pack/screen", "by:<field>" or a bare screen name. */
  resolve(e, name) {
    const src = e.source;
    let want = name;
    if (want.startsWith("by:")) want = String(src[want.slice(3)] ?? "");
    const title = String(src.title ?? src.name ?? src.id ?? e.key);
    const ids = [...(this.core.model.defs?.layouts ?? []).map((l) => l.id), ...this.core.packs.keys()];
    let packId = "";
    let screen = want;
    if (want.includes("/")) [packId, screen] = want.split("/", 2);
    for (const id of packId ? [packId] : ids) {
      const p = this.core.pack(id);
      const s = p?.screens?.[screen];
      if (p && s) return { pack: p, root: screenRoot(s), title: String(s.title ?? title) };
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
      const t = translate(r.root, prefix, dataKey, this.cb(), /* @__PURE__ */ new Set());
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
    if (main) raw().wm.tile(SCREEN, "column", [w.id, info().console.id]);
    this.shown.set(e.key, { key: e.key, ctx: e.ctx, layout, window: w.id, tree: w.tree, actions, dataKey });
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
function setPath(o, path, v) {
  let cur = o;
  for (const k of path.slice(0, -1)) {
    if (cur[k] === null || typeof cur[k] !== "object") cur[k] = {};
    cur = cur[k];
  }
  cur[path[path.length - 1]] = v;
}

// cmcp-0.2/src/index.ts
var VERSION = "0.2.0";
var core = null;
var view = null;
var claims = [];
function clientInfo(display) {
  const front = String(display.Frontend || "headless");
  const kind = front === "gui" ? "gui" : front === "tui" ? "tty" : "headless";
  const surfaces = front === "gui" ? ["screen", "panel", "dock", "float"] : front === "tui" ? ["screen", "panel"] : ["screen"];
  const ci = { name: "WaypointMU", version: VERSION, kind, surfaces, widgets: front === "headless" ? {} : { ...OPTIONAL_WIDGETS } };
  if (front !== "headless") ci.render = { kind: front === "gui" ? "gpu" : "cell", fps: front === "gui" ? 60 : 10, surfaces };
  return ci;
}
function start() {
  let claimData = () => {
  };
  const c = new Core(clientInfo(wpmu.display()), {
    changed: () => {
      claimData();
      view.render();
    },
    data: () => view.publishData(),
    notice: (t) => {
      wpmu.log.info("cmcp: " + t);
      wpmu.events.raise("cmcp.notice", t);
    },
    event: (e) => {
      if (e.type === "alert" && typeof e.level === "string") {
        try {
          wpmu.ui._raw.wm.theme.state(e.level === "normal" || e.level === "green" ? "normal" : e.level);
        } catch {
        }
      }
      wpmu.events.raise("cmcp.event", e);
    },
    sound: (pkg, m) => wpmu.events.raise("cmcp.sound", pkg, m),
    echo: (t) => wpmu.events.raise("cmcp.echo", t),
    packReady: () => view.packReady()
  });
  core = c;
  view = new View(c);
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
    for (const pkg of Object.keys(c.model.defs?.packages ?? {})) {
      const top = [...claimed].some((p) => pkg === p || pkg.startsWith(p + "."));
      if (top || pending.has(pkg)) continue;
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
    handle(pkg, m);
    if (pkg.startsWith("Cobra.Defs") || pkg === "Cobra.Welcome" || pkg === "Cobra.Server") claimData();
  };
  wpmu.gmcp.supports.add("Cobra 2");
  c.declare();
}
function stop() {
  for (const h of claims.splice(0)) wpmu.gmcp.release(h);
  try {
    wpmu.gmcp.supports.remove("Cobra 2");
  } catch {
  }
  core = null;
  view = null;
}
function current() {
  return core;
}
export {
  Core,
  Model,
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
