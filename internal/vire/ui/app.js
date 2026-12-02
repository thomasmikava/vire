"use strict";

const $ = id => document.getElementById(id);
const SVGNS = "http://www.w3.org/2000/svg";
const staticReview = Boolean(window.VIRE_REVIEW);
const reloaded = performance.getEntriesByType("navigation")[0]?.type === "reload";
const keyPath = /^\/([a-f0-9]{36})\//;
const reviewPagePath = location.pathname.replace(keyPath, "/");
const reviewsHome = !staticReview && reviewPagePath === "/";
const reviewsRoot = staticReview ? null : reviewRootURL();
const reviewBase = reviewsRoot && new URL(reviewPagePath.slice(1), reviewsRoot);
const cleanReviewLinks = location.pathname === reviewPagePath;
const arr = value => value || [];
const KINDS = ["behavior", "decision", "data", "state", "architecture", "not-verified"];
const KIND_LABEL = { behavior: "Behavior", decision: "Decision", data: "Data", state: "State", architecture: "Architecture", "not-verified": "Not verified" };
const STATES = ["empty", "loading", "error", "no permission", "very long text", "many items", "narrow width", "other languages", "right-to-left"];
const PATH = {
  approve: "M4.5 10.5l3.6 3.6L15.5 6.5",
  question: "M7.2 7.4a2.9 2.9 0 1 1 4 2.7c-.8.4-1.2.9-1.2 1.8v.4M10 15.6v.1",
  change: "M12.6 4.4l3 3L7.3 15.7H4.3v-3z",
  flag: "M5 17.5V3M5 3.5h9.5l-2 3.6 2 3.6H5",
  clock: "M10 3a7 7 0 1 0 0 14a7 7 0 1 0 0-14M10 6.5V10l2.5 2",
  right: "M7.5 5l5 5-5 5",
  down: "M5 7.5l5 5 5-5",
  arrow: "M4 10h12M11 5l5 5-5 5",
  search: "M12.5 12.5 17 17M14 8.5a5.5 5.5 0 1 1-11 0 5.5 5.5 0 0 1 11 0Z",
  close: "M5 5l10 10M15 5 5 15",
  more: "M5 10h.01M10 10h.01M15 10h.01",
  trash: "M3 5.5h14M7.5 5.5v-2h5v2M5.5 5.5l.8 11h7.4l.8-11M8.5 9v4m3-4v4",
  edit: "M3.5 16.5l.8-3.8 9.2-9.2 3 3-9.2 9.2zM12 5l3 3",
  folder: "M2.5 5.5h5.3l1.6 2h8.1v8h-15z",
  summary: "M2 7.5h4.5v5H2zM13.5 3h4.5v5h-4.5zM13.5 12h4.5v5h-4.5zM6.5 10h3.5M10 5.5v9M10 5.5h3.5M10 14.5h3.5",
  full: "M3 8V3h5M17 8V3h-5M3 12v5h5M17 12v5h-5",
  exitFull: "M8 3v5H3M12 3v5h5M8 17v-5H3M12 17v-5h5",
  api: "M7 6l-4 4 4 4M13 6l4 4-4 4",
  data: "M4 5.5c0-1.4 2.7-2.5 6-2.5s6 1.1 6 2.5v9c0 1.4-2.7 2.5-6 2.5s-6-1.1-6-2.5zM4 5.5c0 1.4 2.7 2.5 6 2.5s6-1.1 6-2.5",
  message: "M3 5h14v9H8l-4 3v-3H3z",
  copy: "M7 7h10v10H7zM13 4V3H3v10h1",
  other: "M10 5v10M5 10h10",
  flow: "M3 6h6v8H3zM11 10h6M14 7l3 3-3 3",
  menu: "M4 6h12M4 10h12M4 14h12",
  swap: "M7 6l-4 4 4 4M13 6l4 4-4 4",
  sun: "M10 2v2m0 12v2M2 10h2m12 0h2M4.3 4.3l1.4 1.4m8.6 8.6 1.4 1.4m0-11.4-1.4 1.4m-8.6 8.6-1.4 1.4M13.5 10a3.5 3.5 0 1 1-7 0 3.5 3.5 0 0 1 7 0Z",
  moon: "M17 11.6A7.2 7.2 0 0 1 8.4 3a7.2 7.2 0 1 0 8.6 8.6Z"
};
const TONE = { approve: "var(--approval-fill)", question: "var(--question-fill)", change: "var(--change-fill)" };
const WORD = { approve: "Approved", question: "Question posted", change: "Change requested" };
const ACTION = { approve: "approve", question: "question", change: "suggest" };
const VERDICT = { approve: "approve", question: "question", suggest: "change" };
const STATUS_WORD = { new: "New", changed: "Changed", same: "Same" };
const EFFECT_WORD = { api: "API", data: "Data", message: "Message", other: "Effect" };

// Layout of the flow canvas, in CSS pixels.
const NODE_W = 160, PILL_W = 92, GAP = 96, MAIN_H = 124, SIDE_H = 110, ROW_GAP = 48, FLOW_PADDING = 28;
const PORT_OFFSETS = [0, -20, 20, -38, 38];
const TURN_COST = 48;
const FLOW_ZOOM_MIN = 80, FLOW_ZOOM_MAX = 200, FLOW_ZOOM_STEP = 10;
const FLOW_LABEL_GAP = 7;
const flowLabelLayouts = new WeakMap();

const S = {
  view: "summary", frame: new Map(), flowZoom: new Map(), mode: "pair", swipe: 50, showEarlier: false, details: false, railOpen: false,
  code: null, codeFile: null,
  compose: null, draft: "", marking: false, box: null, step: null, journey: null, full: false, sending: false, reopen: new Set()
};
let review, etag, planState, toastTimer;
let agentState = { listening: false };

function reviewRootURL() {
  const storageKey = "vire-page-key";
  let key = location.pathname.match(keyPath)?.[1];
  try {
    if (key) {
      localStorage.setItem(storageKey, key);
      const url = new URL(location.href);
      url.pathname = reviewPagePath;
      history.replaceState(history.state, "", url);
    } else {
      key = localStorage.getItem(storageKey);
    }
  } catch {
    // The full review URL works when browser storage is disabled.
  }
  return /^[a-f0-9]{36}$/.test(key) ? new URL(`/${key}/`, location.href) : null;
}

function reviewResource(path) {
  return reviewBase ? new URL(path, reviewBase) : path;
}

function el(tag, attrs, ...children) {
  const node = document.createElement(tag);
  setAttrs(node, attrs);
  append(node, children);
  return node;
}
function svg(tag, attrs, ...children) {
  const node = document.createElementNS(SVGNS, tag);
  setAttrs(node, attrs);
  append(node, children);
  return node;
}
function setAttrs(node, attrs) {
  for (const [key, value] of Object.entries(attrs || {})) {
    if (value === undefined || value === null || value === false) continue;
    if (key === "class") node.setAttribute("class", value);
    else if (key === "style") Object.assign(node.style, value);
    else if (key.startsWith("on")) node.addEventListener(key.slice(2), value);
    else node.setAttribute(key, value === true ? "" : value);
  }
}
function append(node, children) {
  for (const child of children.flat(Infinity)) {
    if (child === undefined || child === null || child === false || child === "" || child === 0) continue;
    node.append(child);
  }
}
function fill(node, ...children) {
  node.replaceChildren();
  append(node, children);
}
function icon(name, size = 16, width = 2, attrs) {
  return svg("svg", { width: size, height: size, viewBox: "0 0 20 20", fill: "none", stroke: "currentColor",
    "stroke-width": width, "stroke-linecap": "round", "stroke-linejoin": "round", "aria-hidden": "true", ...attrs },
  svg("path", { d: PATH[name] }));
}
const btn = (label, run, attrs) => el("button", { type: "button", class: "btn", ...attrs, onclick: run }, label);
const tag = (status, text) => el("span", { class: "tag " + status }, text || STATUS_WORD[status] || status);
const clamp = v => Math.min(1, Math.max(0, v));

function closeDialogButton(dialog, attrs) {
  return btn(icon("close", 18, 1.8), () => dialog.close(), {
    class: "btn icon dialog-close", "aria-label": "Close", title: "Close", autofocus: true, ...attrs
  });
}

function restoreDialogFocus(trigger) {
  const key = trigger.dataset.focus;
  const target = trigger.isConnected ? trigger : key && document.querySelector('[data-focus="' + CSS.escape(key) + '"]');
  (target || $("content")).focus({ preventScroll: true });
}

function initTheme() {
  const key = "vire-theme";
  const system = window.matchMedia("(prefers-color-scheme: dark)");
  const button = $("theme-toggle");
  const offline = location.protocol === "file:";
  let preference;
  try {
    // Live reviews use different local ports and share a host cookie.
    preference = offline ? localStorage.getItem(key) :
      document.cookie.match(/(?:^|;\s*)vire-theme=(light|dark)(?:;|$)/)?.[1];
  } catch {
    // The theme switch still works when browser storage is disabled.
  }
  const paint = () => {
    const theme = preference === "light" || preference === "dark" ? preference : system.matches ? "dark" : "light";
    document.documentElement.dataset.theme = theme;
    const dark = theme === "dark";
    const label = dark ? "Switch to light mode" : "Switch to dark mode";
    button.setAttribute("aria-label", label);
    button.title = label;
    button.replaceChildren(icon(dark ? "sun" : "moon", 16, 1.6));
  };
  button.addEventListener("click", () => {
    preference = document.documentElement.dataset.theme === "dark" ? "light" : "dark";
    paint();
    try {
      if (offline) localStorage.setItem(key, preference);
      else document.cookie = key + "=" + preference + "; Path=/; Max-Age=31536000; SameSite=Strict";
    } catch {
      // Persistence is optional when browser storage is disabled.
    }
  });
  system.addEventListener("change", paint);
  paint();
  button.hidden = false;
}

function toast(message) {
  $("toast").textContent = message;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { $("toast").textContent = ""; }, 4800);
}
async function post(path, body) {
  const response = await fetch(reviewResource(path), { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
  if (!response.ok) throw new Error((await response.text()) || response.statusText);
}
async function refresh() {
  const firstRender = !review;
  const res = await fetch(reviewResource("api"), { headers: etag ? { "If-None-Match": etag } : {} });
  let changed = false;
  if (res.ok) {
    etag = res.headers.get("ETag");
    review = await res.json();
    changed = true;
  } else if (res.status !== 304) throw new Error("The live review is unavailable.");
  const [plan, agent] = await Promise.all([fetch(reviewResource("plan")), fetch(reviewResource("agent"))]);
  if (plan.ok) {
    const next = await plan.json();
    if (JSON.stringify(next) !== JSON.stringify(planState)) { planState = next; changed = true; }
  }
  if (agent.ok) {
    const next = await agent.json();
    if (JSON.stringify(next) !== JSON.stringify(agentState)) { agentState = next; changed = true; }
  }
  if (changed) renderReviewUpdate();
  if (firstRender) revealInitialReviewLocation();
}

/* ---------- Review data ---------- */

const cards = () => arr(review.cards);
const cardById = id => cards().find(card => card.id === id);
const rank = card => { const i = KINDS.indexOf(card.kind); return i < 0 ? KINDS.length : i; };
const sortCards = list => list.slice().sort((a, b) => rank(a) - rank(b));
const isTodo = card => card.change !== "removed" && card.round > review.reviewedRound;
const todoCards = () => sortCards(cards().filter(isTodo));
const earlierCards = () => sortCards(cards().filter(card => !isTodo(card)));
const decidable = card => card && !staticReview && card.change !== "pending" && card.change !== "removed";
function undeclaredKeys() { return new Set(arr(review.undeclared).map(f => f.key)); }
function isUndeclared(card) { const keys = undeclaredKeys(); return keys.has(card.key) || keys.has(card.id); }

function evidenceFor(card) {
  const references = arr(card.scenarios);
  const rankOf = e => { const i = references.indexOf(e.scenario); return i < 0 ? references.length : i; };
  return arr(review.evidence).filter(e => arr(card.evidence).includes(e.id) || references.includes(e.scenario))
    .sort((a, b) => rankOf(a) - rankOf(b));
}
function sweepItems() {
  const linked = new Set(cards().flatMap(card => evidenceFor(card).map(e => e.id)));
  return arr(review.evidence).filter(e => e.sweep && !linked.has(e.id))
    .map(e => ({ id: "sweep:" + e.id, title: e.title, sweep: e }));
}
function itemById(id) {
  return cardById(id) || sweepItems().find(item => item.id === id);
}
function framesFor(item) {
  const frames = [];
  for (const e of item.sweep ? [item.sweep] : evidenceFor(item)) {
    if (e.text) frames.push({ kind: "http", key: e.id, e, title: e.title, label: e.text.label, before: e.text.before, after: e.text.after });
    arr(e.shots).forEach((shot, i) => frames.push({ kind: "shot", key: e.id + "#" + (i + 1), e, n: i + 1,
      title: shot.title || e.title, before: shot.before, after: shot.after, diff: shot.highlight, px: shot.changedPixels }));
    if (!e.text && !arr(e.shots).length) frames.push({ kind: "missing", key: e.id, e, title: e.title });
  }
  if (!frames.length && !item.sweep && arr(item.scenarios).length)
    frames.push({ kind: "missing", key: "none", title: "Not captured yet" });
  return frames;
}
function feedbackFor(card) { return arr(review.feedback).filter(f => f.card === card.id); }
function verdictOf(card, { includeReopened = false } = {}) {
  if (!card || !card.revision || (!includeReopened && S.reopen.has(card.id))) return null;
  const rows = feedbackFor(card).filter(f => f.revision === card.revision);
  const f = rows.findLast(row => row.action !== "question") || rows.at(-1);
  return f ? { kind: VERDICT[f.action] || "question", f } : null;
}
function questionStatus(question) {
  if (question.answer) return ["question-answered", "Answered"];
  if (agentState.answering === question.id) return ["", "Picked up by agent"];
  if (agentState.listening || agentState.answering || agentState.wake === "ready") return ["", "Queued"];
  if (agentState.wake === "waking") return ["", "Waking agent"];
  if (agentState.wake === "notified") return ["", "Agent notified"];
  return ["question-disconnected", agentState.wake === "failed" ? "Agent wake failed" : "No agent connected"];
}
function questionDeliveryHint() {
  if (agentState.listening || agentState.answering) return "Agent connected";
  if (agentState.reviewer === "queued" || agentState.reviewer === "preparing") return "The background reviewer will pick up questions after preparing the review.";
  return "Vire will notify the agent about new questions.";
}
function agentConnectionPrompt({ pending = 0, composing = false } = {}) {
  if (agentState.listening || agentState.answering || (agentState.wake && agentState.wake !== "failed")) return null;
  const preparationFailed = agentState.reviewer === "failed";
  const branch = JSON.stringify(review.branch);
  const prompt = preparationFailed ? "Continue the Vire review for branch " + branch +
    " in this repo. Use the Vire review skill to finish preparing the review and pick up saved questions." :
    "Connect to the Vire review for branch " + branch +
    " in this repo. Use the Vire review skill to pick up saved questions and listen for follow-ups.";
  const preview = el("p", { class: "agent-prompt-text" }, prompt);
  const details = composing && el("details", { class: "agent-prompt-preview" }, el("summary", {}, "View prompt"), preview);
  const copyLabel = [icon("copy", 16, 1.7), "Copy prompt"];
  let copyTimer;
  const action = btn(copyLabel, async () => {
    try {
      await navigator.clipboard.writeText(prompt);
      fill(action, icon("approve", 16), "Copied");
      clearTimeout(copyTimer);
      copyTimer = setTimeout(() => fill(action, copyLabel), 2500);
      toast("Prompt copied. Paste it into your AI chat.");
    } catch {
      if (details) details.open = true;
      const selection = document.getSelection();
      if (selection && preview.isConnected) {
        const range = document.createRange();
        range.selectNodeContents(preview);
        selection.removeAllRanges();
        selection.addRange(range);
        toast("Prompt selected. Use your keyboard to copy it.");
      } else {
        toast("Select the prompt to copy it.");
      }
    }
  }, { class: "btn big yellow", "data-focus": "copy-agent-prompt" });
  const lead = pending ? (pending === 1 ? "1 question is waiting. " : pending + " questions are waiting. ") :
    composing ? "Your question will be saved. " : "";
  const directions = composing ? "Paste the copied prompt into this project’s AI chat." :
    "Copy the prompt, then paste it into the AI chat for this project. Replies appear in Vire.";
  const title = preparationFailed ? "Background reviewer paused" : agentState.wake === "failed" ? "Reconnect your AI agent" : "Connect your AI agent";
  return el("section", { class: "agent-prompt" + (composing ? " compact" : ""), "aria-labelledby": "agent-prompt-title" },
    el("div", { class: "agent-prompt-heading" }, el("span", { class: "agent-prompt-icon" }, icon("message", 18, 1.8)),
      el("div", {}, el(pending || preparationFailed ? "h2" : "h3", { id: "agent-prompt-title" }, title),
        el("p", { id: composing ? "question-delivery" : null }, lead, directions))),
    action, details || preview);
}
function progress() {
  const list = todoCards().filter(card => card.change !== "pending");
  const reviewed = list.filter(card => verdictOf(card, { includeReopened: true }));
  return { total: list.length, done: reviewed.filter(card => !S.reopen.has(card.id)).length, started: reviewed.length > 0 };
}
function allItemIds() {
  return [...todoCards(), ...earlierCards(), ...sweepItems()].map(item => item.id);
}
function nextUndecided(fromId) {
  const ids = todoCards().filter(card => card.change !== "pending").map(card => card.id);
  const i = ids.indexOf(fromId);
  const rest = i < 0 ? ids : ids.slice(i + 1).concat(ids.slice(0, i));
  return rest.find(id => !verdictOf(cardById(id))) || null;
}
function nextItem(fromId) {
  const undecided = nextUndecided(fromId);
  if (undecided) return undecided;
  const ids = allItemIds();
  return ids.length ? ids[(ids.indexOf(fromId) + 1) % ids.length] : "summary";
}

/* ---------- Journeys: status and layout ---------- */

function journeys() {
  if (arr(review.journeys).length) return review.journeys;
  return arr(review.flows).map(mapJourney);
}
// Product maps (.vire/flows) have no main path, so the longest chain becomes one.
function mapJourney(flow) {
  const nodes = arr(flow.nodes), edges = arr(flow.edges);
  const out = id => edges.filter(e => e.from === id);
  let best = [];
  const walk = (id, path) => {
    if (path.length > best.length) best = path;
    for (const e of out(id)) if (!path.includes(e.to)) walk(e.to, [...path, e.to]);
  };
  for (const n of nodes) walk(n.id, [n.id]);
  const main = new Set(best.slice(1).map((to, i) => best[i] + ">" + to));
  return {
    id: "map:" + flow.id, title: flow.title, map: true,
    steps: nodes.map(n => ({ id: n.id, title: n.title, note: n.kind === "endpoint" ? "Endpoint" : "", new: n.new,
      cards: cards().filter(card => card.surface === n.id && card.change !== "removed").map(card => card.id) })),
    moves: edges.map(e => ({ from: e.from, to: e.to, label: e.trigger, main: main.has(e.from + ">" + e.to) }))
  };
}
function resolveShot(ref) {
  const at = ref.lastIndexOf("#");
  const scenario = ref.slice(0, at), n = Number(ref.slice(at + 1));
  const e = arr(review.evidence).find(x => x.scenario === scenario && x.status !== "unverified" && arr(x.shots).length >= n);
  const shot = e?.shots[n - 1];
  return shot?.before || shot?.after ? { ref, e, n, shot: { ...shot, title: shot.title || e.title } } : null;
}
// Vire decides how a step looks: New comes from the agent, Changed and Same from pixel diffs.
function stepInfo(j, step) {
  const shots = arr(step.shots).map(resolveShot).filter(Boolean);
  const effects = arr(j.effects).filter(e => e.step === step.id);
  const count = new Set([...arr(step.cards), ...effects.map(e => e.card)].filter(cardById)).size;
  const outcomes = effects.filter(e => !cardById(e.card)).length;
  const linked = Boolean(step.journey && journeys().some(x => x.id === step.journey));
  const reviewItems = count ? count + (count === 1 ? " review item" : " review items") : "";
  const otherOutcomes = outcomes ? outcomes + (outcomes === 1 ? " outcome" : " outcomes") : "";
  let status;
  if (step.new) status = "new";
  else if (shots.some(s => s.shot.changedPixels > 0)) status = "changed";
  else if (shots.length) status = "same";
  else if (arr(step.cards).length || effects.length) status = "changed";
  else status = "same";
  return { step, shots, effects, status, reviewItems, otherOutcomes, linked, noShot: !j.map && status !== "same" && !shots.length };
}

function layout(j) {
  const info = new Map(arr(j.steps).map(step => [step.id, stepInfo(j, step)]));
  const next = new Map(), prev = new Map();
  for (const m of arr(j.moves)) if (m.main) { next.set(m.from, m.to); prev.set(m.to, m.from); }
  const first = arr(j.steps).find(s => next.has(s.id) && !prev.has(s.id)) || j.steps[0];
  const chain = [];
  for (let id = first.id; id && !chain.includes(id); id = next.get(id)) chain.push(id);

  // Two or more unchanged steps in a row fold into one pill so the changes stand out.
  const foldable = id => {
    const i = info.get(id);
    return i.status === "same" && !i.effects.length && !arr(i.step.cards).length && !i.step.journey &&
      !arr(j.moves).some(m => !m.main && (m.from === id || m.to === id));
  };
  const nodes = [], owner = new Map(), byId = new Map(), cells = new Map();
  const cell = (r, c) => r + "," + c;
  const place = (node, row, col) => {
    Object.assign(node, { row, col });
    nodes.push(node);
    byId.set(node.id, node);
    cells.set(cell(row, col), "node");
  };
  for (let i = 0; i < chain.length;) {
    let k = i;
    while (k < chain.length && foldable(chain[k])) k++;
    if (k - i >= 2) {
      const members = chain.slice(i, k);
      const id = "fold:" + members[0];
      members.forEach(m => owner.set(m, id));
      place({ id, pill: true, members }, 0, nodes.length);
      i = k;
    } else {
      owner.set(chain[i], chain[i]);
      place({ id: chain[i], info: info.get(chain[i]) }, 0, nodes.length);
      i++;
    }
  }
  const lastRow = () => Math.max(0, ...nodes.map(n => n.row));
  // Side paths go in rows below, starting one column right of the step they leave.
  const branch = (id, from) => {
    const node = { id, info: info.get(id) };
    owner.set(id, id);
    if (from.row > 0 && !cells.has(cell(from.row, from.col + 1))) return place(node, from.row, from.col + 1);
    for (let r = from.row + 1; r <= lastRow() + 1; r++) {
      if (cells.has(cell(r, from.col + 1))) continue;
      let open = true;
      for (let k = from.row + 1; k <= r; k++) if (cells.get(cell(k, from.col)) === "node") open = false;
      if (!open) break;
      for (let k = from.row + 1; k <= r; k++) cells.set(cell(k, from.col), "line");
      return place(node, r, from.col + 1);
    }
    return place(node, lastRow() + 1, from.col + 1);
  };
  const moves = [];
  for (const m of arr(j.moves)) {
    const a = owner.get(m.from) || m.from, b = owner.get(m.to) || m.to;
    if (a !== b) moves.push({ ...m, a, b });
  }
  for (let grew = true; grew;) {
    grew = false;
    for (const m of moves) {
      m.a = owner.get(m.from) || m.from;
      m.b = owner.get(m.to) || m.to;
      if (byId.has(m.a) && !byId.has(m.b)) { branch(m.b, byId.get(m.a)); grew = true; }
    }
  }
  let col = 0, row = 0;
  for (const step of arr(j.steps)) {
    if (owner.has(step.id)) continue;
    if (!col) row = lastRow() + 1;
    owner.set(step.id, step.id);
    place({ id: step.id, info: info.get(step.id) }, row, col++);
  }
  for (const m of moves) { m.a = owner.get(m.from); m.b = owner.get(m.to); }

  const cols = Math.max(...nodes.map(n => n.col)) + 1;
  const colW = Array.from({ length: cols }, (_, c) => Math.max(PILL_W, ...nodes.filter(n => n.col === c).map(n => n.pill ? PILL_W : NODE_W)));
  const colX = [];
  let x = FLOW_PADDING;
  for (let c = 0; c < cols; c++) { colX.push(x); x += colW[c] + GAP; }
  const width = x - GAP + FLOW_PADDING;

  const rowHeights = Array.from({ length: lastRow() + 1 }, (_, r) => r === 0 ? MAIN_H : SIDE_H);
  const probes = [];
  for (const n of nodes) {
    if (n.pill) continue;
    n.content = flowNodeContent(n.info);
    probes.push([n, el("button", { class: "fnode", style: { width: NODE_W + "px" }, type: "button", tabindex: "-1" }, n.content)]);
  }
  const measure = el("div", { class: "flow-measurements", "aria-hidden": "true", inert: true }, probes.map(([, probe]) => probe));
  document.body.append(measure);
  for (const [n, probe] of probes) rowHeights[n.row] = Math.max(rowHeights[n.row], probe.offsetHeight + 1);
  measure.remove();
  let y = FLOW_PADDING;
  const rowY = rowHeights.map(h => { const top = y; y += h + ROW_GAP; return top; });
  const height = y - ROW_GAP + FLOW_PADDING;
  for (const n of nodes) {
    n.x = colX[n.col];
    n.w = n.pill ? PILL_W : NODE_W;
    n.h = n.pill ? 56 : rowHeights[n.row];
    n.y = rowY[n.row] + (rowHeights[n.row] - n.h) / 2;
  }

  const gutters = [9, width - 9];
  for (let c = 1; c < cols; c++) gutters.push(colX[c] - GAP * .25, colX[c] - GAP * .5, colX[c] - GAP * .75);
  const edges = [];
  const seen = new Set(), occupied = [];
  const horizontal = (n, side, offset = 0) => [n.x + (side > 0 ? n.w : 0), n.y + n.h / 2 + offset];
  const vertical = (n, side, offset = 0) => [n.x + n.w / 2 + offset, n.y + (side > 0 ? n.h : 0)];
  for (const m of [...moves.filter(m => m.main), ...moves.filter(m => !m.main)]) {
    if (m.a === m.b) continue;
    const id = JSON.stringify([m.a, m.b, m.label]);
    if (seen.has(id)) continue;
    seen.add(id);
    const a = byId.get(m.a), b = byId.get(m.b);
    let best, bestCost = Infinity;
    const consider = (points, portCost = 0) => {
      const pts = points.filter(([x, y], i) => !i || x !== points[i - 1][0] || y !== points[i - 1][1]);
      const segments = pts.slice(1).map((end, i) => flowSegment(pts[i], end));
      const len = s => s.hi - s.lo;
      let cost = segments.reduce((sum, s) => sum + len(s), portCost + (segments.length - 1) * TURN_COST);
      if (cost >= bestCost) return;
      for (const [i, s] of segments.entries()) {
        if (nodes.some(n => !(i === 0 && n === a) && !(i === segments.length - 1 && n === b) && segmentHitsNode(s, n))) return;
        // A crossing can be unavoidable, but following the same line hides direction.
        for (const other of occupied) {
          if (other.horizontal === s.horizontal) {
            if (Math.abs(s.track - other.track) < 12 && s.lo < other.hi && s.hi > other.lo) cost += 1600;
          } else if (s.lo < other.track && s.hi > other.track && other.lo < s.track && other.hi > s.track) cost += 120;
        }
      }
      if (cost >= bestCost) return;
      const longest = segments.reduce((best, s) => len(s) > len(best) ? s : best);
      const across = segments.filter(s => s.horizontal && len(s) >= 70).sort((p, q) => len(q) - len(p))[0];
      best = { pts, segments, label: flowLabelAnchor(across || longest) };
      bestCost = cost;
    };

    if (m.main) consider([horizontal(a, 1), horizontal(b, -1)]);
    if (!best || bestCost > GAP) {
      const right = Math.sign(b.col - a.col), down = Math.sign(b.row - a.row);
      for (const p of PORT_OFFSETS) {
        if (!down) consider([horizontal(a, right, p), horizontal(b, -right, p)], Math.abs(p));
        if (!right) consider([vertical(a, down, p), vertical(b, -down, p)], Math.abs(p));
        for (const q of PORT_OFFSETS) {
          const portCost = (Math.abs(p) + Math.abs(q)) * .4;
          if (down && right) {
            const start = down > 0 ? vertical(a, 1, p) : horizontal(a, right, p);
            const end = down > 0 ? horizontal(b, -right, q) : vertical(b, 1, q);
            consider([start, down > 0 ? [start[0], end[1]] : [end[0], start[1]], end], portCost);
          }
          for (const gutter of gutters) {
            const start = horizontal(a, Math.sign(gutter - a.x), p), end = horizontal(b, Math.sign(gutter - b.x), q);
            if (start[1] !== end[1]) consider([start, [gutter, start[1]], [gutter, end[1]], end], portCost);
          }
          // Leave each card above or below its row before using a column gutter.
          for (const side of [-1, 1]) {
            const start = vertical(a, side, p), end = vertical(b, down ? -side : side, q);
            const fromY = start[1] + side * 18, toY = end[1] + (down ? -side : side) * 18;
            if (fromY === toY) consider([start, [start[0], fromY], [end[0], toY], end], portCost);
            else for (const gutter of gutters) {
              consider([start, [start[0], fromY], [gutter, fromY], [gutter, toY], [end[0], toY], end], portCost);
            }
          }
        }
      }
    }
    occupied.push(...best.segments);
    const back = b.row < a.row || (b.row === a.row && b.col < a.col);
    edges.push({ a: m.a, b: m.b, label: m.label, main: m.main, pts: best.pts, lab: best.label, dashed: !m.main && back });
  }
  return { nodes, edges, segments: occupied, width, height, byId };
}

function flowSegment([x, y], [endX, endY]) {
  const horizontal = y === endY;
  const start = horizontal ? x : y, end = horizontal ? endX : endY;
  return { horizontal, track: horizontal ? y : x, lo: Math.min(start, end), hi: Math.max(start, end) };
}

function segmentHitsNode(s, node) {
  const margin = 6;
  const [x, y, w, h] = s.horizontal ? [node.x, node.y, node.w, node.h] : [node.y, node.x, node.h, node.w];
  return s.track > y - margin && s.track < y + h + margin && s.lo < x + w + margin && s.hi > x - margin;
}

function flowLabelAnchor(s) {
  const center = (s.lo + s.hi) / 2;
  return { x: s.horizontal ? center : s.track, y: s.horizontal ? s.track : center,
    horizontal: s.horizontal, w: s.horizontal ? Math.min(148, s.hi - s.lo - 2 * FLOW_LABEL_GAP) : 132 };
}

function edgeLabelPosition(anchor, w, h, reserved, segments, width, height) {
  const gap = FLOW_LABEL_GAP;
  const preferred = anchor.horizontal ? { x: anchor.x - w / 2, y: anchor.y - h - gap } : { x: anchor.x + gap, y: anchor.y - h / 2 };
  const opposite = anchor.horizontal ? { x: preferred.x, y: anchor.y + gap } : { x: anchor.x - w - gap, y: preferred.y };
  const xs = [preferred.x, opposite.x, 0, width - w];
  const ys = [preferred.y, opposite.y, 0, height - h];
  for (const box of reserved) {
    xs.push(box.x - w - gap, box.x + box.w + gap);
    ys.push(box.y - h - gap, box.y + box.h + gap);
  }
  const xLimit = Math.max(0, width - w);
  let best = { x: Math.max(0, Math.min(preferred.x, xLimit)), y: height + gap, w, h };
  let bestScore = Infinity;
  const distance = (x, y, point) => Math.abs(x - point.x) + Math.abs(y - point.y);
  for (const x of new Set(xs.map(x => Math.max(0, Math.min(x, xLimit))))) {
    for (const y of new Set(ys.map(y => Math.max(0, Math.min(y, height - h))))) {
      if (y + h > height) continue;
      const crossesEdge = anchor.horizontal ? y + h > anchor.y - gap && y < anchor.y + gap :
        x + w > anchor.x - gap && x < anchor.x + gap;
      if (crossesEdge) continue;
      let score = Math.min(distance(x, y, preferred), distance(x, y, opposite) + 1);
      if (score >= bestScore) continue;
      if (reserved.some(box => x < box.x + box.w + gap && x + w + gap > box.x &&
        y < box.y + box.h + gap && y + h + gap > box.y)) continue;
      const box = { x, y, w, h };
      if (segments.some(s => segmentHitsNode(s, box))) score += 100;
      if (score >= bestScore) continue;
      best = box;
      bestScore = score;
    }
  }
  return best;
}

function positionFlowLabels(board) {
  const canvas = board.firstElementChild;
  const layout = flowLabelLayouts.get(canvas);
  if (!layout?.labels.length) return;
  const { labels, leaders, lay } = layout;
  const sizes = labels.map(({ node, anchor, color }) => ({ node, anchor, color, w: node.offsetWidth, h: node.offsetHeight }));
  const reserved = [...lay.nodes];
  const leaderLines = [];
  let height = lay.height;
  for (const { node, anchor, color, w, h } of sizes) {
    const box = edgeLabelPosition(anchor, w, h, reserved, lay.segments, lay.width, height);
    node.style.left = box.x + "px";
    node.style.top = box.y + "px";
    reserved.push(box);
    if (box.y + h > height) height = box.y + h + FLOW_LABEL_GAP;
    const x = Math.max(box.x, Math.min(box.x + w, anchor.x));
    const y = Math.max(box.y, Math.min(box.y + h, anchor.y));
    if (Math.hypot(x - anchor.x, y - anchor.y) > FLOW_LABEL_GAP + 3)
      leaderLines.push(svg("line", { x1: anchor.x, y1: anchor.y, x2: x, y2: y, stroke: color, "stroke-dasharray": "2 2" }));
  }
  fill(leaders, leaderLines);
  canvas.style.height = height + "px";
  board.style.setProperty("--flow-canvas-height", height + "px");
}

const round1 = v => Math.round(v * 10) / 10;
// An orthogonal path with rounded corners and an arrowhead at the end.
function route(points) {
  const p = points.filter((pt, i) => i === 0 || pt[0] !== points[i - 1][0] || pt[1] !== points[i - 1][1]).map(pt => pt.slice());
  const n = p.length;
  const [ax, ay] = p[n - 2], [bx, by] = p[n - 1];
  const len = Math.hypot(bx - ax, by - ay) || 1, ux = (bx - ax) / len, uy = (by - ay) / len;
  p[n - 1] = [bx - ux * 7, by - uy * 7];
  let d = "M" + round1(p[0][0]) + " " + round1(p[0][1]);
  for (let i = 1; i < n - 1; i++) {
    const [px, py] = p[i - 1], [cx, cy] = p[i], [qx, qy] = p[i + 1];
    const l1 = Math.hypot(cx - px, cy - py) || 1, l2 = Math.hypot(qx - cx, qy - cy) || 1;
    const r = Math.min(12, l1 / 2, l2 / 2);
    d += " L" + round1(cx - (cx - px) / l1 * r) + " " + round1(cy - (cy - py) / l1 * r) + " Q" + round1(cx) + " " + round1(cy) +
      " " + round1(cx + (qx - cx) / l2 * r) + " " + round1(cy + (qy - cy) / l2 * r);
  }
  d += " L" + round1(p[n - 1][0]) + " " + round1(p[n - 1][1]);
  const hx = bx - ux * 8, hy = by - uy * 8;
  const head = "M" + round1(bx) + " " + round1(by) + " L" + round1(hx - uy * 4.5) + " " + round1(hy + ux * 4.5) +
    " L" + round1(hx + uy * 4.5) + " " + round1(hy - ux * 4.5) + "Z";
  return { d, head };
}

/* ---------- Rendering ---------- */

const DETAILS_ITEM_KEY = "vire-details:" + (reviewID || location.pathname) + ":";
const DETAILS_DEFAULT_KEY = "vire-details-default";
const unsavedDetails = new Map();

function readDetailsChoice(key) {
  if (unsavedDetails.has(key)) return unsavedDetails.get(key);
  try {
    const saved = localStorage.getItem(key);
    if (saved === "1" || saved === "0") return saved === "1";
  } catch { /* Optional browser storage. */ }
}

function detailsOpen(view, linked) {
  if (view === "summary") return false;
  if (linked === "1" || linked === "0") return linked === "1";
  return readDetailsChoice(DETAILS_ITEM_KEY + view) ?? readDetailsChoice(DETAILS_DEFAULT_KEY) ?? false;
}

function toggleDetails(itemID) {
  S.details = !S.details;
  for (const key of [DETAILS_ITEM_KEY + itemID, DETAILS_DEFAULT_KEY]) {
    try {
      localStorage.setItem(key, S.details ? "1" : "0");
      unsavedDetails.delete(key);
    } catch { unsavedDetails.set(key, S.details); }
  }
  render();
}

function readReviewLocation() {
  const params = new URLSearchParams(location.search);
  const view = params.get("item") || "summary";
  const mode = params.get("compare");
  const divider = Number(params.get("divider") || 50);
  const evidence = params.get("evidence");
  S.flowZoom.clear();
  for (const value of params.getAll("zoom")) {
    const at = value.lastIndexOf(":");
    const zoom = Number(value.slice(at + 1));
    if (at > 0 && Number.isInteger(zoom) && zoom >= FLOW_ZOOM_MIN && zoom <= FLOW_ZOOM_MAX) S.flowZoom.set(value.slice(0, at), zoom);
  }
  Object.assign(S, {
    view, journey: params.get("flow"), step: params.get("step"), full: params.get("expanded") === "1",
    code: ["all", "item"].includes(params.get("files")) ? params.get("files") : null, codeFile: params.get("file"),
    mode: mode === "swipe" || mode === "diff" ? mode : "pair",
    swipe: Number.isInteger(divider) && divider >= 0 && divider <= 100 ? divider : 50,
    showEarlier: params.get("earlier") === "1", details: detailsOpen(view, params.get("details")),
    compose: null, draft: "", marking: false, box: null, railOpen: false
  });
  if (view !== "summary") {
    if (evidence) S.frame.set(view, evidence);
    else S.frame.delete(view);
  }
}

function writeReviewLocation(method = "replaceState") {
  const url = new URL(location.href);
  const view = S.view !== "summary";
  const values = {
    item: view && S.view, flow: S.journey, step: S.step, expanded: S.full && "1",
    evidence: view && S.frame.get(S.view), compare: S.mode !== "pair" && S.mode,
    divider: S.swipe !== 50 && String(S.swipe), details: view && cardById(S.view) && (S.details ? "1" : "0"),
    earlier: S.showEarlier && "1",
    files: S.code, file: S.code && S.codeFile
  };
  for (const [name, value] of Object.entries(values)) {
    if (value) url.searchParams.set(name, value);
    else url.searchParams.delete(name);
  }
  url.searchParams.delete("zoom");
  for (const [id, level] of S.flowZoom) url.searchParams.append("zoom", id + ":" + level);
  if (url.href !== location.href) history[method](history.state, "", url);
}

function revealSelectedStep() {
  if (S.code || S.view !== "summary" || !S.journey) return;
  const target = S.step ? $(flowDetailsId(S.journey)) : $(flowId(S.journey));
  target?.scrollIntoView({ block: S.step ? "nearest" : "start", inline: "nearest" });
}

function scrollReviewToTop() {
  $("main").scrollTop = 0;
  window.scrollTo(0, 0);
}

function revealInitialReviewLocation() {
  if (reloaded && S.view === "summary" && !S.code) scrollReviewToTop();
  else revealSelectedStep();
}

let pendingReviewRender = false;

function renderReviewUpdate() {
  // Replacing a board during a gesture interrupts dragging or zooming.
  if (document.querySelector(".flow-body[data-pointer-active], .flow-body[data-zooming]")) pendingReviewRender = true;
  else render();
}

function render(historyMethod) {
  if (!review) return;
  pendingReviewRender = false;
  syncCodeIndex();
  const main = $("main");
  const codePosition = readCodePosition();
  const mainTop = main.scrollTop;
  const flowPositions = new Map(Array.from(main.querySelectorAll(".flow-body"), board =>
    [board.dataset.flow, { left: board.scrollLeft, top: board.scrollTop }]));
  const active = document.activeElement;
  const typing = active && active.id === "note" ? { start: active.selectionStart, end: active.selectionEnd } : null;
  const focusKey = active && active.dataset ? active.dataset.focus : null;
  const searchSelection = focusKey === "diff:page:search" ? [active.selectionStart, active.selectionEnd] : null;

  const content = $("content");
  const item = S.view === "summary" ? null : itemById(S.view);
  if (!item) S.view = "summary";
  if (staticReview) S.code = null;
  else if (S.code === "item" && (!item || item.sweep)) S.code = "all";
  renderTop();
  renderRail();
  content.classList.toggle("code-page", Boolean(S.code));
  if (S.code) {
    fill(content, renderCodePage(item));
    $("dock").hidden = true;
    restoreCodePosition(codePosition);
  } else {
    fill(content, ...[planBanner(), item ? renderItem(item) : renderSummary()].filter(Boolean));
    renderDock(item);
  }
  writeReviewLocation(historyMethod);

  const boards = main.querySelectorAll(".flow-body");
  for (const board of boards) positionFlowLabels(board);
  main.scrollTop = mainTop;
  for (const board of boards) {
    const position = flowPositions.get(board.dataset.flow);
    if (position) {
      board.scrollLeft = position.left;
      board.scrollTop = position.top;
    }
  }
  if (typing) {
    const note = $("note");
    if (note) { note.focus(); note.setSelectionRange(typing.start, typing.end); }
  } else if (focusKey) {
    const again = document.querySelector('[data-focus="' + CSS.escape(focusKey) + '"]');
    if (again) {
      again.focus({ preventScroll: true });
      if (searchSelection) again.setSelectionRange(...searchSelection);
    }
  }
  if ($("item-code-dialog").open) renderItemCodeModal();
}

function go(view) {
  Object.assign(S, { view, compose: null, draft: "", marking: false, box: null, details: detailsOpen(view), railOpen: false, code: null, codeFile: null });
  if (view === "summary") Object.assign(S, { journey: null, step: null, full: false });
  render("pushState");
  if (view === "summary") scrollReviewToTop();
  else $("main").scrollTop = 0;
  $("content").focus({ preventScroll: true });
}

function renderTop() {
  const branch = $("branch");
  branch.textContent = review.branch;
  branch.title = review.branch;
  const switcher = branch.closest("button");
  if (switcher) switcher.hidden = false;
  const top = $("top-actions");
  const { total, done } = progress();
  const parts = [btn([icon("menu", 16, 1.8), el("span", { class: "menu-label" }, "Changes")], () => { S.railOpen = !S.railOpen; render(); },
    { class: "btn menu-toggle", "aria-label": "Changes", title: "Changes", "aria-expanded": String(S.railOpen), "data-focus": "rail-toggle" })];
  if (!staticReview) parts.push(changedFilesButton(true));
  if (staticReview) parts.push(el("span", { class: "shared" }, "Shared copy · feedback is off"));
  else if (total) parts.push(el("span", { class: "hide-sm" }, done + " of " + total + " reviewed"),
    el("span", { class: "bar hide-sm", "aria-hidden": "true" }, el("span", { style: { width: Math.round(done / total * 100) + "%" } })));
  if (!staticReview && review.reviewedRound !== review.round)
    parts.push(btn("Finish round", finishRound, { class: "btn strong" + (total && done === total ? " yellow" : ""), "data-focus": "finish" }));
  fill(top, ...parts);
}

function reviewAccessPrompt() {
  return el("p", { class: "review-list-status" },
    "Run ", el("code", {}, "vire reviews"), " to open your reviews in this browser.");
}

function reviewListLink(entry) {
  const href = cleanReviewLinks ? entry.path.replace(keyPath, "/") : entry.path;
  return el("a", {
    href, "aria-current": location.pathname === href ? "page" : null,
    onclick: event => {
      if (location.pathname === href && !event.metaKey && !event.ctrlKey && !event.shiftKey && !event.altKey) {
        event.preventDefault();
        $("reviews-dialog").close();
      }
    }
  }, el("span", {}, entry.branch), !reviewsHome && icon("right", 15));
}

async function loadReviewList(target) {
  fill(target, el("p", { class: "review-list-status", role: "status" }, "Opening reviews…"));
  try {
    const response = reviewsRoot && await fetch(new URL("reviews", reviewsRoot));
    if (!response || (reviewsHome && response.status === 404)) {
      fill(target, reviewAccessPrompt());
      return;
    }
    if (!response.ok) throw new Error("Review list unavailable");
    const repositories = (await response.json()).filter(repo => reviewsHome || repo.reviews.length);
    if (!repositories.length) {
      fill(target, el("p", { class: "review-list-status" }, "Reviews appear here after you open them with Vire."));
      return;
    }
    const groups = repositories.map(repo => {
      const heading = el(reviewsHome ? "h2" : "h3", {}, repo.name);
      const header = reviewsHome ? el("div", { class: "review-group-header" }, heading,
        reviewActions(`repository-actions-${repo.id}`, `Repository actions for ${repo.name}`, [
          { label: "AI review instructions", symbol: "edit", run: () => editReviewInstructions(repo, target) },
          repo.reviews.length && { label: "Delete all reviews", symbol: "trash", run: () => confirmReviewDeletion(repo, null, target) }
        ].filter(Boolean))) : heading;
      const rows = repo.reviews.map(entry => el("li", {}, reviewListLink(entry), reviewsHome &&
        reviewActions("review-actions-" + entry.path.split("/").at(-2), `Review actions for ${entry.branch} in ${repo.name}`, [
          { label: "Delete", symbol: "trash", run: () => confirmReviewDeletion(repo, entry, target) }
        ])));
      return el("section", { class: "review-group" }, header,
        rows.length ? el("ul", {}, rows) : el("p", { class: "review-list-status" }, "No saved reviews."));
    });
    fill(target, groups);
  } catch {
    fill(target, el("p", { class: "review-list-status", role: "status" }, "Vire could not load the review list. Try again."));
  }
}

function reviewActions(id, label, actions) {
  const choices = actions.map(action => btn([icon(action.symbol, 16), action.label], () => {
    setOpen(false, true);
    action.run();
  }, { class: "review-action" + (action.symbol === "trash" ? " danger" : ""), role: "menuitem", tabindex: "-1" }));
  const menu = el("div", { class: "action-menu-options", role: "menu", "aria-label": label, hidden: true, id }, choices);
  const trigger = btn(icon("more", 18, 2.8), () => setOpen(menu.hidden, true), {
    class: "btn plain icon review-actions-trigger", title: label, "aria-label": label,
    "aria-haspopup": "menu", "aria-expanded": "false", "aria-controls": menu.id
  });
  const control = el("div", { class: "action-menu", ondismiss: () => setOpen(false), onfocusout: event => {
    if (!control.contains(event.relatedTarget)) setOpen(false);
  }, onkeydown: event => {
    if (event.key === "Escape" && !menu.hidden) {
      event.preventDefault();
      event.stopPropagation();
      setOpen(false, true);
    } else if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      const step = event.key === "ArrowDown" ? 1 : -1;
      const active = choices.indexOf(document.activeElement);
      const next = active < 0 ? (step === 1 ? 0 : choices.length - 1) : (active + step + choices.length) % choices.length;
      setOpen(true, false, next);
    }
  } }, trigger, menu);

  function setOpen(open, restoreFocus = false, index = 0) {
    menu.hidden = !open;
    trigger.setAttribute("aria-expanded", String(open));
    control.toggleAttribute("data-open", open);
    if (open) {
      menu.removeAttribute("data-above");
      menu.toggleAttribute("data-above", menu.getBoundingClientRect().bottom > $("main").getBoundingClientRect().bottom);
      choices[index].focus({ preventScroll: true });
    } else if (restoreFocus) {
      trigger.focus({ preventScroll: true });
    }
  }
  return control;
}

function repositoryResource(repo, action) {
  return new URL(`repository/${repo.id}/${action}`, reviewsRoot);
}

function confirmReviewDeletion(repo, entry, list) {
  const label = entry ? "Delete review" : "Delete all reviews";
  const description = entry
    ? ["This permanently removes the saved review, screenshots, feedback, and drafts for ", el("strong", {}, entry.branch), " in ", el("strong", {}, repo.name), "."]
    : ["This permanently removes all listed reviews for ", el("strong", {}, repo.name), ", including their screenshots, feedback, and drafts."];
  const dialog = el("dialog", { class: "delete-review-dialog", "aria-labelledby": "delete-review-title",
    "aria-describedby": "delete-review-description delete-review-scope" });
  const error = el("p", { class: "delete-review-error", role: "alert", hidden: true });
  const cancel = btn("Cancel", () => dialog.close(), { autofocus: true });
  const remove = btn(label, async () => {
    cancel.disabled = remove.disabled = true;
    remove.textContent = "Deleting…";
    error.hidden = true;
    try {
      await post(entry ? entry.path + "delete" : repositoryResource(repo, "delete-reviews"), {});
    } catch (failure) {
      error.textContent = failure.message.trim() || "Vire could not delete this review.";
      error.hidden = false;
      remove.textContent = label;
      cancel.disabled = remove.disabled = false;
      remove.focus();
      return;
    }
    dialog.close();
    $("content").focus({ preventScroll: true });
    await loadReviewList(list);
    toast(entry ? "Review deleted." : "All reviews deleted.");
  }, { class: "btn delete-review-confirm" });
  fill(dialog, el("h2", { id: "delete-review-title" }, label + "?"),
    el("p", { id: "delete-review-description" }, description),
    el("p", { id: "delete-review-scope" }, entry ? "You keep your Git branch and all changes in the repository."
      : "You keep your Git branches, repository changes, and AI review instructions."),
    error, el("div", { class: "review-dialog-actions" }, cancel, remove));
  dialog.addEventListener("close", () => dialog.remove(), { once: true });
  dialog.addEventListener("cancel", event => {
    if (remove.disabled) event.preventDefault();
  });
  document.body.append(dialog);
  dialog.showModal();
}

async function editReviewInstructions(repo, list) {
  const url = repositoryResource(repo, "instructions");
  const dialog = el("dialog", { class: "review-instructions-dialog", "aria-labelledby": "review-instructions-title" });
  const instructions = el("textarea", { "aria-label": "Instructions for AI reviewers", rows: "8", disabled: true });
  const error = el("p", { class: "review-instructions-error", role: "alert", hidden: true });
  const cancel = btn("Cancel", () => dialog.close());
  const save = btn("Save instructions", async () => {
    cancel.disabled = save.disabled = instructions.disabled = true;
    error.hidden = true;
    const value = instructions.value;
    try {
      await post(url, { instructions: value });
    } catch (failure) {
      error.textContent = failure.message.trim() || "Vire could not save the instructions.";
      error.hidden = false;
      cancel.disabled = save.disabled = instructions.disabled = false;
      instructions.focus();
      return;
    }
    dialog.close();
    if (!value.trim() && !repo.reviews.length) {
      $("content").focus({ preventScroll: true });
      await loadReviewList(list);
    }
    toast(value.trim() ? "AI review instructions saved." : "AI review instructions cleared.");
  }, { class: "btn yellow", disabled: true });
  fill(dialog, el("h2", { id: "review-instructions-title" }, "AI review instructions"),
    el("p", {}, "Guide AI reviewers on current and future reviews of ", el("strong", {}, repo.name), "."),
    instructions, error, el("div", { class: "review-dialog-actions" }, cancel, save));
  dialog.addEventListener("close", () => dialog.remove(), { once: true });
  dialog.addEventListener("cancel", event => {
    if (cancel.disabled) event.preventDefault();
  });
  document.body.append(dialog);
  dialog.showModal();
  try {
    const response = await fetch(url);
    if (!response.ok) throw new Error("Review instructions unavailable");
    const saved = await response.json();
    if (!dialog.open) return;
    instructions.value = saved.instructions;
    save.disabled = instructions.disabled = false;
    instructions.focus();
  } catch {
    error.textContent = "Vire could not load the AI review instructions.";
    error.hidden = false;
  }
}

function initReviewSwitcher() {
  const branch = $("branch"), dialog = $("reviews-dialog");
  const trigger = btn([], () => {
    dialog.showModal();
    loadReviewList($("review-switch-list"));
  }, { class: "branch-switch", "aria-haspopup": "dialog", "aria-controls": dialog.id, hidden: true });
  branch.before(trigger);
  trigger.append(branch, icon("down", 14));
  trigger.closest(".top").classList.add("live-review");
  $("reviews-title").after(closeDialogButton(dialog, { id: "reviews-close" }));
  dialog.addEventListener("close", () => restoreDialogFocus(trigger));
}

async function finishRound() {
  try {
    await post("round", {});
    S.reopen.clear();
    await refresh();
    toast("Round finished.");
  } catch (error) { toast(error.message); }
}

function ringFor(card) {
  const v = verdictOf(card);
  return el("span", { class: "ring", "aria-hidden": "true", style: v ? { borderColor: TONE[v.kind], background: TONE[v.kind] } : {} },
    v && icon(v.kind, 11, 2.8));
}
function rowNote(card) {
  if (card.change === "removed") return ["", "Removed"];
  if (card.change === "pending") return ["", "Waiting for an update"];
  if (isUndeclared(card)) return ["warn", "Not listed by the author"];
  if (card.change === "changed" && review.reviewedRound > 0 && card.round > review.reviewedRound) return ["moved", "Changed since your review"];
  const question = feedbackFor(card).findLast(f => f.action === "question" && f.revision === card.revision);
  if (question) return questionStatus(question);
  return null;
}
function railRow(item) {
  const card = item.sweep ? null : item;
  const v = card && verdictOf(card);
  const note = card && rowNote(card);
  return el("button", { type: "button", class: "row", "aria-current": String(!S.code && S.view === item.id), "data-focus": "row:" + item.id,
    "aria-label": item.title + ", " + (item.sweep ? "visual sweep" : v ? WORD[v.kind] : "not reviewed yet"), onclick: () => go(item.id) },
  card ? ringFor(card) : el("span", { class: "ring", "aria-hidden": "true" }),
  el("span", { class: "row-text" }, el("span", {}, item.title), note && el("span", { class: "row-note " + note[0] }, note[1])));
}
function renderRail() {
  const rail = $("rail");
  rail.classList.toggle("open", S.railOpen);
  const todo = todoCards(), earlier = [...earlierCards(), ...sweepItems()];
  const left = todo.filter(card => card.change !== "pending" && !verdictOf(card)).length;
  const showEarlier = S.showEarlier || !todo.length;
  fill(rail,
    el("div", { class: "rail-nav" },
      el("button", { type: "button", class: "row summary-row", "aria-current": String(!S.code && S.view === "summary"), "data-focus": "row:summary", onclick: () => go("summary") },
        icon("summary", 18, 1.6), "Summary"),
      !staticReview && changedFilesButton(false)),
    el("div", { class: "rail-head" }, el("span", {}, "To review"), el("span", { class: "mono" }, String(left))),
    todo.length ? todo.map(railRow) : el("p", { class: "rail-empty" }, "Nothing new to review."),
    earlier.length && el("button", { type: "button", class: "earlier", "aria-expanded": String(showEarlier), "data-focus": "earlier",
      onclick: () => { S.showEarlier = !showEarlier; render(); } },
    icon("right", 12, 2.2), el("span", { class: "grow" }, "Reviewed earlier"), el("span", { class: "mono" }, String(earlier.length))),
    showEarlier && earlier.map(railRow)
  );
}

function planBanner() {
  if (staticReview || !planState || !planState.id || planState.approved) return null;
  return el("section", { class: "plan", "aria-labelledby": "plan-title" },
    el("h2", { id: "plan-title" }, "Approve capture"),
    el("p", {}, "Vire runs the old and the new version in test environments to take screenshots. Check the plan before the agent starts."),
    el("dl", { class: "facts" }, Object.entries(planState.details || {}).flatMap(([key, value]) => [el("dt", {}, key), el("dd", {}, String(value))])),
    el("div", {}, btn("Approve this plan", async () => {
      try { await post("approve", { id: planState.id }); await refresh(); toast("Capture approved"); }
      catch (error) { toast(error.message); }
    }, { class: "btn light strong" })));
}

/* ---------- Summary ---------- */

function renderSummary() {
  const t = review.ticket || {};
  const c = review.commits || {};
  const list = journeys();
  const pending = arr(review.feedback).filter(f => f.action === "question" && !f.answer).length;
  for (const id of S.flowZoom.keys()) if (!list.some(j => j.id === id)) S.flowZoom.delete(id);
  if (!list.length) Object.assign(S, { journey: null, step: null, full: false });
  const intro = el("div", { class: "intro" },
    el("span", { class: "kicker" }, "Summary"),
    el("h1", {}, review.headline || (review.summary ? "What this branch changes" : "Preparing the review")),
    el("p", { class: review.summary ? "lead summary-description" : "lead" },
      review.summary || "The agent is still recording what this branch changes. This page updates on its own."),
    el("div", { class: "meta" },
      el("span", {}, t.found ? "Ticket · " + (t.title || t.reference) : "No ticket found"),
      c.mergeBase && el("span", { class: "mono", title: c.mergeBase + " → " + c.head }, c.mergeBase.slice(0, 7) + " → " + (c.head || "").slice(0, 7)),
      el("span", {}, "Round " + review.round)));
  const linked = new Set();
  for (const j of list) {
    for (const s of arr(j.steps)) arr(s.cards).forEach(id => linked.add(id));
    for (const e of arr(j.effects)) if (e.card) linked.add(e.card);
  }
  const others = sortCards(cards().filter(card => card.change !== "removed" && !linked.has(card.id)));
  const loose = arr(review.undeclared).filter(f => !cards().some(card => card.key === f.key || card.id === f.key));
  const tiles = [
    ...others.map(card => tile(card)),
    ...sweepItems().map(item => el("button", { type: "button", class: "tile changed", onclick: () => go(item.id) },
      el("span", { class: "tile-top" }, tag("changed", "Visual sweep")),
      el("span", { class: "tile-title" }, item.title), el("span", { class: "tile-sub" }, "Captured to catch side effects. Nothing to approve."))),
    ...loose.map(f => el("div", { class: "tile" },
      el("span", { class: "tile-top" }, el("span", { class: "flag" }, icon("flag", 12), "Not listed by the author")),
      el("span", { class: "tile-title" }, f.title), el("span", { class: "tile-sub" }, "Found in the diff. The agent has not described it yet.")))
  ];
  const preparing = agentState.reviewer === "queued" || agentState.reviewer === "preparing";
  return el("div", { class: "stack" }, intro,
    !staticReview && preparing && el("p", { class: "note", role: "status" }, icon("clock", 16), "A background reviewer is preparing this review. You can keep using your AI chat."),
    !staticReview && (pending || agentState.reviewer === "failed") && agentConnectionPrompt({ pending }),
    list.length && renderFlows(list),
    tiles.length && el("section", { class: "section", "aria-labelledby": "also" },
      el("span", { class: "kicker", id: "also" }, list.length ? "Also in this branch" : "Changes in this branch"),
      el("div", { class: "grid2" }, tiles)),
    renderStates());
}
function tile(card) {
  const status = card.change === "new" ? "new" : "changed";
  const sub = card.after || card.choice || card.stored || card.trigger || "";
  return el("button", { type: "button", class: "tile " + status, onclick: () => go(card.id) },
    el("span", { class: "tile-top" }, tag(status, KIND_LABEL[card.kind] || card.kind),
      isUndeclared(card) && el("span", { class: "flag" }, icon("flag", 12), "Not listed by the author")),
    el("span", { class: "tile-title" }, card.title), sub && el("span", { class: "tile-sub" }, sub));
}
function renderStates() {
  const rows = cards().filter(card => card.kind === "state" && card.change !== "removed");
  if (!rows.length) return null;
  return el("section", { class: "section", "aria-labelledby": "states" },
    el("span", { class: "kicker", id: "states" }, "States checked"),
    el("div", { class: "states" }, STATES.map(name => {
      const row = rows.find(card => card.state === name);
      const checked = row && row.checked && evidenceFor(row).some(e => e.status === "verified" && !e.flaky && arr(e.shots).length);
      return el("span", { class: "state" + (checked ? " checked" : ""), title: row && row.reason ? row.reason : null },
        checked ? icon("approve", 12, 2.4) : el("span", { "aria-hidden": "true" }, "–"), name,
        el("span", { class: "hide-sm", style: { position: "absolute", left: "-9999px" } }, checked ? " checked" : " not checked"));
    })));
}

const flowId = id => "flow-" + encodeURIComponent(id);
const flowDetailsId = id => "step-details-" + encodeURIComponent(id);
const flowStepTitleId = id => "step-title-" + encodeURIComponent(id);

function renderFlows(list) {
  const selected = S.journey ? list.find(j => j.id === S.journey) : list[0];
  if (!selected) Object.assign(S, { journey: null, step: null, full: false });
  else if (S.step || S.full) S.journey = selected.id;

  const legend = el("div", { class: "legend", role: "group", "aria-label": "Flow legend" },
    el("span", {}, el("i", { class: "new" }), "New"), el("span", {}, el("i", { class: "changed" }), "Changed"),
    el("span", {}, el("i"), "Same"), list.some(j => !j.map) && el("span", {}, el("i", { class: "none" }), "No screenshot"));
  return el("section", { class: "review-flows", "aria-label": "Flows" },
    !S.full && el("header", { class: "flow-section-head" }, el("h2", {}, "Flow"), legend),
    list.map(j => renderFlow(j, S.full && j === selected ? legend : null)));
}

function renderFlow(j, legend) {
  const active = S.journey === j.id;
  const lay = layout(j);
  if (active && S.step && !lay.byId.has(S.step)) S.step = null;
  const step = active ? S.step : null;
  const full = active && S.full;
  const board = renderFlowBoard(j, lay, step);
  const toggleFull = () => {
    Object.assign(S, { journey: j.id, step, full: !full });
    render();
    if (!S.full) {
      revealSelectedStep();
      $(flowId(j.id))?.querySelector(".flow-full-toggle")?.focus({ preventScroll: true });
    }
  };
  const head = el("figcaption", { class: "flow-head" },
    el("div", { class: "flow-caption" }, el("h3", { class: "flow-title", tabindex: "-1" }, j.title),
      j.role && el("span", { class: "hint" }, j.role)),
    legend,
    el("div", { class: "flow-controls" }, renderFlowZoom(j.id, board, full ? 125 : 100),
      btn(icon(full ? "exitFull" : "full", 16, 1.8), toggleFull,
        { class: "btn icon flow-full-toggle", "aria-pressed": String(full), "aria-label": full ? "Exit full screen" : "Full screen",
          title: full ? "Exit full screen" : "Full screen", "data-focus": "full:" + j.id })));
  return el("figure", { id: flowId(j.id), class: "flow" + (full ? " full" : ""), "aria-label": "Flow: " + j.title,
    inert: S.full && !full, onkeydown: event => { if (full && event.key === "Escape") toggleFull(); } },
  head, board, renderInspector(j, lay, step));
}

function renderFlowZoom(id, board, defaultZoom) {
  let level = S.flowZoom.get(id) ?? defaultZoom;
  let targetLevel = level;
  let zoomEndTimer, gestureScale;
  const canvas = board.firstElementChild;
  const zoomHint = "Hold Ctrl or Command and scroll, or pinch on your trackpad.";
  const focusKey = "zoom:" + encodeURIComponent(id) + ":";
  const zoomOut = btn("−", () => setZoom(level - FLOW_ZOOM_STEP),
    { class: "btn zoom-step", "aria-label": "Zoom out", title: "Zoom out", "data-focus": focusKey + "out" });
  const reset = btn("", () => setZoom(defaultZoom, true),
    { class: "btn zoom-reset", title: "Reset zoom. " + zoomHint, "aria-live": "polite", "data-focus": focusKey + "reset" });
  const zoomIn = btn("+", () => setZoom(level + FLOW_ZOOM_STEP),
    { class: "btn zoom-step", "aria-label": "Zoom in", title: "Zoom in", "data-focus": focusKey + "in" });

  function updateControls() {
    zoomOut.setAttribute("aria-disabled", String(level === FLOW_ZOOM_MIN));
    zoomIn.setAttribute("aria-disabled", String(level === FLOW_ZOOM_MAX));
    reset.textContent = level + "%";
    reset.setAttribute("aria-label", level + "% zoom. Reset zoom to " + defaultZoom + "%");
  }

  function setZoom(requested, restoring = false, pointer) {
    targetLevel = Math.max(FLOW_ZOOM_MIN, Math.min(FLOW_ZOOM_MAX, requested));
    const next = Math.round(targetLevel);
    if (next === level && !restoring) return;
    const before = canvas.getBoundingClientRect();
    const bounds = board.getBoundingClientRect();
    const clientX = pointer?.clientX, clientY = pointer?.clientY;
    const x = ((clientX ?? bounds.left + board.clientWidth / 2) - before.left) / before.width;
    const y = ((clientY ?? bounds.top + board.clientHeight / 2) - before.top) / before.height;
    level = next;
    if (restoring) S.flowZoom.delete(id);
    else S.flowZoom.set(id, level);
    canvas.style.zoom = level / 100;
    positionFlowLabels(board);
    const after = canvas.getBoundingClientRect();
    const nextBounds = board.getBoundingClientRect();
    board.scrollLeft += after.left + after.width * x - (clientX ?? nextBounds.left + board.clientWidth / 2);
    board.scrollTop += after.top + after.height * y - (clientY ?? nextBounds.top + board.clientHeight / 2);
    updateControls();
    if (!pointer) writeReviewLocation();
  }

  function finishZoomGesture() {
    clearTimeout(zoomEndTimer);
    delete board.dataset.zooming;
    if (!board.isConnected) return;
    writeReviewLocation();
    if (pendingReviewRender) renderReviewUpdate();
  }

  function zoomBy(scale, event) {
    board.dataset.zooming = "";
    setZoom(targetLevel * scale, false, event);
    // Persist once per scroll or pinch instead of updating the URL on every frame.
    clearTimeout(zoomEndTimer);
    zoomEndTimer = setTimeout(finishZoomGesture, 200);
  }

  board.addEventListener("wheel", event => {
    if (!event.ctrlKey && !event.metaKey) return;
    event.preventDefault();
    if (gestureScale !== undefined) return;
    const units = event.deltaMode === WheelEvent.DOM_DELTA_LINE ? 16
      : event.deltaMode === WheelEvent.DOM_DELTA_PAGE ? board.clientHeight : 1;
    // Desktop browsers also report trackpad pinches as Ctrl+wheel.
    // Cap each event so a coarse physical wheel still changes zoom gradually.
    const delta = Math.max(-18, Math.min(18, event.deltaY * units));
    if (delta) zoomBy(Math.exp(-delta / 100), event);
  }, { passive: false });

  // Safari also exposes native gesture events for trackpad pinches.
  board.addEventListener("gesturestart", event => {
    event.preventDefault();
    gestureScale = 1;
  }, { passive: false });
  board.addEventListener("gesturechange", event => {
    if (gestureScale === undefined || !Number.isFinite(event.scale) || event.scale <= 0) return;
    event.preventDefault();
    zoomBy(event.scale / gestureScale, event);
    gestureScale = event.scale;
  }, { passive: false });
  board.addEventListener("gestureend", event => {
    if (gestureScale === undefined) return;
    event.preventDefault();
    gestureScale = undefined;
    finishZoomGesture();
  }, { passive: false });

  canvas.style.zoom = level / 100;
  updateControls();
  return el("div", { class: "flow-zoom", role: "group", "aria-label": "Diagram zoom", "aria-description": zoomHint }, zoomOut, reset, zoomIn);
}

function selectFlow(id) {
  Object.assign(S, { journey: id, step: null });
  render("pushState");
  revealSelectedStep();
  $(flowId(id))?.querySelector(".flow-title")?.focus({ preventScroll: true });
}

function renderFlowBoard(j, lay, step) {
  const board = el("div", { class: "flow-body scroll", "data-flow": j.id }, renderCanvas(j, lay, step));
  board.style.setProperty("--flow-canvas-height", lay.height + "px");
  let drag = null;
  let dragged = false;
  const finish = event => {
    if (event.pointerId !== drag?.id) return;
    drag = null;
    delete board.dataset.pointerActive;
    board.classList.remove("panning");
    if (pendingReviewRender) requestAnimationFrame(() => { if (pendingReviewRender) renderReviewUpdate(); });
  };
  board.addEventListener("pointerdown", event => {
    dragged = false;
    if (event.pointerType !== "mouse" || event.button !== 0 ||
      (board.scrollWidth <= board.clientWidth && board.scrollHeight <= board.clientHeight)) return;
    const bounds = board.getBoundingClientRect();
    if (event.clientX - bounds.left >= board.clientWidth || event.clientY - bounds.top >= board.clientHeight) return;
    drag = { id: event.pointerId, x: event.clientX, y: event.clientY, left: board.scrollLeft, top: board.scrollTop };
    board.dataset.pointerActive = "";
  });
  board.addEventListener("pointermove", event => {
    if (event.pointerId !== drag?.id) return;
    if (!(event.buttons & 1)) return finish(event);
    const dx = event.clientX - drag.x;
    const dy = event.clientY - drag.y;
    if (!dragged) {
      if (Math.hypot(dx, dy) < 6) return;
      dragged = true;
      board.setPointerCapture(event.pointerId);
      board.classList.add("panning");
    }
    board.scrollLeft = drag.left - dx;
    board.scrollTop = drag.top - dy;
  });
  board.addEventListener("pointerup", finish);
  board.addEventListener("pointercancel", finish);
  board.addEventListener("lostpointercapture", finish);
  board.addEventListener("pointerleave", event => { if (!dragged) finish(event); });
  board.addEventListener("click", event => {
    if (!dragged || !event.detail) return;
    event.preventDefault();
    event.stopPropagation();
  }, true);
  return board;
}

function renderCanvas(j, lay, selectedStep) {
  const canvas = el("div", { class: "canvas", style: { width: lay.width + "px", height: lay.height + "px" } });
  const on = e => selectedStep && (e.a === selectedStep || e.b === selectedStep);
  const lines = svg("svg", { class: "edges", width: lay.width, height: lay.height, viewBox: "0 0 " + lay.width + " " + lay.height, "aria-hidden": "true" });
  for (const e of [...lay.edges.filter(x => !on(x)), ...lay.edges.filter(on)]) {
    const { d, head } = route(e.pts);
    const color = on(e) ? "var(--text)" : e.main ? "var(--edge-main)" : "var(--edge-secondary)";
    lines.append(svg("path", { d, fill: "none", stroke: color, "stroke-width": on(e) || e.main ? 2.2 : 1.5, "stroke-dasharray": e.dashed ? "4 4" : null,
      "stroke-linecap": "round", "stroke-linejoin": "round" }), svg("path", { d: head, fill: color }));
  }
  const leaders = svg("g", {});
  lines.append(leaders);
  canvas.append(lines);
  const labels = [];
  for (const e of lay.edges.filter(e => e.label).sort((a, b) => Number(Boolean(b.main)) - Number(Boolean(a.main)))) {
    const node = el("span", { class: "elabel" + (e.main ? " main" : "") + (on(e) ? " on" : ""), "aria-hidden": "true",
      style: { maxWidth: Math.min(lay.width, Math.max(60, e.lab.w)) + "px" } }, e.label);
    canvas.append(node);
    labels.push({ node, anchor: e.lab, color: on(e) ? "var(--text)" : "var(--edge-secondary)" });
  }
  flowLabelLayouts.set(canvas, { lay, labels, leaders });
  const titleOf = id => { const n = lay.byId.get(id); return n.pill ? n.members.map(m => stepTitle(j, m)).join(", ") : n.info.step.title; };
  for (const n of lay.nodes) {
    const outs = lay.edges.filter(e => e.a === n.id).map(e => (e.label ? e.label + " → " : "→ ") + titleOf(e.b));
    const i = n.info;
    const aria = [titleOf(n.id), n.pill ? "no change" : STATUS_WORD[i.status], i?.noShot && "no screenshot",
      i?.reviewItems, i?.otherOutcomes, i?.linked && "linked flow"].filter(Boolean).join(", ") +
      (outs.length ? ". Next: " + outs.join("; ") : "");
    const pick = event => {
      S.journey = j.id;
      S.step = selectedStep === n.id ? null : n.id;
      render("pushState");
      if (!S.step) return;
      if (event.detail === 0) $(flowStepTitleId(j.id))?.focus({ preventScroll: true });
      revealSelectedStep();
    };
    const style = { left: n.x + "px", top: n.y + "px", width: n.w + "px", height: n.h + "px" };
    const attrs = { type: "button", style, "aria-pressed": String(selectedStep === n.id), "aria-label": aria,
      "aria-controls": flowDetailsId(j.id), "data-focus": "node:" + encodeURIComponent(j.id) + ":" + n.id, onclick: pick };
    if (n.pill) {
      canvas.append(el("button", { ...attrs, class: "fnode pill same" },
      el("span", { class: "ftitle" }, n.members.length + " steps"), el("span", { class: "fcue" }, "No change")));
      continue;
    }
    canvas.append(el("button", { ...attrs, class: "fnode " + i.status + (i.noShot ? " noshot" : "") }, n.content));
  }
  return canvas;
}
function flowNodeContent({ status, step, reviewItems, otherOutcomes, linked }) {
  const cues = [reviewItems, otherOutcomes].filter(Boolean).map(text => el("span", { class: "fcue" }, text));
  if (linked) cues.push(el("span", { class: "fcue" }, icon("flow", 11, 2), "Flow"));
  return [tag(status), el("span", { class: "ftitle" }, step.title), cues.length && el("span", { class: "fcues" }, cues)];
}
function stepTitle(j, id) { const s = arr(j.steps).find(x => x.id === id); return s ? s.title : id; }

// Where in a card's frames a captured screenshot sits, so links open the right frame.
function cardForShot(s, preferred) {
  const candidates = [...arr(preferred).map(cardById).filter(Boolean), ...cards()];
  for (const card of candidates) {
    const frame = framesFor(card).find(f => f.kind === "shot" && f.e && f.e.id === s.e.id && f.n === s.n);
    if (frame) return { card, key: frame.key };
  }
  return null;
}
function openAt(id, key) {
  if (key) S.frame.set(id, key);
  else S.frame.delete(id);
  go(id);
}

function renderInspector(j, lay, stepId) {
  const n = stepId && lay.byId.get(stepId);
  const id = flowDetailsId(j.id);
  if (!n) return el("div", { class: "inspector", id }, el("p", { class: "empty" }, "Pick a step to preview it here."));
  const titleId = flowStepTitleId(j.id);
  const region = { class: "inspector open", id, "aria-labelledby": titleId };
  const heading = (status, title) => el("div", { class: "insp-title" },
    tag(status), el("h4", { id: titleId, tabindex: "-1" }, title));
  if (n.pill) {
    return el("section", region, el("div", { class: "insp" }, el("div", { class: "insp-body" },
      heading("same", n.members.map(m => stepTitle(j, m)).join(", ")),
      el("p", { class: "insp-text" }, "Nothing changed on these " + n.members.length + " steps. Vire folds them so the changes stand out."))));
  }
  const i = n.info, step = i.step;
  const first = i.shots[0];
  const text = step.note || { new: "This state is new in this branch.", changed: "This state looks different now.", same: "This state looks the same as before." }[i.status];
  const links = i.effects.map(e => {
    const card = e.card && cardById(e.card);
    return [EFFECT_WORD[e.kind] || "Effect", e.label, card ? () => openAt(card.id) : null];
  });
  for (const id of arr(step.cards)) {
    const card = cardById(id);
    if (!card) continue;
    const at = first && cardForShot(first, [id]);
    links.push([KIND_LABEL[card.kind] || card.kind, card.title, () => openAt(id, at?.card.id === id ? at.key : null)]);
  }
  for (const s of i.shots.slice(1)) {
    links.push(["Also seen", s.shot.title, event => showScreenshots(s.shot, event.currentTarget), s.ref]);
  }
  const linked = step.journey && journeys().find(x => x.id === step.journey);
  if (linked) links.push(["Flow", linked.title, () => selectFlow(linked.id)]);
  const own = arr(step.cards).map(cardById).find(Boolean);
  const shotAt = first && cardForShot(first, own ? [own.id] : []);
  const effectCard = i.effects.map(e => cardById(e.card)).find(Boolean);
  const target = own ? { card: own, key: shotAt?.card === own ? shotAt.key : null }
    : shotAt || (effectCard && { card: effectCard });
  return el("section", region, el("div", { class: "insp" },
    first && screenshotPreviews(first.shot, step.id, i.status === "new"),
    el("div", { class: "insp-body" },
      heading(i.status, step.title),
      el("p", { class: "insp-text" }, text + (i.noShot ? " Vire has no screenshot of it." : "")),
      links.length && el("div", { class: "links" }, links.map(([kind, label, run, shotRef]) => el(run ? "button" : "div",
        { class: "link", type: run ? "button" : null, onclick: run, "aria-haspopup": shotRef && "dialog",
          "data-focus": shotRef && "step-shot:" + step.id + ":" + shotRef },
        el("span", { class: "kind" }, kind), el("span", { class: "text" }, label),
        run && icon(shotRef ? "full" : "right", 14, 2, { stroke: "var(--muted)" }))))),
    target && btn(["Review this step", icon("arrow", 15)], () => openAt(target.card.id, target.key), { class: "btn strong" })));
}

function screenshotPreviews(frame, stepId, isNew) {
  const focusKey = "step-preview:" + stepId + ":";
  const preview = (side, label) => screenshotButton(frame, side, focusKey + side,
    "thumb" + (side === "after" ? " after" : ""),
    el("span", {}, label),
    el("span", { class: "thumb-image" }, el("img", { src: reviewResource(frame[side]), alt: "", loading: "lazy" }), screenshotExpandIcon()));
  return el("div", { class: "insp-preview" }, el("div", { class: "thumbs" },
    frame.before && preview("before", "Before"),
    frame.after && preview("after", isNew && !frame.before ? "New screen" : "After")),
    frame.before && frame.after && btn("Compare screenshots", event => showScreenshots(frame, event.currentTarget),
      { class: "btn plain compare-screenshots", "aria-haspopup": "dialog", "data-focus": focusKey + "compare" }));
}

/* ---------- Item ---------- */

function itemNotes(card) {
  const notes = [];
  if (card.change === "pending") notes.push(["", "clock", "The code behind this changed. Vire is waiting for the agent to describe it again."]);
  if (card.change === "removed") notes.push(["", "clock", "This change is no longer in the branch."]);
  if (isUndeclared(card)) notes.push(["warn", "flag", "The author didn't list this. A separate read of the diff found it."]);
  const older = feedbackFor(card).findLast(f => f.revision < card.revision && f.action === "suggest" && f.text);
  if (older) notes.push(["ask", VERDICT[older.action] || "question",
    "You asked for a change: “" + older.text + "” This has changed since."]);
  return notes;
}
function pairText(card) {
  if (card.before || card.after) return [["Before", card.before || "—"], ["Now", card.after || "—"]];
  if (card.case || card.choice) return [["Case", card.case || "—"], ["Chosen", card.choice || "—"]];
  if (card.existing || card.stored) return [["Existing", card.existing || "—"], ["Stored", card.stored || "—"]];
  if (card.state) return [["State", card.state], ["Result", card.checked ? "Checked" : card.reason || "Not checked"]];
  return [];
}
function detailRows(card) {
  const t = review.ticket || {};
  const notes = feedbackFor(card).filter(f => f.action !== "question");
  const sources = arr(card.sources).length ? sourceFileLinks(card) : null;
  return [
    ["Who", card.role], ["Where", card.surface], ["When", card.trigger],
    ["Checked", { verified: "Vire captured it", inferred: "Read from the code, not captured", unverified: "Not checked yet" }[card.status]],
    ["Label", card.label],
    ["Ticket", card.kind === "decision" ? (t.found ? (t.title || t.reference) + (t.title && t.reference ? " · " + t.reference : "") :
      "No ticket found" + (arr(t.searched).length ? ". Checked " + t.searched.join(", ") : "")) : null],
    ["Other options", arr(card.alternatives).join("; ")],
    ["Why", card.kind !== "state" ? card.reason : null],
    ["Migration", card.migration], ["Deletion and undo", card.deletion],
    ...arr(card.claims).map(claim => ["Claim", claim.text + " · " + claim.status]),
    ["Schema", card.schema && el("pre", { class: "code mono" }, card.schema)],
    ["Source files", sources?.list, sources?.menu],
    ["Your notes", notes.length && el("div", { class: "history" }, notes.map(f => el("div", {},
      el("strong", {}, WORD[VERDICT[f.action]] || f.action), f.revision !== card.revision ? " · earlier version" : "",
      f.text ? " · " + f.text : "", f.image && f.box && " · ",
      f.image && f.box && markedAreaButton(f, { style: { height: "28px", padding: "0 6px" } }))))]
  ].filter(([, value]) => value);
}
function markedAreaButton(f, attrs) {
  return btn("View marked area", event => showMark(f, event.currentTarget),
    { class: "btn plain", "aria-haspopup": "dialog", "aria-controls": "dialog", "data-focus": "mark:" + f.id, ...attrs });
}
function showMark(f, trigger) {
  const dialog = $("dialog");
  const box = el("div", { class: "box", style: { left: f.box.x * 100 + "%", top: f.box.y * 100 + "%", width: f.box.width * 100 + "%", height: f.box.height * 100 + "%" } });
  fill(dialog, el("header", { class: "dialog-header" }, el("h2", { id: "marked-area-title" }, "Marked area"), closeDialogButton(dialog)),
    el("div", { class: "dialog-body" },
      el("div", { class: "shot" }, el("img", { src: reviewResource(f.image), alt: "Screenshot with the marked area" }), box),
      f.text && el("p", {}, f.text)));
  dialog.addEventListener("close", () => restoreDialogFocus(trigger), { once: true });
  dialog.showModal();
}

function startQuestion() {
  Object.assign(S, { compose: "question", draft: "", marking: false, box: null });
  render();
  $("note").focus();
}

function renderConversation(card) {
  const questions = feedbackFor(card).filter(f => f.action === "question");
  const canAsk = decidable(card) && !S.compose;
  if (!questions.length && !(canAsk && verdictOf(card))) return null;
  return el("section", { class: "conversation", id: "conversation", "aria-labelledby": "conversation-title" },
    el("div", { class: "conversation-head" },
      el("h2", { id: "conversation-title" }, "Questions"),
      canAsk && btn(questions.length ? "Ask a follow-up" : "Ask a question", startQuestion,
        { class: "btn", "data-focus": "follow-up" })),
    S.compose !== "question" && agentConnectionPrompt(),
    questions.map(f => {
      const [status, label] = questionStatus(f);
      return el("div", { class: "conversation-turn" },
        el("div", { class: "conversation-meta" },
          el("strong", {}, "Reviewer"), f.revision !== card.revision && el("span", {}, "Earlier version"),
          el("span", { class: "conversation-status " + status, role: "status" }, label)),
        el("p", { class: "conversation-text" }, f.text),
        f.image && f.box && markedAreaButton(f),
        f.answer && el("div", { class: "conversation-answer" },
          el("strong", {}, "Agent"), el("p", { class: "conversation-text" }, f.answer.text)));
    }));
}

function renderItem(item) {
  const card = item.sweep ? null : item;
  const head = el("div", { class: "item-head" },
    card && itemNotes(card).map(([cls, name, text]) => el("p", { class: "note " + cls }, icon(name, 15, 1.8), text)),
    item.sweep && el("p", { class: "note" }, icon("clock", 15, 1.8), "Visual sweep: Vire captured this page to catch side effects. There is nothing to approve."),
    el("div", { class: "item-title" }, el("h1", {}, item.title), card && itemCodeButton(card)),
    card && pairText(card).length && el("dl", { class: "pair-text" }, pairText(card).map(([label, text], index) =>
      [el("dt", { class: index ? "now" : "" }, label), el("dd", { class: index ? "now" : "" }, text)])));
  const parts = [head, card && !staticReview && renderConversation(card)];
  const frames = framesFor(item);
  if (frames.length) parts.push(renderStage(item, frames));
  else S.frame.delete(item.id);
  if (card) {
    parts.push(el("div", { class: "details" },
      el("button", { type: "button", class: "disclose", "aria-expanded": String(S.details), "data-focus": "details",
        onclick: () => toggleDetails(card.id) }, icon("right", 12, 2.2), "Details"),
      S.details && el("dl", { class: "facts" }, detailRows(card).flatMap(([label, value, menu]) =>
        [el("dt", { class: menu && "detail-file-label" }, label, menu), el("dd", {}, value)]))));
  }
  return el("div", { class: "stack", style: { gap: "22px" } }, parts);
}

function renderStage(item, frames) {
  const f = currentFrame(item, frames);
  const index = frames.indexOf(f);
  S.frame.set(item.id, f.key);
  const setFrame = i => { S.frame.set(item.id, frames[i].key); S.box = S.box && S.box.key === frames[i].key ? S.box : null; render(); };
  const isShot = f.kind === "shot" && Boolean(f.before || f.after);
  const can = { pair: true, swipe: isShot && Boolean(f.before && f.after), diff: isShot && Boolean(f.diff) };
  const mode = S.marking ? "pair" : can[S.mode] ? S.mode : "pair";
  const title = frames.length > 1 ? el("label", { class: "frame-picker" }, "Evidence",
    el("select", { "data-focus": "frame-picker", onchange: event => setFrame(event.currentTarget.selectedIndex) },
      frames.map((frame, i) => el("option", { selected: i === index }, (i + 1) + ". " + frame.title)))) : f.title;
  const head = el("div", { class: "stage-head" },
    el("div", { class: "frame-title" }, title,
      f.kind === "shot" && f.px === 0 && el("span", { class: "muted" }, "No change"),
      f.kind === "http" && f.label && el("span", { class: "muted" }, f.label)),
    el("div", { class: "grow" }),
    isShot && el("div", { class: "tabs", role: "group", "aria-label": "How to compare" },
      [["pair", "Side by side"], ["swipe", "Swipe"], ["diff", "Pixel diff"]].map(([key, label]) => el("button", { type: "button", class: "seg",
        "aria-pressed": String(mode === key), disabled: !can[key], "data-focus": "mode:" + key,
        onclick: () => { S.mode = key; S.marking = false; render(); } }, label))),
    isShot && !S.marking && btn([icon("full", 15), "Enlarge"], event => showScreenshots(f, event.currentTarget),
      { class: "btn", "aria-haspopup": "dialog", "data-focus": "stage-preview:" + f.key }));
  let body;
  if (f.kind === "http") body = el("div", { class: "code-pair" },
    el("div", {}, "Before", el("pre", { class: "code mono scroll" }, f.before || "")),
    el("div", { class: "after" }, "After", el("pre", { class: "code mono now scroll" }, f.after || "")));
  else if (!isShot) body = el("div", { class: "shot missing" }, f.e && f.e.problem ? f.e.problem : "Vire has not captured this yet.");
  else if (mode === "swipe") body = swipeView(f);
  else if (mode === "diff") body = el("div", { class: "solo" },
    el("div", { class: "shot" }, shotImg(f.diff, "After, with changed pixels in pink: " + f.title)),
    el("p", { class: "px" }, el("i", { "aria-hidden": "true" }), f.px ? f.px.toLocaleString("en-US") + " pixels changed" : "No pixels changed"));
  else body = pairView(f);
  const notes = [
    f.e && f.e.problem && isShot && el("p", { class: "stage-note warn" }, f.e.problem),
    f.e && f.e.flaky && el("p", { class: "stage-note warn" }, "Captures of this differed between runs, so treat it as unsure.")
  ];
  return el("section", { class: "stage", "aria-label": "What Vire captured" }, head, el("div", { class: "stage-in" }, body, notes));
}
function shotImg(src, alt, attrs) {
  const img = el("img", { src: reviewResource(src), alt, draggable: "false", ...attrs });
  img.addEventListener("load", () => {
    if (img.naturalHeight > img.naturalWidth * 1.2 && img.parentElement) img.parentElement.classList.add("portrait");
  });
  return img;
}
function screenshotExpandIcon() {
  return el("span", { class: "screenshot-expand" }, icon("full", 15));
}
function screenshotButton(frame, side, focusKey, className, ...children) {
  return btn(children, event => showScreenshots(frame, event.currentTarget, side), {
    class: className, "aria-label": "Open " + side + " screenshot", "aria-haspopup": "dialog", "data-focus": focusKey
  });
}
function showScreenshots(frame, trigger, initialView = "compare") {
  const dialog = $("screenshot-dialog");
  const sides = [["before", "Before", "ArrowLeft"], ["after", "After", "ArrowRight"]].filter(([key]) => frame[key]);
  const images = el("div", { class: "screenshot-images" }, sides.map(([key, label]) =>
    el("figure", { "data-side": key }, el("figcaption", {}, label), el("img", { src: reviewResource(frame[key]), alt: label + ": " + frame.title }))));
  let currentView;
  const controls = sides.length === 2 ? el("div", { class: "tabs", role: "group", "aria-label": "Screenshot view" },
    [...sides, ["compare", "Compare"]].map(([key, label, shortcut]) => btn(label, () => selectView(key), {
      class: "seg", "data-view": key, "aria-keyshortcuts": shortcut,
      title: shortcut && label + (key === "before" ? " (←)" : " (→)")
    }))) : null;
  const flip = controls && btn("Flip", () => selectView(currentView === "before" ? "after" : "before"),
    { class: "btn strong", "aria-label": "Flip between before and after", title: "Flip between before and after" });
  const viewStatus = controls && el("span", { class: "visually-hidden", role: "status" });
  function selectView(view) {
    const scrollTop = currentView && currentView !== "compare" && view !== "compare" ? dialog.scrollTop : 0;
    currentView = view;
    images.classList.toggle("compare", view === "compare");
    for (const figure of images.children) figure.hidden = view !== "compare" && figure.dataset.side !== view;
    if (controls) for (const button of controls.children) button.setAttribute("aria-pressed", String(button.dataset.view === view));
    if (viewStatus) viewStatus.textContent = { before: "Showing before", after: "Showing after", compare: "Showing before and after" }[view];
    dialog.scrollTop = scrollTop;
  }
  const switchWithArrow = event => {
    if (!dialog.open || event.defaultPrevented || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
    const side = sides.find(([, , shortcut]) => event.key === shortcut);
    if (!side) return;
    event.preventDefault();
    if (currentView !== side[0]) selectView(side[0]);
  };
  fill(dialog, el("div", { class: "screenshot-head" }, el("h2", { id: "screenshot-title" }, frame.title),
    controls && el("div", { class: "screenshot-tools" }, controls, flip),
    closeDialogButton(dialog)), images, viewStatus);
  selectView(sides.length === 1 ? sides[0][0] : initialView);
  dialog.addEventListener("close", () => {
    document.removeEventListener("keydown", switchWithArrow);
    restoreDialogFocus(trigger);
  }, { once: true });
  dialog.showModal();
  if (controls) document.addEventListener("keydown", switchWithArrow);
}
function pairView(f) {
  const open = side => screenshotButton(f, side, "frame-preview:" + f.key + ":" + side,
    "shot shot-button", shotImg(f[side], ""), screenshotExpandIcon());
  const after = f.after && (S.marking ? el("div", { class: "shot" }, shotImg(f.after, "After: " + f.title)) : open("after"));
  if (after) markable(after, f);
  return el("div", { class: "pair" },
    el("figure", {}, el("figcaption", {}, "Before"),
      f.before ? open("before") : el("div", { class: "shot missing" }, "Not on the old version")),
    el("figure", {}, el("figcaption", { class: "after" }, "After", S.marking && el("span", { class: "mark-hint" }, "Drag to mark an area")),
      after || el("div", { class: "shot missing" }, "No after screenshot")));
}
function markable(container, frame) {
  const box = el("div", { class: "box", hidden: true });
  container.append(box);
  const paint = b => {
    box.hidden = !b;
    if (b) Object.assign(box.style, { left: b.x * 100 + "%", top: b.y * 100 + "%", width: b.width * 100 + "%", height: b.height * 100 + "%" });
  };
  paint(S.box && S.box.key === frame.key ? S.box : null);
  if (!S.marking) return;
  container.classList.add("marking");
  let start = null;
  const point = event => {
    const r = container.getBoundingClientRect();
    return { x: clamp((event.clientX - r.left) / r.width), y: clamp((event.clientY - r.top) / r.height) };
  };
  const rect = (a, b) => ({ x: Math.min(a.x, b.x), y: Math.min(a.y, b.y), width: Math.abs(a.x - b.x), height: Math.abs(a.y - b.y) });
  container.addEventListener("pointerdown", event => { event.preventDefault(); container.setPointerCapture(event.pointerId); start = point(event); });
  container.addEventListener("pointermove", event => { if (start) paint(rect(start, point(event))); });
  container.addEventListener("pointerup", event => {
    if (!start) return;
    const b = rect(start, point(event));
    start = null;
    if (b.width > 0.015 && b.height > 0.015) {
      S.box = { ...b, key: frame.key, image: frame.after };
      S.marking = false;
      render();
    } else paint(S.box && S.box.key === frame.key ? S.box : null);
  });
  container.addEventListener("pointercancel", () => { start = null; });
}
function swipeView(f) {
  const over = shotImg(f.after, "After: " + f.title, { class: "over" });
  const handle = el("div", { class: "handle", "aria-hidden": "true" }, el("span", {}, icon("swap", 14, 2.2)));
  const range = el("input", { type: "range", min: 0, max: 100, value: S.swipe, class: "range", "aria-label": "Move the divider between before and after" });
  const set = v => {
    S.swipe = Math.round(v);
    over.style.clipPath = "inset(0 0 0 " + S.swipe + "%)";
    handle.style.left = S.swipe + "%";
    range.value = S.swipe;
  };
  const wrap = el("div", { class: "shot swipe" }, shotImg(f.before, "Before: " + f.title), over, handle,
    el("span", { class: "badge left" }, "Before"), el("span", { class: "badge right" }, "After"));
  const at = event => { const r = wrap.getBoundingClientRect(); set(clamp((event.clientX - r.left) / r.width) * 100); };
  wrap.addEventListener("pointerdown", event => { wrap.setPointerCapture(event.pointerId); at(event); });
  wrap.addEventListener("pointermove", event => { if (event.buttons) at(event); });
  wrap.addEventListener("pointerup", () => writeReviewLocation());
  wrap.addEventListener("pointercancel", () => writeReviewLocation());
  range.addEventListener("input", () => set(Number(range.value)));
  range.addEventListener("change", () => writeReviewLocation());
  set(S.swipe);
  return el("div", { class: "solo" }, wrap, range);
}

/* ---------- Dock ---------- */

function currentFrame(item, frames = framesFor(item)) {
  return frames.find(frame => frame.key === S.frame.get(item.id)) || frames[0];
}
async function decide(card, kind, text) {
  if (S.sending) return;
  const body = { card: card.id, revision: card.revision, action: ACTION[kind], text: text || "" };
  const frame = currentFrame(card);
  if (kind !== "approve" && S.box && frame && S.box.key === frame.key) {
    body.image = S.box.image;
    body.box = { x: S.box.x, y: S.box.y, width: S.box.width, height: S.box.height };
  }
  S.sending = true;
  try {
    await post("feedback", body);
  } catch (error) {
    toast(error.message);
    return;
  } finally { S.sending = false; }
  try {
    S.reopen.delete(card.id);
    const isCurrent = S.view === card.id;
    if (isCurrent) Object.assign(S, { compose: null, draft: "", marking: false, box: null });
    await refresh();
    if (!isCurrent || S.view !== card.id) return;
    if (kind === "question") {
      $("conversation")?.scrollIntoView({ block: "nearest" });
      return;
    }
    const next = nextUndecided(card.id);
    if (next) go(next);
    else render();
  } catch (error) { render(); toast("Feedback saved. Refresh the review to see it."); }
}

function renderDock(item) {
  const dock = $("dock");
  const { total, done, started } = progress();
  const allDone = total > 0 && done === total;
  const finish = !staticReview && review.reviewedRound !== review.round;
  let row;
  if (!item) {
    const firstId = nextUndecided(null) || (staticReview && todoCards()[0]?.id);
    row = el("div", { class: "dock-row" },
      firstId ? btn([started ? "Continue review" : "Start review", icon("arrow", 16)], () => go(firstId),
        { class: "btn big light", "data-focus": "start" })
        : finish && btn("Finish round", finishRound, { class: "btn big yellow" }),
      el("span", { class: "dock-text" }, total - done ? (total - done) + (total - done === 1 ? " change" : " changes") + " to review" :
        total ? "You reviewed every change." : "Nothing new to review."));
  } else if (!decidable(item.sweep ? null : item)) {
    row = el("div", { class: "dock-row" },
      el("span", { class: "dock-text fill" }, staticReview ? "This is a shared copy, so feedback is off." :
        item.sweep ? "Nothing to approve here." : "You can't respond to this change right now."),
      btn(["Next", icon("right", 15)], () => go(nextItem(item.id)), { "data-focus": "next-item" }));
  } else if (S.compose) {
    const question = S.compose === "question";
    const connection = question && agentConnectionPrompt({ composing: true });
    const color = question ? "var(--question)" : "var(--change)";
    const fillColor = question ? TONE.question : TONE.change;
    const frame = currentFrame(item);
    const canMark = frame && frame.kind === "shot" && frame.after;
    const marked = S.box && frame && S.box.key === frame.key;
    const note = el("textarea", { id: "note", rows: 2, maxlength: 8000, "aria-describedby": question ? "question-delivery" : null,
      placeholder: question ? "What do you want to know?" : "What should change?" });
    note.value = S.draft;
    const send = btn("Send", () => { if (S.draft.trim()) decide(item, S.compose, S.draft.trim()); },
      { class: "btn strong", disabled: !S.draft.trim(), style: { background: fillColor, borderColor: fillColor, color: "var(--on-solid)" } });
    note.addEventListener("input", () => { S.draft = note.value; send.disabled = !S.draft.trim(); });
    row = el("div", { class: "compose" },
      el("label", { for: "note", style: { color } }, question ? "Ask a question" : "Request a change"),
      connection || (question && el("p", { id: "question-delivery", class: "dock-text" }, questionDeliveryHint())), note,
      el("div", { class: "dock-row" },
        canMark && btn([svg("svg", { width: 15, height: 15, viewBox: "0 0 20 20", fill: "none", stroke: "currentColor", "stroke-width": 1.7, "aria-hidden": "true" },
          svg("rect", { x: 3, y: 3, width: 14, height: 14, rx: 2, "stroke-dasharray": "3 2.6" })),
        S.marking ? "Drag on the After image" : marked ? "Clear the marked area" : "Mark an area"], () => {
          if (marked) S.box = null; else S.marking = !S.marking;
          S.mode = "pair";
          render();
        }, { "aria-pressed": String(S.marking), "data-focus": "mark", style: S.marking || marked ? { borderColor: "var(--question)", color: "var(--question)" } : {} }),
        el("div", { class: "grow" }),
        btn("Cancel", () => { Object.assign(S, { compose: null, draft: "", marking: false, box: null }); render(); }, { "data-focus": "cancel" }),
        send));
  } else {
    const v = verdictOf(item);
    if (v) {
      const [status, label] = v.kind === "question" ? questionStatus(v.f) : ["", v.f.text ? "“" + v.f.text + "”" : "Saved."];
      row = el("div", { class: "dock-row" },
        el("span", { class: "verdict" }, el("span", { class: "verdict-dot", "aria-hidden": "true", style: { background: TONE[v.kind] } }, icon(v.kind, 12, 2.6)), WORD[v.kind]),
        el("span", { class: "dock-text fill " + status }, label),
        btn("Change my call", () => { S.reopen.add(item.id); render(); }, { class: "btn plain", "data-focus": "undo" }),
        allDone && finish ? btn("Finish round", finishRound, { class: "btn yellow" })
          : btn(["Next", icon("right", 15)], () => go(nextItem(item.id)), { "data-focus": "next-item" }));
    } else {
      row = el("div", { class: "dock-row" },
        btn([icon("approve", 16, 2.4), "Approve"], () => decide(item, "approve"), { class: "btn big light", "data-focus": "approve" }),
        btn([icon("question", 16, 2, { stroke: "var(--question)" }), "Ask a question"], startQuestion, { class: "btn big", "data-focus": "ask" }),
        btn([icon("change", 16, 2, { stroke: "var(--change)" }), "Request a change"], () => { S.compose = "change"; render(); $("note").focus(); }, { class: "btn big", "data-focus": "change" }),
        el("div", { class: "grow" }),
        btn(["Skip", icon("right", 15)], () => go(nextItem(item.id)), { class: "btn big plain", "data-focus": "skip" }));
    }
  }
  dock.hidden = false;
  fill(dock, el("div", { class: "dock-in" }, row));
}

/* ---------- Start ---------- */

function dismissOnBackdrop(dialog) {
  const outside = event => {
    if (event.target !== dialog) return false;
    const rect = dialog.getBoundingClientRect();
    return event.clientX < rect.left || event.clientX >= rect.right || event.clientY < rect.top || event.clientY >= rect.bottom;
  };
  // A drag that starts inside the dialog should keep it open when released outside.
  let startedOutside = false;
  dialog.addEventListener("pointerdown", event => { startedOutside = outside(event); });
  dialog.addEventListener("click", event => {
    if (startedOutside && outside(event)) dialog.close();
    startedOutside = false;
  });
}

for (const dialog of document.querySelectorAll("dialog")) dismissOnBackdrop(dialog);
document.addEventListener("pointerdown", event => {
  const open = document.querySelector(".action-menu[data-open]");
  if (open && !open.contains(event.target)) open.dispatchEvent(new Event("dismiss"));
});
initTheme();
document.fonts.addEventListener("loadingdone", () => {
  if (document.querySelector(".flow-body")) renderReviewUpdate();
});
if (!staticReview) {
  const brand = $("brand");
  brand.href = cleanReviewLinks ? "/" : reviewsRoot.href;
  brand.setAttribute("aria-label", "Vire home");
  if (reviewsHome) brand.setAttribute("aria-current", "page");
}
if (!reviewsHome) {
  readReviewLocation();
  window.addEventListener("popstate", () => {
    const wasCodePage = Boolean(S.code);
    readReviewLocation();
    render();
    const restoredURL = location.href;
    // Let the browser finish restoring its scroll position before revealing the URL's target.
    requestAnimationFrame(() => {
      if (location.href !== restoredURL) return;
      if (wasCodePage && !S.code) {
        revealSelectedStep();
        restoreCodeOrigin();
      } else if (S.view === "summary" && !S.code && !S.journey) {
        scrollReviewToTop();
      } else {
        revealSelectedStep();
      }
    });
  });
}

if (staticReview) {
  review = window.VIRE_REVIEW;
  $("loading").remove();
  render();
  revealInitialReviewLocation();
} else if (reviewsHome) {
  $("rail").hidden = true;
  document.querySelector(".top .divider").hidden = true;
  $("branch").hidden = true;
  const heading = el("h1", { class: "reviews-home-title" },
    el("span", {}, "Vi"), "be ", el("span", {}, "re"), "views");
  document.title = heading.textContent + " · Vire";
  const list = el("div", { class: "review-library" });
  fill($("content"), heading, list);
  loadReviewList(list);
} else if (!reviewsRoot) {
  $("rail").hidden = true;
  $("loading").replaceWith(reviewAccessPrompt());
} else {
  initReviewSwitcher();
  let refreshing = false;
  const update = async () => {
    if (refreshing) return;
    refreshing = true;
    try {
      await refresh();
      const loading = $("loading");
      if (loading && review) loading.remove();
    } catch (error) { const loading = $("loading"); if (loading) loading.textContent = error.message; }
    finally { refreshing = false; }
  };
  update();
  setInterval(update, 1250);
}
