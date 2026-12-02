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
const KINDS = ["finding", "behavior", "decision", "data", "state", "architecture", "not-verified"];
const KIND_LABEL = { finding: "Finding", behavior: "Behavior", decision: "Decision", data: "Data", state: "State", architecture: "Architecture", "not-verified": "Not verified" };
const STATES = ["empty", "loading", "error", "no permission", "very long text", "many items", "narrow width", "other languages", "right-to-left"];
const PATH = {
  approve: "M4.5 10.5l3.6 3.6L15.5 6.5",
  question: "M7.2 7.4a2.9 2.9 0 1 1 4 2.7c-.8.4-1.2.9-1.2 1.8v.4M10 15.6v.1",
  change: "M12.6 4.4l3 3L7.3 15.7H4.3v-3z",
  flag: "M5 17.5V3M5 3.5h9.5l-2 3.6 2 3.6H5",
  warning: "M9 3.8 2.7 14.7a1.2 1.2 0 0 0 1 1.8h12.6a1.2 1.2 0 0 0 1-1.8L11 3.8a1.2 1.2 0 0 0-2 0zM10 8v3m0 2.6v.1",
  clock: "M10 3a7 7 0 1 0 0 14a7 7 0 1 0 0-14M10 6.5V10l2.5 2",
  left: "M12.5 5l-5 5 5 5",
  right: "M7.5 5l5 5-5 5",
  down: "M5 7.5l5 5 5-5",
  arrow: "M4 10h12M11 5l5 5-5 5",
  external: "M11 3h6v6M17 3l-8 8M8 5H4v11h11v-4",
  square: "M4 4h12v12H4z",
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
  notes: "M4 3h12v10l-4 4H4zM12 17v-4h4M7 7h6M7 10h6",
  copy: "M7 7h10v10H7zM13 4V3H3v10h1",
  other: "M10 5v10M5 10h10",
  flow: "M3 6h6v8H3zM11 10h6M14 7l3 3-3 3",
  menu: "M4 6h12M4 10h12M4 14h12",
  swap: "M7 6l-4 4 4 4M13 6l4 4-4 4",
  sun: "M10 2v2m0 12v2M2 10h2m12 0h2M4.3 4.3l1.4 1.4m8.6 8.6 1.4 1.4m0-11.4-1.4 1.4m-8.6 8.6-1.4 1.4M13.5 10a3.5 3.5 0 1 1-7 0 3.5 3.5 0 0 1 7 0Z",
  moon: "M17 11.6A7.2 7.2 0 0 1 8.4 3a7.2 7.2 0 1 0 8.6 8.6Z"
};
const TONE = { approve: "var(--approval-fill)", question: "var(--question-fill)", change: "var(--change-fill)",
  "request-fix": "var(--change-fill)", "accept-risk": "var(--approval-fill)" };
const WORD = { approve: "Approved", question: "Question posted", change: "Change requested",
  "request-fix": "Fix requested", "accept-risk": "Risk accepted" };
const ACTION = { approve: "approve", question: "question", change: "suggest", "request-fix": "request-fix", "accept-risk": "accept-risk" };
const VERDICT = { approve: "approve", question: "question", suggest: "change", "request-fix": "request-fix", "accept-risk": "accept-risk" };
const FINDING_DECISIONS = new Set(["request-fix", "accept-risk"]);
const STATUS_WORD = { new: "New", changed: "Changed", same: "Same" };
const EFFECT_WORD = { api: "API", data: "Data", message: "Message", other: "Effect" };

// Layout of the flow canvas, in CSS pixels.
const NODE_W = 160, PILL_W = 92, GAP = 96, MAIN_H = 124, SIDE_H = 110, ROW_GAP = 48, FLOW_PADDING = 28;
const PORT_OFFSETS = [0, -20, 20, -38, 38];
const TURN_COST = 48;
const FLOW_ZOOM_MIN = 80, FLOW_ZOOM_MAX = 200, FLOW_ZOOM_STEP = 10;
const FLOW_LABEL_GAP = 7;
const flowLabelLayouts = new WeakMap();
const narrowFlow = window.matchMedia("(max-width: 620px)");

const S = {
  view: "summary", changes: false, frame: new Map(), fullText: new Set(), flowZoom: new Map(), mode: "pair", swipe: 50, showEarlier: false, details: false, railOpen: false,
  code: null, codeFile: null,
  compose: null, draft: "", marking: false, box: null, step: null, journey: null, full: false, sending: false, reopen: new Set()
};
let review, etag, planState, activeToast, captureCompletedItem;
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

function toast(message, { problem = false } = {}) {
  const focused = document.activeElement;
  const replacingFocusedToast = activeToast?.notice.contains(focused);
  const returnFocus = replacingFocusedToast ? activeToast.returnFocus : focused;
  const focusKey = returnFocus?.dataset.focus;
  const dialog = focused?.closest("dialog[open]") || Array.from(document.querySelectorAll("dialog[open]")).at(-1);
  activeToast?.dismiss();

  let timer;
  const text = el("p", { class: "toast-message", role: problem ? "alert" : "status" });
  const close = btn(icon("close", 16, 1.8), () => dismiss(true), {
    class: "btn icon toast-close", "aria-label": "Dismiss notification", title: "Dismiss notification"
  });
  const notice = el("div", { id: "toast", class: "toast" + (problem ? " problem" : ""),
    onpointerenter: pause, onpointerleave: resume, onfocusin: pause, onfocusout: () => queueMicrotask(resume) },
    problem && icon("warning", 17, 1.7, { class: "toast-warning" }), text, close);
  activeToast = { notice, dismiss, returnFocus };
  (dialog || document.body).append(notice);
  dialog?.addEventListener("close", closeWithDialog);
  requestAnimationFrame(() => { if (notice.isConnected) text.textContent = message; });
  if (replacingFocusedToast) close.focus({ preventScroll: true });
  resume();

  function pause() { clearTimeout(timer); }

  function resume() {
    pause();
    if (activeToast?.notice === notice && !notice.matches(":hover, :focus-within")) timer = setTimeout(dismiss, 4800);
  }

  function closeWithDialog() { dismiss(); }

  function dismiss(restoreFocus = false) {
    pause();
    dialog?.removeEventListener("close", closeWithDialog);
    if (activeToast?.notice !== notice) return;
    const shouldRestore = restoreFocus && notice.contains(document.activeElement);
    activeToast = null;
    notice.remove();
    if (shouldRestore) {
      const target = returnFocus?.isConnected && returnFocus !== document.body ? returnFocus :
        focusKey && (dialog || document).querySelector(`[data-focus="${CSS.escape(focusKey)}"]`);
      (target || dialog?.querySelector(".dialog-close") || $("content")).focus({ preventScroll: true });
    }
  }
}
async function post(path, body) {
  const response = await fetch(reviewResource(path), { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
  if (!response.ok) throw Object.assign(new Error((await response.text()).trim() || response.statusText), { status: response.status });
}
let liveRefresh = Promise.resolve();
function refresh() {
  liveRefresh = liveRefresh.then(readLiveReview, readLiveReview);
  return liveRefresh;
}
async function readLiveReview() {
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
    if (next.phase === "complete" && next.id && next.id === planState?.id && planState.phase !== "complete") {
      captureCompletedItem = S.view;
    }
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
const todoCards = () => orderedReviewCards(cards().filter(isTodo));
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
    if (e.text) frames.push({ kind: "text", key: e.id, e, title: e.title, label: e.text.label, before: e.text.before, after: e.text.after });
    arr(e.shots).forEach((shot, i) => frames.push({ ...shot, kind: "shot", key: e.id + "#" + (i + 1), e, n: i + 1,
      title: shot.title || e.title }));
    if (!e.text && !arr(e.shots).length) frames.push({ kind: "missing", key: e.id, e, title: e.title });
  }
  if (!frames.length && !item.sweep && arr(item.scenarios).length)
    frames.push({ kind: "missing", key: "none", title: "Not captured yet" });
  return frames;
}
function feedbackFor(card) { return arr(review.feedback).filter(f => f.card === card.id); }
function verdictOf(card, { includeReopened = false } = {}) {
  if (!card || !card.revision || (!includeReopened && S.reopen.has(card.id))) return null;
  const rows = feedbackFor(card).filter(f => f.revision === card.revision &&
    (f.action === "question" || (card.kind === "finding") === FINDING_DECISIONS.has(f.action)));
  const f = rows.findLast(row => row.action !== "question") || rows.at(-1);
  return f ? { kind: VERDICT[f.action] || "question", f } : null;
}
function reviewDecision(card, options) {
  const v = verdictOf(card, options);
  return card.kind === "finding" && !FINDING_DECISIONS.has(v?.kind) ? null : v;
}
function findingStatus(card) {
  if (card.change === "pending") return "Waiting for an update";
  if (card.change === "removed") return "Removed";
  const v = reviewDecision(card);
  return v ? WORD[v.kind] : "Needs decision";
}
function pendingFindings() {
  return orderedReviewCards(cards().filter(card =>
    card.kind === "finding" && card.change !== "removed" && card.change !== "pending" && !reviewDecision(card)));
}
const verdictIcon = kind => kind === "request-fix" ? "change" : kind === "accept-risk" ? "flag" : kind;
const isChangeRequest = feedback => feedback.action === "suggest" || feedback.action === "request-fix";
const isWebFollowUp = feedback => feedback.action === "question" || (isChangeRequest(feedback) && Boolean(feedback.commits));

function feedbackStatus(feedback) {
  if (feedback.answer) return ["question-answered", feedback.action === "question" ? "Answered" : "Agent replied"];
  if (!isWebFollowUp(feedback)) return ["", "Saved"];
  if (agentState.answering === feedback.id) return ["", "Picked up by agent"];
  if (agentState.listening || agentState.answering || agentState.wake === "ready") return ["", "Queued"];
  if (agentState.wake === "waking") return ["", "Waking agent"];
  if (agentState.wake === "notified") return ["", "Agent notified"];
  return ["question-disconnected", agentState.wake === "failed" ? "Agent wake failed" : "No agent connected"];
}
function feedbackDeliveryHint() {
  if (agentState.listening || agentState.answering) return "Agent connected";
  if (agentState.reviewer === "queued" || agentState.reviewer === "preparing") return "The agent will pick up feedback after the review is ready.";
  return "Vire will notify the agent when you send this.";
}
function agentConnectionPrompt({ pending = 0, composing = false, lines = false } = {}) {
  if (agentState.listening || agentState.answering || (agentState.wake && agentState.wake !== "failed")) return null;
  const preparationFailed = agentState.reviewer === "failed";
  const branch = JSON.stringify(review.branch);
  const task = review.working ? "working-tree Vire review" : "Vire review";
  const prompt = (preparationFailed ? "Continue the " + task + " for branch " + branch +
    " in this repo. Use the Vire review skill to finish preparing the review and connect a follow-up agent." :
    "Connect to the " + task + " for branch " + branch +
    " in this repo. Follow “Connect a separate agent for web feedback” in the Vire review skill to pick up " +
    (lines ? "the saved request to find exact lines using vire inbox." : "saved questions and change requests.")) +
    (review.working ? " Use --working for the Vire commands." : "");
  const preview = el("p", { class: "agent-prompt-text" }, prompt);
  const compact = composing || lines;
  const details = compact && el("details", { class: "agent-prompt-preview" }, el("summary", {}, "View prompt"), preview);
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
  }, { class: "btn big yellow", "data-focus": lines ? "diff:line-agent" : "copy-agent-prompt" });
  const lead = pending ? (pending === 1 ? "1 item needs a reply. " : pending + " items need a reply. ") :
    composing ? "Your message will be saved. " : "";
  const directions = lines ? "The request is saved. Copy the prompt into this project’s AI chat to continue." :
    composing ? "Paste the copied prompt into this project’s AI chat." :
      "Copy the prompt, then paste it into the AI chat for this project. Replies appear in Vire.";
  const title = preparationFailed ? "Background reviewer paused" : agentState.wake === "failed" ? "Reconnect your AI agent" : "Connect your AI agent";
  const headingID = lines ? "line-agent-prompt-title" : "agent-prompt-title";
  return el("section", { class: "agent-prompt" + (compact ? " compact" : ""), "aria-labelledby": headingID },
    el("div", { class: "agent-prompt-heading" }, el("span", { class: "agent-prompt-icon" }, icon("message", 18, 1.8)),
      el("div", {}, el(pending || preparationFailed ? "h2" : "h3", { id: headingID }, title),
        el("p", { id: composing ? "question-delivery" : null }, lead, directions))),
    action, details || preview);
}
function progress(items = todoCards()) {
  const list = items.filter(card => card.change !== "pending");
  const reviewed = list.filter(card => verdictOf(card, { includeReopened: true }));
  return { total: list.length, done: reviewed.filter(card => reviewDecision(card)).length, started: reviewed.length > 0 };
}
function allItemIds() {
  return [...todoCards(), ...earlierCards(), ...sweepItems()].map(item => item.id);
}
function nextUndecided(fromId) {
  const queue = [...pendingFindings(), ...todoCards().filter(card => card.kind !== "finding" && card.change !== "pending")];
  const i = queue.findIndex(card => card.id === fromId);
  const rest = i < 0 ? queue : queue.slice(i + 1).concat(queue.slice(0, i));
  return rest.find(card => !reviewDecision(card))?.id || null;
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
  const linkedCards = [...new Set([...arr(step.cards), ...effects.map(e => e.card)])].map(cardById).filter(Boolean);
  const findings = linkedCards.filter(card => card.kind === "finding" && card.change !== "removed");
  const count = linkedCards.filter(card => card.kind !== "finding").length;
  const outcomes = effects.filter(e => !cardById(e.card)).length;
  const linked = Boolean(step.journey && journeys().some(x => x.id === step.journey));
  const reviewItems = count ? count + (count === 1 ? " review item" : " review items") : "";
  const otherOutcomes = outcomes ? outcomes + (outcomes === 1 ? " outcome" : " outcomes") : "";
  const findingCue = findings.length ? findings.length + (findings.length === 1 ? " finding" : " findings") : "";
  let status;
  if (step.new) status = "new";
  else if (shots.some(s => s.shot.changedPixels > 0)) status = "changed";
  else if (shots.length) status = "same";
  else if (arr(step.cards).length || effects.length) status = "changed";
  else status = "same";
  return { step, shots, effects, findings, findingCue, status, reviewItems, otherOutcomes, linked, noShot: !j.map && status !== "same" && !shots.length };
}

function layout(j, compact = false) {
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
  const seen = new Set();
  const links = [...moves.filter(m => m.main), ...moves.filter(m => !m.main)].filter(m => {
    const id = JSON.stringify([m.a, m.b, m.label]);
    if (m.a === m.b || seen.has(id)) return false;
    seen.add(id);
    return true;
  });
  if (compact) return { nodes, byId, edges: links };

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
  const edges = [], occupied = [];
  const horizontal = (n, side, offset = 0) => [n.x + (side > 0 ? n.w : 0), n.y + n.h / 2 + offset];
  const vertical = (n, side, offset = 0) => [n.x + n.w / 2 + offset, n.y + (side > 0 ? n.h : 0)];
  for (const m of links) {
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
    view, changes: view === "summary" && params.get("view") === "changes",
    journey: params.get("flow"), step: params.get("step"), full: params.get("expanded") === "1",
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
  const hasItem = S.view !== "summary";
  const values = {
    item: hasItem && S.view, view: !hasItem && S.changes && "changes", flow: S.journey, step: S.step, expanded: S.full && "1",
    evidence: hasItem && S.frame.get(S.view), compare: S.mode !== "pair" && S.mode,
    divider: S.swipe !== 50 && String(S.swipe), details: hasItem && cardById(S.view) && (S.details ? "1" : "0"),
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
  if (S.code || S.changes || S.view !== "summary" || !S.journey) return;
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
  dismissFileTooltip();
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
  if (!S.code) codePage.expanded = false;
  renderTop();
  renderRail();
  content.classList.toggle("code-page", Boolean(S.code));
  if (S.code) {
    fill(content, renderCodePage(item));
    $("dock").hidden = true;
    restoreCodePosition(codePosition);
  } else {
    if (item) fill(content, renderItem(item));
    else fill(content, S.changes ? renderChangeList() : renderSummary());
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
  syncOpenReviewEvidence();
}

function go(view, { changes = false } = {}) {
  Object.assign(S, { view, changes, compose: null, draft: "", marking: false, box: null, details: detailsOpen(view), railOpen: false, code: null, codeFile: null });
  if (view === "summary") Object.assign(S, { journey: null, step: null, full: false });
  render("pushState");
  scrollReviewToTop();
  (changes ? $("all-changes-title") : $("content")).focus({ preventScroll: true });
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
  if (!staticReview && !S.code) parts.push(changedFilesButton(true));
  if (staticReview) parts.push(el("span", { class: "shared" }, "Shared copy · feedback is off"));
  else if (total) parts.push(el("span", { class: "hide-sm" }, done + " of " + total + (total === 1 ? " item reviewed" : " items reviewed")),
    el("span", { class: "bar hide-sm", "aria-hidden": "true" }, el("span", { style: { width: Math.round(done / total * 100) + "%" } })));
  if (!staticReview && review.reviewedRound !== review.round)
    parts.push(btn("Finish round", finishRound, { class: "btn strong" + (total && done === total ? " yellow" : ""), "data-focus": "finish" }));
  fill(top, ...parts);
}

function reviewAccessPrompt() {
  return el("p", { class: "review-list-status" },
    "Run ", el("code", {}, "vire reviews"), " to open your reviews in this browser.");
}

function reviewAge(savedAt) {
  const date = new Date(savedAt);
  if (!savedAt || !Number.isFinite(date.getTime())) return "";
  const minutes = Math.max(0, Math.floor((Date.now() - date) / 60000));
  if (minutes === 0) return "Just now";
  const days = Math.floor(minutes / 1440);
  const hours = Math.floor(minutes / 60) % 24;
  const remainder = minutes % 60;
  return [days && days + "d", hours && hours + "h", remainder && remainder + "m"].filter(Boolean).join(" ") + " ago";
}

const reviewMetaID = entry => "review-meta-" + entry.path.split("/").at(-2);

function paintReviewMeta(node, entry) {
  const label = entry.reviewing ? "Reviewing…" : reviewAge(entry.savedAt);
  const datetime = entry.reviewing ? "" : entry.savedAt || "";
  if (node.dataset.label === label && node.dataset.datetime === datetime) return;
  Object.assign(node.dataset, { label, datetime });
  node.classList.toggle("reviewing", Boolean(entry.reviewing));
  if (entry.reviewing) {
    fill(node, el("span", { class: "reviewing-dot", "aria-hidden": "true" }), label);
  } else {
    fill(node, label && el("time", { datetime, title: new Date(datetime).toLocaleString() }, label));
  }
}

function reviewListLink(entry) {
  const href = cleanReviewLinks ? entry.path.replace(keyPath, "/") : entry.path;
  const meta = reviewsHome && el("span", { class: "review-list-meta", id: reviewMetaID(entry) });
  if (meta) paintReviewMeta(meta, entry);
  return el("a", {
    href, class: reviewsHome ? "review-home-link" : null, "aria-current": location.pathname === href ? "page" : null,
    "aria-label": reviewsHome ? entry.branch : null, "aria-describedby": meta ? meta.id : null,
    onclick: event => {
      if (location.pathname === href && !event.metaKey && !event.ctrlKey && !event.shiftKey && !event.altKey) {
        event.preventDefault();
        $("reviews-dialog").close();
      }
    }
  }, el("span", { class: "review-branch-name" }, entry.branch), meta, !reviewsHome && icon("right", 15));
}

const reviewListRequests = new WeakMap();

function reviewWorktrees(repo) {
  return arr(repo.worktrees).length ? repo.worktrees :
    [{ id: repo.id, name: repo.name, primary: true, legacy: true, reviews: repo.reviews }];
}

function renderReviewGroup(repo, target) {
  const worktrees = reviewWorktrees(repo).filter(tree => reviewsHome || tree.reviews.length);
  const split = worktrees.length !== 1 || !worktrees[0].primary;
  const heading = el(reviewsHome ? "h2" : "h3", {}, repo.name);
  const settings = [
    { label: "AI review instructions", symbol: "edit", run: () => editReviewInstructions(repo, target) },
    { label: "Screenshot runs", symbol: "full", run: () => editCaptureMode(repo, target) }
  ];
  const scopes = worktrees.map(tree => ({ tree, repo, name: split && tree.primary ? "Main checkout" : (split ? tree.name : repo.name), split }));
  const header = reviewsHome ? el("div", { class: "review-group-header" }, heading,
    split ? reviewActions(`repository-actions-${repo.id}`, `Repository actions for ${repo.name}`, settings) :
      reviewWorktreeActions(scopes[0], target, settings)) : heading;
  return el("section", { class: "review-group" }, header, scopes.map(scope => {
    const subheading = split && el("div", { class: "review-worktree-header" },
      el(reviewsHome ? "h3" : "h4", {}, scope.name),
      reviewsHome && reviewWorktreeActions(scope, target));
    const rows = scope.tree.reviews.map(entry => el("li", {}, reviewListLink(entry), reviewsHome &&
      reviewActions("review-actions-" + entry.path.split("/").at(-2), `Review actions for ${entry.branch} in ${scope.name}`, [
        { label: "Delete", symbol: "trash", run: () => confirmReviewDeletion(scope, entry, target) }
      ])));
    return el("div", { class: "review-worktree" }, subheading,
      rows.length ? el("ul", {}, rows) : el("p", { class: "review-list-status" }, "No saved reviews."));
  }));
}

function reviewWorktreeActions(scope, target, settings = []) {
  const { tree, repo, name, split } = scope;
  const actions = [
    { label: "Copy absolute path", symbol: "copy", run: () => copyWorktreePath(tree) },
    ...settings,
    tree.reviews.length && { label: "Delete all reviews", symbol: "trash", run: () => confirmReviewDeletion(scope, null, target) }
  ].filter(Boolean);
  return reviewActions(`worktree-actions-${tree.id}`,
    split ? `Worktree actions for ${name} in ${repo.name}` : `Repository actions for ${repo.name}`, actions);
}

async function loadReviewList(target, live = false) {
  if (live && (document.hidden || reviewListRequests.has(target))) return;
  reviewListRequests.get(target)?.abort();
  const request = new AbortController();
  reviewListRequests.set(target, request);
  if (!live) {
    delete target.dataset.structure;
    fill(target, el("p", { class: "review-list-status", role: "status" }, "Opening reviews…"));
  }
  try {
    const response = reviewsRoot && await fetch(new URL("reviews", reviewsRoot), { signal: request.signal });
    if (request.signal.aborted) return;
    if (!response || (reviewsHome && response.status === 404)) {
      fill(target, reviewAccessPrompt());
      return;
    }
    if (!response.ok) throw new Error("Review list unavailable");
    const repositories = (await response.json()).filter(repo => reviewsHome || repo.reviews.length);
    if (request.signal.aborted) return;
    if (reviewsHome) {
      const structure = JSON.stringify(repositories.map(repo =>
        [repo.id, repo.name, reviewWorktrees(repo).map(tree =>
          [tree.id, tree.name, tree.primary, tree.reviews.map(entry => [reviewMetaID(entry), entry.branch])])]));
      if (live) {
        for (const repo of repositories) {
          for (const entry of repo.reviews) {
            const meta = $(reviewMetaID(entry));
            if (meta) paintReviewMeta(meta, entry);
          }
        }
        if (target.dataset.structure === structure || document.querySelector("dialog[open]") || target.contains(document.activeElement)) return;
      }
      target.dataset.structure = structure;
    }
    if (!repositories.length) {
      fill(target, el("p", { class: "review-list-status" }, "No saved reviews yet."));
      return;
    }
    fill(target, repositories.map(repo => renderReviewGroup(repo, target)));
  } catch {
    if (!live && !request.signal.aborted) {
      fill(target, el("p", { class: "review-list-status problem-text", role: "status" }, "Vire could not load the review list. Try again."));
    }
  } finally {
    if (reviewListRequests.get(target) === request) reviewListRequests.delete(target);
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

function worktreeResource(tree, action) {
  return tree.legacy ? repositoryResource(tree, action) : new URL(`worktree/${tree.id}/${action}`, reviewsRoot);
}

async function copyWorktreePath(tree) {
  try {
    const clipboard = navigator.clipboard;
    if (!clipboard) throw new Error("Clipboard unavailable");
    const path = fetch(worktreeResource(tree, "path")).then(response => {
      if (!response.ok) throw new Error("Worktree path unavailable");
      return response.text();
    });
    if (typeof ClipboardItem === "function" && clipboard.write) {
      const data = path.then(text => new Blob([text], { type: "text/plain" }));
      // Start the clipboard operation during the menu click, while the path is loading.
      await Promise.all([data, clipboard.write([new ClipboardItem({ "text/plain": data })])]);
    } else {
      await clipboard.writeText(await path);
    }
    toast("Checkout path copied.");
  } catch {
    toast("Couldn’t copy the checkout path.", { problem: true });
  }
}

function confirmReviewDeletion(scope, entry, list) {
  const label = entry ? "Delete review" : "Delete all reviews";
  const location = scope.split ?
    [el("strong", {}, scope.name), " in ", el("strong", {}, scope.repo.name)] : el("strong", {}, scope.repo.name);
  const description = entry
    ? ["This permanently removes the review for ", el("strong", {}, entry.branch), " from ", location, ", including its screenshots, feedback, and notes."]
    : ["This permanently removes the reviews listed under ", location, ", including their screenshots, feedback, and notes."];
  const dialog = el("dialog", { class: "delete-review-dialog", "aria-labelledby": "delete-review-title",
    "aria-describedby": "delete-review-description delete-review-scope" });
  const error = el("p", { class: "delete-review-error", role: "alert", hidden: true });
  const cancel = btn("Cancel", () => dialog.close(), { autofocus: true });
  const remove = btn(label, async () => {
    cancel.disabled = remove.disabled = true;
    remove.textContent = "Deleting…";
    error.hidden = true;
    try {
      await post(entry ? entry.path + "delete" : worktreeResource(scope.tree, "delete-reviews"), {});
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

async function editCaptureMode(repo, list) {
  const url = repositoryResource(repo, "capture-mode");
  const trigger = document.activeElement;
  const dialog = el("dialog", { class: "capture-settings-dialog", "aria-labelledby": "capture-settings-title" });
  const options = [
    ["ask", "Ask before running", "Approve each new or changed setup."],
    ["automatic", "Run automatically", "Use isolated test data in the local sandbox."]
  ].map(([value, name, description]) => {
    const input = el("input", { type: "radio", name: "capture-mode", value, "aria-label": name,
      "aria-describedby": "capture-mode-" + value });
    const label = el("label", {}, input,
      el("span", {}, el("strong", {}, name), el("span", { id: "capture-mode-" + value }, description)));
    return { input, label };
  });
  const fields = el("fieldset", { class: "capture-settings-options", disabled: true },
    el("legend", { class: "visually-hidden" }, "When to ask for permission"), options.map(option => option.label));
  const error = el("p", { class: "problem-text", role: "alert", hidden: true });
  const cancel = btn("Cancel", () => dialog.close());
  const save = btn("Save setting", async () => {
    const mode = options.find(option => option.input.checked)?.input.value;
    if (!mode) return;
    fields.disabled = save.disabled = cancel.disabled = true;
    error.hidden = true;
    try {
      await post(url, { mode });
      dialog.close();
      if (mode === "ask" && !repo.reviews.length) await loadReviewList(list);
      toast(mode === "automatic" ? "Automatic runs enabled. Open a review to see capture status." : "Screenshot setting saved.");
    } catch (failure) {
      error.textContent = failure.message || "Vire could not save screenshot settings.";
      error.hidden = false;
      fields.disabled = save.disabled = cancel.disabled = false;
    }
  }, { class: "btn yellow", disabled: true });
  fill(dialog, el("header", { class: "dialog-header" }, el("h2", { id: "capture-settings-title" }, "Screenshot runs"),
    closeDialogButton(dialog)), el("p", {}, "Applies to all branches of ", el("strong", {}, repo.name), " on this computer."),
    fields, el("p", {}, "Plans with extra access, such as a database copy or an outside service, still need approval."),
    error, el("div", { class: "review-dialog-actions" }, cancel, save));
  dialog.addEventListener("close", () => {
    dialog.remove();
    if (trigger?.isConnected) trigger.focus({ preventScroll: true });
  }, { once: true });
  dismissOnBackdrop(dialog);
  document.body.append(dialog);
  dialog.showModal();
  try {
    const response = await fetch(url);
    if (!response.ok) throw new Error("Screenshot settings unavailable");
    const { mode } = await response.json();
    if (!dialog.open) return;
    const input = (options.find(option => option.input.value === mode) || options[0]).input;
    input.checked = true;
    fields.disabled = save.disabled = false;
  } catch {
    error.textContent = "Vire could not load screenshot settings.";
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
  if ($("finish-round-dialog")) return;
  const round = review.round;
  await codeIndex?.ready;
  if (round !== review.round || $("finish-round-dialog")) return;
  const open = pendingFindings();
  if (open.length) {
    go(open[0].id);
    toast(open.length === 1 ? "One finding still needs a decision." : open.length + " findings still need a decision.", { problem: true });
    return;
  }
  const { remaining } = fileReviewProgress() || { remaining: codeIndex?.files?.length };
  if (remaining > 0 || codeIndex?.error) {
    const trigger = document.activeElement;
    const dialog = el("dialog", { id: "finish-round-dialog", class: "finish-round-dialog", "aria-labelledby": "finish-round-title", "aria-describedby": "finish-round-description" });
    const returnToFiles = btn("Review remaining files", () => {
      dialog.close();
      const file = nextUnviewedFile(arr(codeIndex?.files));
      openCodePage("all", file?.path || null, { needsReview: true });
    }, { class: "btn yellow", autofocus: true });
    const finish = btn("Finish round", () => {
      dialog.close();
      submitRound(round, true);
    });
    fill(dialog, el("header", { class: "dialog-header" }, el("h2", { id: "finish-round-title" }, "Finish this round?"), closeDialogButton(dialog, { autofocus: false })),
      el("p", { id: "finish-round-description" }, remaining === undefined ? "File review progress is unavailable." :
        [el("strong", {}, remaining + (remaining === 1 ? " file" : " files")), remaining === 1 ? " is still unviewed." : " are still unviewed."]),
      el("div", { class: "review-dialog-actions" }, finish, returnToFiles));
    dialog.addEventListener("close", () => {
      dialog.remove();
      if (document.activeElement === document.body && trigger?.dataset.focus) restoreDialogFocus(trigger);
    }, { once: true });
    document.body.append(dialog);
    dialog.showModal();
    return;
  }
  await submitRound(round, false);
}

async function submitRound(round, allowUnviewed) {
  try {
    await post("round", { round, allowUnviewed });
    S.reopen.clear();
    await refresh();
    toast("Round finished.");
  } catch (error) {
    if (error.status === 409) await refresh().catch(() => {});
    toast(error.message, { problem: true });
  }
}

function ringFor(v) {
  return el("span", { class: "ring", "aria-hidden": "true", style: v ? { borderColor: TONE[v.kind], background: TONE[v.kind] } : {} },
    v && icon(verdictIcon(v.kind), 11, 2.8));
}
function rowNote(card) {
  if (card.change === "removed") return ["", "Removed"];
  if (card.change === "pending") return ["", "Waiting for an update"];
  if (isUndeclared(card)) return ["warn", "Not listed by the author"];
  if (card.change === "changed" && review.reviewedRound > 0 && card.round > review.reviewedRound) return ["moved", "Changed since your review"];
  const question = feedbackFor(card).findLast(f => f.action === "question" && f.revision === card.revision);
  if (question) return feedbackStatus(question);
  return null;
}
function railRow(item, { needsDecision = false } = {}) {
  const card = item.sweep ? null : item;
  const v = card && verdictOf(card);
  const note = card && rowNote(card);
  const findingDecision = card?.kind === "finding" && card.change !== "pending" && card.change !== "removed" && FINDING_DECISIONS.has(v?.kind);
  const status = item.sweep ? "visual sweep" : needsDecision ? "Needs decision" : WORD[v?.kind] || "not reviewed yet";
  const marker = needsDecision ? icon("warning", 18, 1.6, { class: "rail-finding-icon rail-risk-icon" }) :
    findingDecision ? icon(verdictIcon(v.kind), 18, 1.6, { class: "rail-finding-icon" }) : ringFor(v);
  return el("button", { type: "button", class: "row", "aria-current": String(!S.code && S.view === item.id), "data-focus": "row:" + item.id,
    "aria-label": [item.title, status, note?.[1]].filter(Boolean).join(", "), onclick: () => go(item.id) },
  marker, el("span", { class: "row-text" }, el("span", {}, item.title),
    findingDecision && el("span", { class: "row-note" }, WORD[v.kind]),
    note && el("span", { class: "row-note " + note[0] }, note[1])));
}

function railGroup(title, items, { priority = false } = {}) {
  return el("div", { class: "quick-rail-group" + (priority ? " rail-priority" : ""), role: "group",
    "aria-label": priority ? title + " (" + items.length + ")" : title },
    el("p", { class: "quick-rail-label", "aria-hidden": "true" }, title,
      priority && el("span", { class: "rail-risk-count" }, String(items.length))),
    items.map(item => railRow(item, { needsDecision: priority })));
}

function renderRail() {
  const rail = $("rail");
  rail.classList.toggle("open", S.railOpen);
  rail.classList.toggle("code-review-expanded", codePage.expanded);
  const risks = pendingFindings();
  const riskIDs = new Set(risks.map(card => card.id));
  const changes = [], decisions = [];
  for (const card of todoCards()) {
    if (riskIDs.has(card.id)) continue;
    if (card.kind === "finding" && card.change !== "pending" && reviewDecision(card)) decisions.push(card);
    else changes.push(card);
  }
  const earlier = [...earlierCards().filter(card => !riskIDs.has(card.id)), ...sweepItems()];
  const hasCurrentItems = risks.length || changes.length || decisions.length;
  const showEarlier = S.showEarlier || !hasCurrentItems;
  const { total, done } = progress(changes);
  const grouped = hasQuickReview();
  fill($("rail-nav"),
    el("button", { type: "button", class: "row summary-row", "aria-current": String(!S.code && !S.changes && S.view === "summary"), "data-focus": "row:summary", onclick: () => go("summary") },
      icon("summary", 18, 1.6), "Summary"),
    !staticReview && changedFilesButton(false));
  fill($("rail-items"),
    risks.length && railGroup("Risks needing a decision", risks, { priority: true }),
    changes.length && el("div", { class: "rail-head" }, el("span", {}, "Changes to review"), el("span", { class: "mono" }, String(total - done))),
    grouped ? reviewGroups(changes).map(group => railGroup(group.title, group.items)) : changes.map(item => railRow(item)),
    decisions.length && railGroup("Decisions made", decisions),
    !hasCurrentItems && el("p", { class: "rail-empty" }, "Nothing new to review."),
    earlier.length && el("button", { type: "button", class: "earlier", "aria-expanded": String(showEarlier), "data-focus": "earlier",
      onclick: () => { S.showEarlier = !showEarlier; render(); } },
    icon("right", 12, 2.2), el("span", { class: "grow" }, "Reviewed earlier"), el("span", { class: "mono" }, String(earlier.length))),
    showEarlier && earlier.map(item => railRow(item))
  );
}

function capturePlanPending() {
  return !staticReview && planState?.needsRun && !planState.approved && planState.phase !== "running";
}

const captureSetupLabel = "Review before-and-after setup";
const capturePrompts = {
  "set-up": ["Copy setup prompt", "Set up real paired screenshot capture for this Vire review. Work out how to start the real app and seed test data from the project’s scripts and fixtures. Record the missing web scenarios and use vire capture plan --setup for a review-specific setup. Use the repository’s Vire capture setting."],
  prepare: ["Copy planning prompt", "Prepare the capture plan for the missing before and after screenshots in this Vire review. Tell me when the plan is ready."],
  capture: ["Copy capture prompt", "Run Vire capture for this review and check that all required states have a before and after screenshot."],
  retry: ["Copy retry prompt", "Retry Vire capture for this review, diagnose the failure, and verify that both sides were captured."]
};

function capturePromptButton(key, showError = message => toast(message, { problem: true })) {
  const prompt = capturePrompts[key];
  if (!prompt) return null;
  const [label, task] = prompt;
  return btn([icon("copy", 15), label], async event => {
    const target = event.currentTarget;
    const source = review.working ? " from the saved working-tree snapshot." : ".";
    const check = "vire check --branch BRANCH" + (review.working ? " --working" : "");
    const request = task + " Review branch " + JSON.stringify(review.branch) + source +
      "\n\nIn this repository, run `" + check + "` with the branch above. Read `readiness.missing` from the JSON output even if the check reports a draft.";
    try {
      await navigator.clipboard.writeText(request);
      target.textContent = "Copied";
      clearTimeout(target.copyTimer);
      target.copyTimer = setTimeout(() => fill(target, icon("copy", 15), label), 2500);
    } catch { showError("Couldn’t copy the prompt."); }
  }, { class: "btn yellow", "data-focus": "capture-prompt:" + key });
}

function captureStatusNotice(summary = false) {
  if (staticReview) return null;
  const { phase, needsRun, approved, screenshots } = planState || {};
  const next = review.readiness?.nextAction;
  let title, description, action, tone = "action";
  if (capturePlanPending()) {
    title = "Permission needed";
    description = phase === "waiting" ? "Your agent is waiting. Review the setup to start the run."
      : "Allow the setup so your agent can collect before-and-after results.";
    action = btn([captureSetupLabel, icon("right", 14, 2)], event => openReviewEvidence(event.currentTarget, "plan"), {
      class: "btn yellow", "aria-haspopup": "dialog", "aria-controls": "review-evidence-dialog",
      "data-focus": "capture-approval"
    });
  } else if (phase === "running" || (phase === "waiting" && approved)) {
    title = phase === "waiting" ? "Starting the run…" : screenshots ? "Taking before-and-after screenshots…" : "Collecting before-and-after results…";
    description = "You can keep reviewing. This page will update when the run finishes.";
    tone = "progress";
  } else if (needsRun) {
    const failed = phase === "failed";
    title = failed ? "Capture needs another try" : "Ask your agent to start";
    description = failed ? "Paste the retry prompt into your project’s AI chat."
      : "Paste the prompt into your project’s AI chat to start the run.";
    action = capturePromptButton(failed ? "retry" : "capture");
    if (failed) tone = "problem";
  } else if (summary && (next === "set-up" || next === "prepare")) {
    title = "Screenshots need setup";
    description = "Paste the prompt into your project’s AI chat to prepare the run.";
    action = capturePromptButton(next);
  } else if ((summary || captureCompletedItem === S.view) && phase === "complete" && review.readiness?.status !== "draft") {
    title = screenshots ? "Screenshots are ready" : "Before-and-after results are ready";
    tone = "complete";
  }
  if (!title) return null;
  return el("div", { class: "capture-approval-notice", "data-tone": tone },
    el("div", { class: "capture-approval-copy", role: "status" },
      el("strong", {}, title), el("span", {}, description)), action);
}

function evidenceButton() {
  const state = review.readiness?.status;
  const notes = review.overview;
  let label, tone = "";
  if (state === "draft") {
    label = "Draft · screenshots missing";
    tone = " problem";
  } else {
    if (state === "waived") label = "Screenshots skipped";
    else if (notes?.gaps?.length) {
      label = "Evidence gaps";
      tone = " problem";
    } else if (notes?.verified?.length) label = "Evidence";
  }
  if (!label) return null;
  return btn([label, icon("right", 12, 1.8)], event => openReviewEvidence(event.currentTarget, "evidence"), {
    class: "btn evidence-button" + tone,
    "aria-haspopup": "dialog", "aria-controls": "review-evidence-dialog", "data-focus": "review-evidence"
  });
}

let evidencePane, evidenceSnapshot;

function openReviewEvidence(trigger, pane) {
  const dialog = $("review-evidence-dialog");
  renderReviewEvidence(pane);
  dialog.showModal();
  dialog.addEventListener("close", () => restoreDialogFocus(trigger), { once: true });
}

function syncOpenReviewEvidence() {
  if (!$("review-evidence-dialog").open || evidencePane === "skip") return;
  if (evidenceSnapshot !== JSON.stringify([review.readiness, review.overview, planState])) renderReviewEvidence(evidencePane, true);
}

function renderReviewEvidence(pane, focus = false) {
  const dialog = $("review-evidence-dialog");
  const readiness = review.readiness;
  const draft = readiness?.status === "draft";
  const waived = readiness?.status === "waived";
  const plan = capturePlanPending() ? planState : null;
  if ((pane === "plan" && !plan) || (pane === "skip" && !draft)) pane = "evidence";
  const remembered = pane === "plan" && dialog.dataset.plan === plan.id && $("capture-remember")?.checked;
  dialog.dataset.plan = pane === "plan" ? plan.id : "";
  evidencePane = pane;
  evidenceSnapshot = JSON.stringify([readiness, review.overview, planState]);

  let title = "Evidence", body;
  const message = el("p", { class: "evidence-error", role: "status", hidden: true });
  const showError = error => {
    message.textContent = error;
    message.hidden = false;
  };
  const button = (label, run, primary = false) => btn(label, run, { class: primary ? "btn yellow" : "btn" });
  const back = () => renderReviewEvidence("evidence", true);
  const actions = (...buttons) => el("div", { class: "evidence-actions" }, buttons);
  if (pane === "plan") {
    title = "Before-and-after setup";
    const remember = plan.canRemember && el("input", { type: "checkbox", id: "capture-remember", checked: remembered });
    const approval = button("Allow Vire to run", async event => {
      const approve = event.currentTarget;
      approve.disabled = true;
      try {
        await post("approve", { id: plan.id, ...(remember?.checked && { remember: true }) });
        dialog.close();
        await refresh();
        toast(remember?.checked ? "Automatic runs enabled for this repository." : "Permission saved. Vire can now run both versions.");
      } catch (error) { showError(error.message); }
      finally { approve.disabled = false; }
    }, true);
    const reasons = arr(plan.askReasons);
    body = [
      el("p", {}, "Vire will run both versions of the project on your computer to collect screenshots or other results for this review. Check the commands, test data, and outside services below."),
      reasons.length && el("div", { class: "capture-ask-reasons" },
        el("p", {}, "This run needs its own approval."), el("ul", {}, reasons.map(reason => el("li", {}, reason)))),
      el("div", { class: "capture-approval-panel" },
        remember && el("label", { class: "capture-remember" }, remember,
          el("span", {}, el("strong", {}, "Remember for this repository"), el("span", {}, "Run with isolated test data in the local sandbox."))),
        actions(draft && button("Back", back), approval), message),
      el("dl", { class: "facts" }, Object.entries(plan.details || {}).flatMap(([key, value]) => [el("dt", {}, key), el("dd", {}, String(value))]))
    ];
  } else if (pane === "skip") {
    title = "Skip screenshots";
    const reason = el("textarea", { id: "capture-waiver-reason", name: "reason", required: true, maxlength: "1000", rows: "3" });
    body = el("form", { class: "evidence-form", onsubmit: async event => {
      event.preventDefault();
      const text = reason.value.trim();
      if (!text) {
        showError("Enter a reason.");
        reason.focus();
        return;
      }
      const save = event.submitter;
      save.disabled = true;
      try {
        await post("capture-waiver", { scope: readiness.scope, reason: text });
        await refresh();
        if (dialog.open) renderReviewEvidence("evidence", true);
      } catch (error) { showError(error.message); }
      finally { save.disabled = false; }
    } }, el("label", { for: reason.id }, "Reason"), reason, message,
    actions(button("Back", back), el("button", { class: "btn yellow", type: "submit" }, "Save reason")));
  } else {
    title = draft ? "Screenshots missing" : waived ? "Screenshots skipped" : "Evidence";
    const issues = arr(readiness?.missing);
    const notes = review.overview;
    const noteList = (label, items) => items?.length && el("section", { class: "evidence-notes" },
      el("h3", {}, label), el("ul", {}, items.map(text => el("li", {}, text))));
    const verification = [noteList("Checked", notes?.verified), noteList("Evidence gaps", notes?.gaps)].filter(Boolean);
    const active = planState?.phase === "running" || (planState?.phase === "waiting" && planState.approved);
    const next = planState?.phase === "failed" && planState.needsRun && planState.approved ? "retry" : readiness?.nextAction;
    const copy = draft && !staticReview && !active && capturePromptButton(next, showError);
    body = [
      active && captureStatusNotice(),
      waived && readiness.waiver?.reason && el("p", { class: "evidence-waiver-reason" }, readiness.waiver.reason),
      issues.length && el("ul", { class: "capture-issues" }, issues.map(issue =>
        el("li", {}, issue.title, issue.scenario && issue.reason && el("span", { class: "capture-issue-reason" }, issue.reason)))),
      draft && verification.length ? el("details", { class: "evidence-note-details" },
        el("summary", {}, "Verification notes"), verification) : verification,
      (plan || draft && !staticReview) && actions(
        draft && !staticReview && button("Skip screenshots", () => renderReviewEvidence("skip", true)),
        plan && button(captureSetupLabel, () => renderReviewEvidence("plan", true), !copy), copy)
    ];
  }
  const heading = el("h2", { id: "review-evidence-title", tabindex: "-1", class: pane === "evidence" && draft ? "problem-text" : null }, title);
  fill(dialog, el("header", { class: "dialog-header" }, heading, closeDialogButton(dialog)), body, pane === "evidence" && message);
  if (focus) (pane === "skip" ? $("capture-waiver-reason") : heading).focus({ preventScroll: true });
}

/* ---------- Summary ---------- */

const expandedReviewGroups = new Map();

function hasQuickReview() {
  const overview = review.overview || {};
  return arr(overview.verified).length || arr(overview.gaps).length || arr(review.groups).length ||
    cards().some(card => card.kind === "finding" && card.change !== "removed");
}

function reviewGroups(list, includeDetails = false) {
  const remaining = new Map(list.map(card => [card.id, card]));
  const groups = [];
  for (const group of arr(review.groups)) {
    const items = arr(group.cards).flatMap(id => {
      const card = remaining.get(id);
      remaining.delete(id);
      return card ? [card] : [];
    });
    if (items.length || (includeDetails && (group.table || group.description))) {
      groups.push({ ...group, key: "group:" + group.id, items });
    }
  }
  const ungrouped = [...remaining.values()];
  const findings = ungrouped.filter(card => card.kind === "finding");
  const other = ungrouped.filter(card => card.kind !== "finding");
  if (findings.length) groups.push({ key: "findings", title: "Findings", items: findings });
  if (other.length) groups.push({ key: "changes", title: groups.length ? "Other changes" : "Changes", items: sortCards(other) });
  const isFinding = card => card.kind === "finding";
  for (const group of groups) {
    group.findings = group.items.filter(isFinding).length;
    group.items.sort((a, b) => Number(isFinding(b)) - Number(isFinding(a)));
  }
  return groups.sort((a, b) => Number(Boolean(b.findings)) - Number(Boolean(a.findings)));
}

function orderedReviewCards(list) {
  if (!hasQuickReview()) return sortCards(list);
  const ordered = reviewGroups(list).flatMap(group => group.items);
  return [...ordered.filter(card => card.kind === "finding"), ...ordered.filter(card => card.kind !== "finding")];
}

function summaryActions(hasChanges) {
  const findings = staticReview
    ? orderedReviewCards(cards().filter(card => card.kind === "finding" && card.change !== "removed" && card.change !== "pending"))
    : pendingFindings();
  const first = findings[0];
  const count = findings.length;
  if (!first && !hasChanges) return null;
  return el("div", { class: "quick-actions" },
    first && btn(["Review " + count + (count === 1 ? " finding" : " findings"), icon("arrow", 16)], () => go(first.id),
      { class: "btn yellow", "data-focus": "quick-start" }),
    hasChanges && btn([icon("summary", 16), "All changes"], () => go("summary", { changes: true }),
      { class: "btn", "data-focus": "quick-changes" }));
}

function quickGroupItem(card) {
  const finding = card.kind === "finding";
  const decision = finding ? WORD[reviewDecision(card)?.kind] : WORD[verdictOf(card)?.kind];
  return el("li", {},
    btn([el("span", { class: "quick-item-title" }, card.title),
      decision && el("span", { class: "quick-item-decision" }, decision), icon("right", 15)],
    () => go(card.id), { class: "quick-item", "data-focus": "quick-card:" + card.id }));
}

function quickTable({ title, columns, rows }) {
  return el("div", { class: "quick-table-wrap scroll", role: "region", "aria-label": title || "Review table", tabindex: "0" },
    el("table", { class: "quick-table" }, el("caption", {}, title || "Review table"),
      el("thead", {}, el("tr", {}, columns.map(label => el("th", { scope: "col" }, label)))),
      el("tbody", {}, rows.map(row => el("tr", {}, row.map((value, i) => el(i ? "td" : "th", i ? {} : { scope: "row" }, value)))))));
}

function quickGroup(group, expanded) {
  const summary = el("summary", { "data-focus": "quick-group:" + group.key },
    icon("right", 14, 2),
    el("span", { class: "quick-group-title" }, group.title),
    el("span", { class: "quick-group-count" }, group.findings
      ? group.findings + (group.findings === 1 ? " finding" : " findings")
      : group.items.length ? group.items.length + (group.items.length === 1 ? " change" : " changes") : ""));
  const details = el("details", { class: "quick-group" + (group.findings ? " has-findings" : ""), "data-review-group": group.key,
    open: expandedReviewGroups.get(group.key) ?? expanded }, summary,
    el("div", { class: "quick-group-body" },
      group.description && el("p", { class: "quick-group-description" }, group.description),
      group.items.length && el("ul", { class: "quick-items" }, group.items.map(quickGroupItem)),
      group.table && quickTable(group.table)));
  summary.addEventListener("click", () => expandedReviewGroups.set(group.key, !details.open));
  return details;
}

function renderSummary() {
  const t = review.ticket || {};
  const c = review.commits || {};
  const list = journeys();
  const grouped = hasQuickReview();
  const hasChanges = cards().some(card => card.change !== "removed") ||
    arr(review.groups).some(group => group.table || group.description) ||
    sweepItems().length || arr(review.undeclared).length;
  const pending = arr(review.feedback).filter(f => isWebFollowUp(f) && !f.answer).length;
  for (const id of S.flowZoom.keys()) if (!list.some(j => j.id === id)) S.flowZoom.delete(id);
  if (!list.length) Object.assign(S, { journey: null, step: null, full: false });

  const preparing = agentState.reviewer === "queued" || agentState.reviewer === "preparing";
  const intro = el("div", { class: "intro review-intro" },
    el("div", { class: "intro-labels" }, el("span", { class: "kicker" }, grouped ? "Quick Review" : "Summary"),
      evidenceButton(), summaryActions(hasChanges)),
    el("h1", {}, review.headline || (review.summary ? "What this branch changes" : "Preparing the review")),
    el("div", { class: "meta" },
      el("span", {}, t.found ? "Ticket · " + (t.title || t.reference) : "No ticket found"),
      c.mergeBase && el("span", { class: "mono", title: c.mergeBase + " → " + c.head }, c.mergeBase.slice(0, 7) + " → " + (c.head || "").slice(0, 7)),
      el("span", {}, "Round " + review.round)),
    review.summary ? el("p", { class: "lead summary-description" }, el("span", {}, review.summary))
      : el("p", { class: "lead" }, "The agent is still recording what this branch changes. This page updates on its own."));
  return el("div", { class: grouped ? "stack quick-review" : "stack" }, intro,
    captureStatusNotice(true),
    list.length && renderFlows(list),
    !staticReview && preparing && el("p", { class: "note", role: "status" }, icon("clock", 16), "Review in progress"),
    !staticReview && (pending || agentState.reviewer === "failed") && agentConnectionPrompt({ pending }));
}

function renderChangeList() {
  const groups = reviewGroups(cards().filter(card => card.change !== "removed"), true);
  const loose = arr(review.undeclared).filter(f => !cards().some(card => card.key === f.key || card.id === f.key));
  const extras = [
    ...sweepItems().map(item => el("button", { type: "button", class: "tile changed", onclick: () => go(item.id) },
      el("span", { class: "tile-top" }, tag("changed", "Visual sweep")),
      el("span", { class: "tile-title" }, item.title), el("span", { class: "tile-sub" }, "Captured to catch side effects. Nothing to approve."))),
    ...loose.map(f => el("div", { class: "tile" },
      el("span", { class: "tile-top" }, el("span", { class: "flag" }, icon("flag", 12), "Not listed by the author")),
      el("span", { class: "tile-title" }, f.title), el("span", { class: "tile-sub" }, "Found in the diff. The agent has not described it yet.")))
  ];
  return el("section", { class: "stack", "aria-labelledby": "all-changes-title" },
    el("header", { class: "change-list-header" },
      el("h1", { id: "all-changes-title", tabindex: "-1" }, "All changes"),
      btn("Back to summary", () => go("summary"), { class: "btn" })),
    groups.length && el("div", { class: "quick-groups" }, groups.map(group => quickGroup(group, groups.length === 1 || Boolean(group.findings)))),
    extras.length && el("section", { class: "section", "aria-labelledby": "also" },
      el("h2", { class: "kicker", id: "also" }, "Also in this branch"), el("div", { class: "grid2" }, extras)),
    !groups.length && !extras.length && el("p", { class: "lead" }, "No changes recorded."),
    renderStates());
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
  return el("section", { class: "review-flows", "aria-label": "Flows", id: "review-flows", tabindex: "-1", "data-focus": "quick-jump-flow" },
    !S.full && el("header", { class: "flow-section-head" }, el("h2", {}, "Flow"), legend),
    list.map(j => renderFlow(j, S.full && j === selected ? legend : null)));
}

function renderFlow(j, legend) {
  const active = S.journey === j.id;
  const full = active && S.full;
  const vertical = narrowFlow.matches && !full;
  const lay = layout(j, vertical);
  if (active && S.step && !lay.byId.has(S.step)) S.step = null;
  const step = active ? S.step : null;
  const board = vertical ? renderFlowPath(j, lay, step) : renderFlowBoard(j, lay, step);
  const toggleFull = () => {
    Object.assign(S, { journey: j.id, step, full: !full });
    render();
    if (!S.full) {
      revealSelectedStep();
      $(flowId(j.id))?.querySelector(".flow-full-toggle")?.focus({ preventScroll: true });
    }
  };
  const diagramAction = full ? "Exit full screen" : vertical ? "Open diagram" : "Full screen";
  const head = el("figcaption", { class: "flow-head" },
    el("div", { class: "flow-caption" }, el("h3", { class: "flow-title", tabindex: "-1" }, j.title),
      j.role && tag("flow-role", j.role)),
    legend,
    el("div", { class: "flow-controls" }, !vertical && renderFlowZoom(j.id, board, full ? 125 : 100),
      btn([icon(full ? "exitFull" : "full", 16, 1.8), vertical && diagramAction], toggleFull,
        { class: "btn flow-full-toggle" + (vertical ? "" : " icon"), "aria-pressed": String(full), "aria-label": diagramAction,
          title: diagramAction, "data-focus": "full:" + j.id })));
  return el("figure", { id: flowId(j.id), class: "flow" + (full ? " full" : ""), "aria-label": "Flow: " + j.title,
    inert: S.full && !full, onkeydown: event => { if (full && event.key === "Escape") toggleFull(); } },
  head, board, !vertical && renderInspector(j, lay, step));
}

function flowNodeTitle(j, node) {
  return node.pill ? node.members.map(id => stepTitle(j, id)).join(", ") : node.info.step.title;
}

function chooseFlowStep(j, node, event, toggle = true) {
  const selected = toggle && S.journey === j.id && S.step === node.id;
  S.journey = j.id;
  S.step = selected ? null : node.id;
  render("pushState");
  if (!S.step) return;
  if (event.detail === 0) $(flowStepTitleId(j.id))?.focus({ preventScroll: true });
  revealSelectedStep();
}

function flowNodeButton(j, lay, node, step, style) {
  const info = node.info;
  const title = flowNodeTitle(j, node);
  const status = node.pill ? "no change" : STATUS_WORD[info.status];
  const label = [title, status, info?.noShot && "no screenshot", info?.reviewItems, info?.findingCue,
    info?.otherOutcomes, info?.linked && "linked flow"].filter(Boolean).join(", ");
  const next = style ? lay.edges.filter(edge => edge.a === node.id).map(edge =>
    [edge.label, "→", flowNodeTitle(j, lay.byId.get(edge.b))].filter(Boolean).join(" ")) : [];
  const variant = node.pill ? "pill same" : info.status + (info.noShot ? " noshot" : "");
  const content = node.pill ? [el("span", { class: "ftitle" }, node.members.length + " steps"),
    el("span", { class: "fcue" }, "No change")] : (node.content || flowNodeContent(info));
  return el("button", {
    type: "button", class: "fnode " + variant + (style ? "" : " flow-path-node"), style,
    "aria-pressed": String(step === node.id), "aria-label": label + (next.length ? ". Next: " + next.join("; ") : ""),
    "aria-controls": (style || step === node.id) && flowDetailsId(j.id),
    "data-focus": "node:" + encodeURIComponent(j.id) + ":" + node.id,
    onclick: event => chooseFlowStep(j, node, event)
  }, content);
}

function renderFlowPath(j, lay, step) {
  const main = lay.nodes.filter(node => node.row === 0);
  const shown = new Set(main.map(node => node.id));
  const incoming = new Map(lay.edges.filter(edge => edge.main).map(edge => [edge.b, edge]));
  const motion = edge => el("div", { class: "flow-motion" }, icon("arrow", 15), edge.label);
  const renderNode = (node, edge) => el("li", {},
    edge && motion(edge),
    flowNodeButton(j, lay, node, step),
    step === node.id && renderInspector(j, lay, step),
    renderBranches(node));
  const renderBranches = node => {
    const alternatives = lay.edges.filter(edge => edge.a === node.id && !edge.main);
    if (!alternatives.length) return null;
    return el("ul", { class: "flow-alternatives", "aria-label": "Other paths" }, alternatives.map(edge => {
      const target = lay.byId.get(edge.b);
      if (!shown.has(target.id)) {
        shown.add(target.id);
        return renderNode(target, edge);
      }
      const back = target.row < node.row || (target.row === node.row && target.col < node.col);
      return el("li", {}, btn([icon("arrow", 15), el("span", {}, edge.label,
        el("strong", {}, flowNodeTitle(j, target)))], event => chooseFlowStep(j, target, event, false),
      { class: "flow-crossing" + (back ? " back" : "") }));
    }));
  };
  const track = el("ol", { class: "flow-track", "aria-label": "Main path" }, main.map(node => renderNode(node, incoming.get(node.id))));
  const detached = [];
  for (const node of lay.nodes) {
    if (shown.has(node.id)) continue;
    shown.add(node.id);
    detached.push(renderNode(node));
  }
  return el("div", { class: "flow-path" }, track,
    detached.length > 0 && el("ul", { class: "flow-track flow-detached", "aria-label": "Other steps" }, detached));
}

narrowFlow.addEventListener("change", () => {
  if (review && S.view === "summary" && !S.code && !S.full) renderReviewUpdate();
});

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
  for (const node of lay.nodes) {
    canvas.append(flowNodeButton(j, lay, node, selectedStep,
      { left: node.x + "px", top: node.y + "px", width: node.w + "px", height: node.h + "px" }));
  }
  return canvas;
}
function flowNodeContent({ status, step, reviewItems, otherOutcomes, findingCue, linked }) {
  const cues = [reviewItems, otherOutcomes].filter(Boolean).map(text => el("span", { class: "fcue" }, text));
  if (findingCue) cues.unshift(el("span", { class: "fcue finding-cue" }, icon("flag", 11, 2), findingCue));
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
  if (!n) return el("div", { id, hidden: true });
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
  const links = i.findings.map(card => ["Finding", card.title, () => openAt(card.id), null, findingStatus(card)]);
  for (const effect of i.effects) {
    const card = effect.card && cardById(effect.card);
    if (card?.kind === "finding") continue;
    links.push([EFFECT_WORD[effect.kind] || "Effect", effect.label, card ? () => openAt(card.id) : null]);
  }
  for (const id of arr(step.cards)) {
    const card = cardById(id);
    if (!card || card.kind === "finding") continue;
    const at = first && cardForShot(first, [id]);
    links.push([KIND_LABEL[card.kind] || card.kind, card.title, () => openAt(id, at?.card.id === id ? at.key : null)]);
  }
  for (const s of i.shots.slice(1)) {
    links.push(["Also seen", s.shot.title, event => showScreenshots(s.shot, event.currentTarget), s.ref]);
  }
  const linked = step.journey && journeys().find(x => x.id === step.journey);
  if (linked) links.push(["Flow", linked.title, () => selectFlow(linked.id)]);
  const own = arr(step.cards).map(cardById).find(card => card && card.kind !== "finding");
  const shotAt = first && cardForShot(first, own ? [own.id] : []);
  const effectCard = i.effects.map(e => cardById(e.card)).find(Boolean);
  const target = own ? { card: own, key: shotAt?.card === own ? shotAt.key : null }
    : shotAt || (effectCard && { card: effectCard });
  return el("section", region, el("div", { class: "insp" },
    first && screenshotPreviews(first.shot, step.id, i.status === "new"),
    el("div", { class: "insp-body" },
      heading(i.status, step.title),
      el("p", { class: "insp-text" }, text + (i.noShot ? " Vire has no screenshot of it." : "")),
      links.length && el("div", { class: "links" }, links.map(([kind, label, run, shotRef, decision]) => el(run ? "button" : "div",
        { class: decision ? "link finding-link" : "link", type: run ? "button" : null, onclick: run, "aria-haspopup": shotRef && "dialog",
          "data-focus": shotRef && "step-shot:" + step.id + ":" + shotRef },
        el("span", { class: "kind" }, kind), el("span", { class: "text" }, label, decision && el("span", { class: "finding-decision" }, decision)),
        run && icon(shotRef ? "full" : "right", 14, 2, { stroke: "var(--muted)" }))))),
    target && target.card.kind !== "finding" && btn(["Review this step", icon("arrow", 15)], () => openAt(target.card.id, target.key), { class: "btn strong" })));
}

function screenshotPreviews(frame, stepId, isNew) {
  const focusKey = "step-preview:" + stepId + ":";
  const preview = (side, label) => screenshotButton(frame, side, {
    class: "thumb" + (side === "after" ? " after" : ""), "aria-label": "Open " + side + " screenshot", "data-focus": focusKey + side
  },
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
  const older = feedbackFor(card).findLast(f => f.revision < card.revision && (f.action === "suggest" || f.action === "request-fix") && f.text);
  if (older) notes.push(["ask", verdictIcon(VERDICT[older.action]),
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
function renderPairText(card) {
  const pair = pairText(card);
  if (!pair.length) return null;
  const comparison = Boolean(card.before || card.after);
  return el("dl", { class: comparison ? "before-after" : "pair-text" }, pair.map(([label, text], index) => {
    const tone = index === 1 ? "now" : null;
    const fields = [el("dt", { class: tone }, label), el("dd", { class: tone }, text)];
    return comparison ? el("div", { class: tone }, fields) : fields;
  }));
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
    ["Review decisions", notes.length && el("div", { class: "history" }, notes.map(f => el("div", {},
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
  startFeedback("question");
}

function startFeedback(kind, draft = "") {
  Object.assign(S, { compose: kind, draft, marking: false, box: null });
  render();
  $("note").focus();
}

function renderConversation(card) {
  const conversation = feedbackFor(card).filter(f => f.action === "question" || isChangeRequest(f));
  const hasQuestions = conversation.some(f => f.action === "question");
  const canAsk = decidable(card) && !S.compose;
  if (!conversation.length && !(canAsk && card.kind !== "finding" && verdictOf(card))) return null;
  return el("section", { class: "conversation", id: "conversation", "aria-labelledby": "conversation-title" },
    el("div", { class: "conversation-head" },
      el("h2", { id: "conversation-title" }, conversation.some(isChangeRequest) ? "Conversation" : "Questions"),
      canAsk && btn(hasQuestions ? "Ask a follow-up" : "Ask a question", startQuestion,
        { class: "btn", "data-focus": "follow-up" })),
    !S.compose && conversation.some(f => isWebFollowUp(f) && !f.answer) && agentConnectionPrompt(),
    conversation.map(f => {
      const [status, label] = feedbackStatus(f);
      return el("div", { class: "conversation-turn" },
        el("div", { class: "conversation-meta" },
          el("strong", {}, f.action === "question" ? "Reviewer" : "Change requested"),
          f.revision !== card.revision && el("span", {}, "Earlier version"),
          el("span", { class: "conversation-status " + status, role: "status" }, label)),
        el("p", { class: "conversation-text" }, f.text),
        f.image && f.box && markedAreaButton(f),
        f.answer && el("div", { class: "conversation-answer" },
          el("strong", {}, "Agent"), el("p", { class: "conversation-text" }, f.answer.text)));
    }));
}

const itemsWithNotes = new Map();
const notesButtonLabel = hasNotes => [icon("notes", 17, 1.65), hasNotes ? "My notes" : "Add note"];

async function loadItemNotes(item) {
  const res = await fetch(reviewResource("notes?" + new URLSearchParams({ item })));
  if (!res.ok) throw new Error("Couldn’t load notes for this item.");
  return res.json();
}

function showNotePresence(item, hasNotes) {
  itemsWithNotes.set(item, hasNotes);
  const button = $("open-item-notes");
  if (button?.dataset.item === item) {
    button.toggleAttribute("data-has-notes", hasNotes);
    fill(button, notesButtonLabel(hasNotes));
  }
}

function itemNotesButton(item) {
  if (!itemsWithNotes.has(item.id)) {
    itemsWithNotes.set(item.id, false);
    loadItemNotes(item.id).then(result => showNotePresence(item.id, result.notes.length > 0)).catch(() => {});
  }
  return btn(notesButtonLabel(itemsWithNotes.get(item.id)), event => openItemNotes(item, event.currentTarget), {
    id: "open-item-notes", "data-item": item.id, "data-focus": "item-notes",
    "data-has-notes": itemsWithNotes.get(item.id),
    "aria-haspopup": "dialog", "aria-controls": "item-notes-dialog"
  });
}

async function openItemNotes(item, trigger) {
  const dialog = $("item-notes-dialog");
  const header = el("header", { class: "dialog-header" }, el("h2", { id: "item-notes-title" }, "My notes"), closeDialogButton(dialog));
  const subtitle = el("p", { class: "item-note-title" }, item.title);
  const loading = el("p", { class: "item-note-hint", role: "status" }, "Opening notes…");
  fill(dialog, header, subtitle, loading);
  dialog.showModal();
  dialog.addEventListener("close", () => {
    delete dialog.dataset.dirty;
    restoreDialogFocus(trigger);
  }, { once: true });
  try {
    const data = await loadItemNotes(item.id);
    if (!dialog.open || !dialog.contains(loading)) return;
    showNotePresence(item.id, data.notes.length > 0);
    loading.replaceWith(renderNoteEditor(dialog, item.id, data));
    $("item-note-text").focus({ preventScroll: true });
  } catch (error) {
    if (!dialog.open || !dialog.contains(loading)) return;
    loading.className = "item-note-error";
    loading.textContent = error.message;
  }
}

function renderNoteEditor(dialog, item, data) {
  const versionLabel = note => /^\d+$/.test(note.version) ? "Earlier version " + note.version :
    "Earlier capture · " + new Date(note.updated).toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });
  const earlier = data.notes.filter(note => note.version !== data.version);
  const versions = earlier.length ? el("select", { id: "item-note-version" },
    data.version && el("option", { value: data.version }, "Current version"),
    earlier.map(note => el("option", { value: note.version }, versionLabel(note)))) : null;
  const text = el("textarea", { id: "item-note-text", "aria-label": "Note", "aria-describedby": "item-note-hint",
    maxlength: 4000, rows: 5, placeholder: "What do you want to remember?" });
  const message = el("p", { class: "item-note-error", role: "alert", hidden: true });
  const drafts = new Map();
  const save = el("button", { class: "btn yellow", type: "submit" }, "Save note");
  let version, saved, sending = false;
  const update = () => {
    const value = text.value.trim();
    const removing = saved && !value;
    save.disabled = sending || value === (saved?.text || "");
    save.textContent = sending ? "Saving…" : removing ? "Remove note" : "Save note";
    save.classList.toggle("yellow", !removing);
    save.classList.toggle("remove-note", Boolean(removing));
    dialog.toggleAttribute("data-dirty", Array.from(drafts).some(([id, draft]) =>
      draft.trim() !== (data.notes.find(note => note.version === id)?.text || "")));
  };
  const selectVersion = () => {
    version = versions ? versions.value : data.version;
    saved = data.notes.find(note => note.version === version);
    text.value = drafts.get(version) ?? saved?.text ?? "";
    message.hidden = true;
    update();
  };
  versions?.addEventListener("change", selectVersion);
  text.addEventListener("input", () => { drafts.set(version, text.value); update(); });
  selectVersion();
  const form = el("form", { class: "item-note-form", onsubmit: async event => {
    event.preventDefault();
    if (save.disabled) return;
    const value = text.value.trim();
    sending = text.disabled = true;
    if (versions) versions.disabled = true;
    message.hidden = true;
    update();
    try {
      await post("notes", { item, version, text: value, updated: saved?.updated || "" });
      showNotePresence(item, Boolean(value) || data.notes.some(note => note.version !== version));
      if (dialog.open && dialog.contains(form)) dialog.close();
      toast(value ? "Note saved." : "Note removed.");
    } catch (error) {
      message.textContent = error.message;
      message.hidden = false;
    } finally {
      sending = text.disabled = false;
      if (versions) versions.disabled = false;
      if (dialog.open && dialog.contains(form)) update();
    }
  } },
    versions && el("div", { class: "item-note-version" }, el("label", { for: versions.id }, "Version"), versions),
    text, el("p", { id: "item-note-hint", class: "item-note-hint" }, "Private to this local review. Your AI agent can look it up for context."),
    message, el("div", { class: "item-note-actions" }, btn("Cancel", () => dialog.close()), save));
  return form;
}

function renderItem(item) {
  const card = item.sweep ? null : item;
  const finding = card?.kind === "finding";
  const frames = framesFor(item);
  const shot = finding && frames.find(frame => frame.kind === "shot" && frame.e.status !== "unverified" &&
    !frame.e.flaky && (frame.before || frame.after));
  const codeButton = card && itemCodeButton(card);
  const notesButton = !staticReview && itemNotesButton(item);
  const viewShots = shot && btn([icon("full", 15), "View screenshots"], event => showScreenshots(shot, event.currentTarget),
    { class: "btn", "aria-haspopup": "dialog", "data-focus": "finding-screenshots" });
  const head = el("div", { class: "item-head" },
    card && itemNotes(card).map(([cls, name, text]) => el("p", { class: "note " + cls }, icon(name, 15, 1.8), text)),
    item.sweep && el("p", { class: "note" }, icon("clock", 15, 1.8), "Visual sweep: Vire captured this page to catch side effects. There is nothing to approve."),
    el("div", { class: "item-title" }, el("h1", {}, item.title),
      (codeButton || viewShots || notesButton) && el("div", { class: "item-tools" }, viewShots, codeButton, notesButton)),
    finding ? renderFindingFacts(card) : card && renderPairText(card));
  const parts = [head, card && !staticReview && renderConversation(card)];
  if (frames.length) parts.push(renderStage(item, frames));
  else S.frame.delete(item.id);
  parts.push(captureStatusNotice());
  if (card) {
    parts.push(el("div", { class: "details" },
      el("button", { type: "button", class: "disclose", "aria-expanded": String(S.details), "aria-controls": "item-details", "data-focus": "details",
        onclick: () => toggleDetails(card.id) }, "Details", icon("right", 16, 2)),
      el("dl", { class: "facts", id: "item-details", hidden: !S.details }, S.details && detailRows(card).flatMap(([label, value, menu]) =>
        [el("dt", { class: menu && "detail-file-label" }, label, menu), el("dd", {}, value)]))));
  }
  return el("div", { class: "stack", style: { gap: "22px" } }, parts);
}

function renderFindingFacts(card) {
  const [status, description] = {
    verified: ["Verified", "Observed in captured evidence"],
    inferred: ["Inferred", "Based on the code changes"],
    unverified: ["Unverified", "The author reported this"]
  }[card.status] || ["Unverified", "No evidence status recorded"];
  return el("div", { class: "finding-facts" },
    el("p", { class: "finding-evidence" }, el("strong", {}, status), description),
    el("dl", {}, [
      ["scenario", "Scenario", card.scenario],
      ["expected", "Expected result", card.expected],
      ["failure", status === "Verified" ? "Observed failure" : "Likely failure", card.failure]
    ].map(([kind, label, value]) => el("div", { class: kind }, el("dt", {}, label), el("dd", {}, value)))));
}

function renderStage(item, frames) {
  const f = currentFrame(item, frames);
  const index = frames.indexOf(f);
  S.frame.set(item.id, f.key);
  const setFrame = i => { S.frame.set(item.id, frames[i].key); S.box = S.box && S.box.key === frames[i].key ? S.box : null; render(); };
  const isShot = f.kind === "shot" && Boolean(f.before || f.after);
  const isText = f.kind === "text";
  const fullText = S.fullText.has(f.key);
  const can = { pair: true, swipe: isShot && Boolean(f.before && f.after), diff: isShot && Boolean(f.highlight) };
  const mode = S.marking ? "pair" : can[S.mode] ? S.mode : "pair";
  const title = frames.length > 1 ? el("label", { class: "frame-picker" }, "Evidence",
    el("select", { "data-focus": "frame-picker", onchange: event => setFrame(event.currentTarget.selectedIndex) },
      frames.map((frame, i) => el("option", { selected: i === index }, (i + 1) + ". " + frame.title)))) : f.title;
  const head = el("div", { class: "stage-head" },
    el("div", { class: "frame-title" }, title,
      f.kind === "shot" && f.changedPixels === 0 && el("span", { class: "muted" }, "No change"),
      isText && f.label && el("span", { class: "muted" }, f.label)),
    el("div", { class: "grow" }),
    isText && el("div", { class: "tabs", role: "group", "aria-label": "Text comparison" },
      [["Changes", false], ["Full text", true]].map(([label, full]) => btn(label, () => {
        if (full === fullText) return;
        if (full) S.fullText.add(f.key); else S.fullText.delete(f.key);
        render();
      }, { class: "seg", "aria-pressed": String(full === fullText), "data-focus": "text-mode:" + full }))),
    isShot && el("div", { class: "tabs", role: "group", "aria-label": "How to compare" },
      [["pair", "Side by side"], ["swipe", "Swipe"], ["diff", "Pixel diff"]].map(([key, label]) => el("button", { type: "button", class: "seg",
        "aria-pressed": String(mode === key), disabled: !can[key], "data-focus": "mode:" + key,
        onclick: () => { S.mode = key; S.marking = false; render(); } }, label))),
    isShot && !S.marking && btn([icon("full", 15), "Enlarge"], event => showScreenshots(f, event.currentTarget, mode),
      { class: "btn", "aria-haspopup": "dialog", "data-focus": "stage-preview:" + f.key }));
  let body;
  if (isText) body = fullText ? fullTextEvidence(f) : textEvidenceDiff(f);
  else if (!isShot) body = el("div", { class: "shot missing problem-text" }, f.e?.problem || "Vire has not captured this yet.");
  else if (mode === "swipe") body = swipeView(f, S.swipe, {
    onInput: value => { S.swipe = value; }, onChange: () => writeReviewLocation()
  });
  else if (mode === "diff") body = pixelDiffView(f, { expandable: true });
  else body = pairView(f);
  const notes = [
    f.e?.problem && (isShot || isText) && el("p", { class: "stage-note warn" }, f.e.problem),
    f.e && f.e.flaky && el("p", { class: "stage-note warn" }, "Captures of this differed between runs, so treat it as unsure.")
  ];
  return el("section", { class: "stage", "aria-label": "What Vire captured" }, head, el("div", { class: "stage-in" }, body, notes));
}

function fullTextEvidence({ before, after }) {
  const side = (title, raw, current) => el("div", { class: current ? "after" : null }, el("span", {}, title),
    el("pre", { class: "code scroll" + (current ? " now" : ""), tabindex: "0", "aria-label": title }, raw ?? ""));
  return el("div", { class: "code-pair" }, side("Before", before), side("After", after, true));
}

function capturedTextLines(text) {
  return text === "" ? [] : text.replace(/\r\n/g, "\n").split("\n");
}

function sharedTextEdges(before, after) {
  const limit = Math.min(before.length, after.length);
  let head = 0, tail = 0;
  while (head < limit && before[head] === after[head]) head++;
  while (tail < limit - head && before[before.length - 1 - tail] === after[after.length - 1 - tail]) tail++;
  return { head, tail };
}

function compareCapturedLines(before, after) {
  const { head, tail } = sharedTextEdges(before, after);
  const oldEnd = before.length - tail, newEnd = after.length - tail;
  const height = oldEnd - head, width = newEnd - head;
  const stride = width + 1;
  // Captures can contain thousands of very short lines. Bound the alignment work.
  const align = height && width && (height + 1) * stride <= 1_000_000;
  const lengths = align ? new Uint16Array((height + 1) * stride) : null;
  if (lengths) for (let y = height - 1; y >= 0; y--) {
    for (let x = width - 1; x >= 0; x--) {
      const cell = y * stride + x;
      lengths[cell] = before[head + y] === after[head + x] ? lengths[cell + stride + 1] + 1
        : Math.max(lengths[cell + stride], lengths[cell + 1]);
    }
  }
  const rows = [];
  let old = 0, next = 0;
  function push(mark) {
    const text = mark === "+" ? after[next] : before[old];
    rows.push({ mark, text, old: mark === "+" ? null : ++old, next: mark === "-" ? null : ++next });
  }
  function nearby(lines, from, end, text) {
    for (let i = from + 1; i < Math.min(end, from + 17); i++) {
      if (lines[i] === text) return i - from;
    }
    return Infinity;
  }
  while (old < head) push(" ");
  while (old < oldEnd && next < newEnd) {
    if (before[old] === after[next]) push(" ");
    else if (lengths) {
      const cell = (old - head) * stride + next - head;
      push(lengths[cell + stride] >= lengths[cell + 1] ? "-" : "+");
    } else {
      const removed = nearby(before, old, oldEnd, after[next]);
      const added = nearby(after, next, newEnd, before[old]);
      if (removed === Infinity && added === Infinity) {
        push("-");
        push("+");
      } else push(removed <= added ? "-" : "+");
    }
  }
  while (old < oldEnd) push("-");
  while (next < newEnd) push("+");
  while (old < before.length) push(" ");
  return rows;
}

function evidenceLinePair(before, after) {
  const beforeChars = Array.from(before.text), afterChars = Array.from(after.text);
  const { head, tail } = sharedTextEdges(beforeChars, afterChars);
  const context = 64;
  for (const [row, chars] of [[before, beforeChars], [after, afterChars]]) {
    const end = chars.length - tail;
    row.parts = [head > context && "…", chars.slice(Math.max(0, head - context), head).join(""),
      end > head && el("mark", { class: "evidence-edit" }, chars.slice(head, end).join("")),
      chars.slice(end, end + context).join(""), tail > context && "…"];
  }
}

function textEvidenceDiff({ before = "", after = "", e }) {
  const oldLines = capturedTextLines(before), newLines = capturedTextLines(after);
  const rows = compareCapturedLines(oldLines, newLines);
  const changes = rows.flatMap((row, i) => row.mark === " " ? [] : [i]);
  if (!changes.length) {
    const message = !before && !after ? "There is no captured text to compare."
      : before === after ? "The captured text is the same on both sides." : "Only the line endings differ.";
    return el("p", { class: "text-evidence-message" }, message);
  }

  const limit = 400;
  const shown = new Set();
  for (const index of changes.slice(0, limit)) {
    for (let i = Math.max(0, index - 2); i <= Math.min(rows.length - 1, index + 2); i++) shown.add(i);
  }
  const content = [];
  function addRows(block) {
    const removed = block.filter(row => row.mark === "-"), added = block.filter(row => row.mark === "+");
    if (removed.length === added.length) removed.forEach((row, i) => evidenceLinePair(row, added[i]));
    content.push(...diffLines([...removed, ...added], "inline"));
  }
  let block = [], hidden = 0;
  for (let i = 0; i < (changes[limit] ?? rows.length); i++) {
    const row = rows[i];
    if (row.mark !== " ") {
      if (hidden) content.push(unchangedEvidenceLines(hidden));
      hidden = 0;
      block.push(row);
      continue;
    }
    if (block.length) {
      addRows(block);
      block = [];
    }
    if (!shown.has(i)) hidden++;
    else {
      if (hidden) content.push(unchangedEvidenceLines(hidden));
      hidden = 0;
      if (row.text.length > 150) row.text = row.text.slice(0, 150) + "…";
      content.push(diffLine("inline", row));
    }
  }
  if (block.length) addRows(block);
  if (hidden) content.push(unchangedEvidenceLines(hidden));
  const request = e?.kind === "http" && !shown.has(0) && oldLines[0] === newLines[0] && /^[A-Z]+ \/\S+$/.test(oldLines[0]) ? oldLines[0] : "";
  const oldStatus = oldLines[oldLines.indexOf("") + 1], newStatus = newLines[newLines.indexOf("") + 1];
  const sharedStatus = oldStatus === newStatus && /^\d{3}(?: |$)/.test(oldStatus) ? oldStatus : "";
  return el("div", { class: "text-evidence" },
    request && el("p", { class: "text-evidence-request mono" }, [request, sharedStatus].filter(Boolean).join(" · ")),
    el("div", { class: "diff-pane text-evidence-diff mono scroll", role: "region", tabindex: "0", "aria-label": "Captured text changes" }, content),
    changes.length > limit && el("p", { class: "stage-note" }, "Showing the first " + limit + " changed lines. Open Full text to see the rest."));
}

function unchangedEvidenceLines(count) {
  return el("div", { class: "text-evidence-gap" }, count === 1 ? "1 unchanged line hidden" : count + " unchanged lines hidden");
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
function screenshotButton(frame, view, attrs, ...children) {
  return btn(children, event => showScreenshots(frame, event.currentTarget, view), { ...attrs, "aria-haspopup": "dialog" });
}
function showScreenshots(frame, trigger, initialView = "pair") {
  const dialog = $("screenshot-dialog");
  const sides = [["before", "Before", "ArrowLeft"], ["after", "After", "ArrowRight"]].filter(([key]) => frame[key]);
  const paired = sides.length === 2;
  const views = [...sides];
  if (paired) views.push(["pair", "Compare"], ["swipe", "Swipe"]);
  if (paired || frame.highlight) views.push(["diff", "Pixel diff"]);
  const images = el("div", { class: "screenshot-images" }, sides.map(([key, label]) =>
    el("figure", { "data-side": key }, el("figcaption", {}, label), el("img", { src: reviewResource(frame[key]), alt: label + ": " + frame.title }))));
  const swipe = paired && swipeView(frame, S.swipe);
  const pixels = frame.highlight && pixelDiffView(frame);
  let currentView;
  const controls = views.length > 1 ? el("div", { class: "tabs", role: "group", "aria-label": "Screenshot view" },
    views.map(([key, label, shortcut]) => btn(label, () => selectView(key), {
      class: "seg", "data-view": key, disabled: key === "diff" && !pixels, "aria-keyshortcuts": shortcut,
      title: shortcut && label + (key === "before" ? " (←)" : " (→)")
    }))) : null;
  const flip = paired && btn("Flip", () => selectView(currentView === "before" ? "after" : "before"),
    { class: "btn strong", "aria-label": "Flip between before and after", title: "Flip between before and after" });
  const viewStatus = controls && el("span", { class: "visually-hidden", role: "status" });
  function selectView(view) {
    if (view === currentView) return;
    const singleSide = view === "before" || view === "after";
    const scrollTop = singleSide && (currentView === "before" || currentView === "after") ? dialog.scrollTop : 0;
    currentView = view;
    images.hidden = !singleSide && view !== "pair";
    images.classList.toggle("compare", view === "pair");
    for (const figure of images.children) figure.hidden = singleSide && figure.dataset.side !== view;
    if (swipe) swipe.hidden = view !== "swipe";
    if (pixels) pixels.hidden = view !== "diff";
    if (controls) for (const button of controls.children) button.setAttribute("aria-pressed", String(button.dataset.view === view));
    if (viewStatus) viewStatus.textContent = { before: "Showing before", after: "Showing after", pair: "Showing before and after",
      swipe: "Showing swipe comparison", diff: "Showing pixel diff" }[view];
    dialog.scrollTop = scrollTop;
  }
  const switchWithArrow = event => {
    if (event.defaultPrevented || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey || event.target.matches("input")) return;
    const side = sides.find(([, , shortcut]) => event.key === shortcut);
    if (!side) return;
    event.preventDefault();
    if (currentView !== side[0]) selectView(side[0]);
  };
  fill(dialog, el("div", { class: "screenshot-head" }, el("h2", { id: "screenshot-title" }, frame.title),
    controls && el("div", { class: "screenshot-tools" }, controls, flip),
    closeDialogButton(dialog)), el("div", { class: "screenshot-body" }, images, swipe, pixels), viewStatus);
  selectView(initialView === "pair" && !paired ? sides[0][0] : initialView);
  dialog.addEventListener("close", () => {
    dialog.removeEventListener("keydown", switchWithArrow);
    restoreDialogFocus(trigger);
  }, { once: true });
  dialog.showModal();
  if (paired) dialog.addEventListener("keydown", switchWithArrow);
}
function pairView(f) {
  const open = side => screenshotButton(f, "pair", {
    class: "shot shot-button", "aria-label": "Open " + side + " screenshot", "data-focus": "frame-preview:" + f.key + ":" + side
  }, shotImg(f[side], ""), screenshotExpandIcon());
  const after = f.after && (S.marking ? el("div", { class: "shot" }, shotImg(f.after, "After: " + f.title)) : open("after"));
  if (after) markable(after, f);
  return el("div", { class: "pair" },
    el("figure", {}, el("figcaption", {}, "Before"),
      f.before ? open("before") : el("div", { class: "shot missing" }, "Not on the old version")),
    el("figure", {}, el("figcaption", { class: "after" }, "After", S.marking && el("span", { class: "mark-hint" }, "Drag to mark an area")),
      after || el("div", { class: "shot missing problem-text" }, "No after screenshot")));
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
function pixelDiffView(frame, { expandable = false } = {}) {
  const preview = expandable ? screenshotButton(frame, "diff", {
    class: "shot shot-button", "aria-label": "Open pixel diff", "data-focus": "frame-preview:" + frame.key + ":diff"
  }, shotImg(frame.highlight, ""), screenshotExpandIcon()) : el("img", { src: reviewResource(frame.highlight),
    alt: "After, with changed pixels in pink: " + frame.title, loading: "lazy" });
  return el("div", { class: "solo pixel-diff" }, preview, el("p", { class: "px" }, el("i", { "aria-hidden": "true" }),
    frame.changedPixels ? frame.changedPixels.toLocaleString("en-US") + " pixels changed" : "No pixels changed"));
}
function swipeView(f, position, { onInput, onChange } = {}) {
  const handle = el("div", { class: "handle", "aria-hidden": "true" }, el("span", {}, icon("swap", 14, 2.2)));
  const range = el("input", { type: "range", min: 0, max: 100, value: position, class: "range", "aria-label": "Move the divider between before and after" });
  const wrap = el("div", { class: "shot swipe" },
    shotImg(f.before, "Before: " + f.title, { "data-side": "before" }),
    shotImg(f.after, "After: " + f.title, { "data-side": "after" }), handle,
    el("span", { class: "badge left" }, "Before"), el("span", { class: "badge right" }, "After"));
  const set = value => {
    const divider = Math.round(value);
    wrap.style.setProperty("--swipe-position", divider + "%");
    range.value = divider;
    onInput?.(divider);
  };
  const at = event => { const r = wrap.getBoundingClientRect(); set(clamp((event.clientX - r.left) / r.width) * 100); };
  wrap.addEventListener("pointerdown", event => { wrap.setPointerCapture(event.pointerId); at(event); });
  wrap.addEventListener("pointermove", event => { if (event.buttons) at(event); });
  range.addEventListener("input", () => set(Number(range.value)));
  if (onChange) {
    wrap.addEventListener("pointerup", onChange);
    wrap.addEventListener("pointercancel", onChange);
    range.addEventListener("change", onChange);
  }
  set(position);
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
  if (kind !== "approve" && kind !== "accept-risk" && S.box && frame && S.box.key === frame.key) {
    body.image = S.box.image;
    body.box = { x: S.box.x, y: S.box.y, width: S.box.width, height: S.box.height };
  }
  S.sending = true;
  try {
    await post("feedback", body);
  } catch (error) {
    toast(error.message, { problem: true });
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
  } catch (error) { render(); toast("Feedback saved. Refresh the review to see it.", { problem: true }); }
}

function renderDock(item) {
  const dock = $("dock");
  if (S.changes) {
    dock.hidden = true;
    return;
  }
  const { total, done, started } = progress();
  const allDone = total > 0 && done === total;
  const finish = !staticReview && review.reviewedRound !== review.round;
  let row;
  if (!item) {
    if (hasQuickReview() && (pendingFindings().length || staticReview && todoCards().some(card => card.kind === "finding"))) {
      dock.hidden = true;
      return;
    }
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
    const fix = S.compose === "request-fix";
    const connection = agentConnectionPrompt({ composing: true });
    const color = question ? "var(--question)" : "var(--change)";
    const fillColor = question ? TONE.question : TONE.change;
    const frame = currentFrame(item);
    const canMark = frame && frame.kind === "shot" && frame.after;
    const marked = S.box && frame && S.box.key === frame.key;
    const note = el("textarea", { id: "note", rows: 2, maxlength: 8000, "aria-describedby": connection ? null : "feedback-delivery",
      placeholder: question ? "What do you want to know?" : "What should change?" });
    note.value = S.draft;
    const send = btn(fix ? "Send fix request" : "Send", () => { if (S.draft.trim()) decide(item, S.compose, S.draft.trim()); },
      { class: "btn strong", disabled: !S.draft.trim(), style: { background: fillColor, borderColor: fillColor, color: "var(--on-solid)" } });
    note.addEventListener("input", () => { S.draft = note.value; send.disabled = !S.draft.trim(); });
    row = el("div", { class: "compose" },
      el("label", { for: "note", style: { color } }, question ? "Ask a question" : fix ? "Request fix" : "Request a change"),
      connection || el("p", { id: "feedback-delivery", class: "dock-text" }, feedbackDeliveryHint()), note,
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
    const finding = item.kind === "finding";
    const ask = () => btn([icon("question", 16, 2, { stroke: "var(--question)" }), "Ask a question"], startQuestion, { class: "btn big", "data-focus": "ask" });
    const hasConversation = finding && feedbackFor(item).some(f => f.action === "question" || isChangeRequest(f));
    const v = reviewDecision(item);
    if (v) {
      const [status, label] = isWebFollowUp(v.f) ? feedbackStatus(v.f) : ["", v.f.text ? "“" + v.f.text + "”" : "Saved."];
      row = el("div", { class: "dock-row" },
        el("span", { class: "verdict" }, el("span", { class: "verdict-dot", "aria-hidden": "true", style: { background: TONE[v.kind] } }, icon(verdictIcon(v.kind), 12, 2.6)), WORD[v.kind]),
        el("span", { class: "dock-text fill " + status }, label),
        finding && !hasConversation && ask(),
        btn("Change my call", () => { S.reopen.add(item.id); render(); }, { class: "btn plain", "data-focus": "undo" }),
        allDone && finish ? btn("Finish round", finishRound, { class: "btn yellow" })
          : btn(["Next", icon("right", 15)], () => go(nextItem(item.id)), { "data-focus": "next-item" }));
    } else if (finding) {
      row = el("div", { class: "dock-row" },
        btn([icon("change", 16, 2), "Request fix"], () => startFeedback("request-fix", item.expected.slice(0, 8000)),
          { class: "btn big light", "data-focus": "request-fix" }),
        btn([icon("flag", 16, 2), "Accept risk"], () => decide(item, "accept-risk"),
          { class: "btn big", "data-focus": "accept-risk" }),
        !hasConversation && ask(),
        el("div", { class: "grow" }),
        btn(["Skip", icon("right", 15)], () => go(nextItem(item.id)), { class: "btn big plain", "data-focus": "skip" }));
    } else {
      row = el("div", { class: "dock-row" },
        btn([icon("approve", 16, 2.4), "Approve"], () => decide(item, "approve"), { class: "btn big light", "data-focus": "approve" }),
        ask(),
        btn([icon("change", 16, 2, { stroke: "var(--change)" }), "Request a change"], () => startFeedback("change"), { class: "btn big", "data-focus": "change" }),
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
    if (startedOutside && outside(event) && !dialog.hasAttribute("data-dirty")) dialog.close();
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
  const steps = el("ol", { class: "reviews-home-steps", "aria-label": "Get started with Vire" },
    el("li", {}, "Run ", el("code", {}, "vire init"), " in the repository you want to review."),
    el("li", {}, "Tell your AI agent what to review. Try “Review my current branch with Vire.”"));
  const list = el("div", { class: "review-library review-home-library" });
  fill($("content"), el("div", { class: "intro" }, heading, steps), list);
  loadReviewList(list);
  if (reviewsRoot) setInterval(() => loadReviewList(list, true), 4000);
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
    } catch (error) {
      const loading = $("loading");
      if (loading) {
        loading.textContent = error.message;
        loading.classList.add("problem-text");
      }
    }
    finally { refreshing = false; }
  };
  update();
  setInterval(update, 1250);
}
