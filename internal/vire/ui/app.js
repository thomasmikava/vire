"use strict";

const { arr, el, svg, fill, icon, btn, tag, screenshotExpandIcon } = VireDOM;
const { createDiagram, positionFlowLabels, stepTitle, renderStepDetails, narrowFlow, FLOW_ZOOM_MIN, FLOW_ZOOM_MAX } = VireFlow;

const $ = id => document.getElementById(id);
const staticReview = Boolean(window.VIRE_REVIEW);
const reloaded = performance.getEntriesByType("navigation")[0]?.type === "reload";
const initialEvidence = new URLSearchParams(location.search).get("evidence");
const keyPath = /^\/([a-f0-9]{36})\//;
const reviewPagePath = location.pathname.replace(keyPath, "/");
const reviewsHome = !staticReview && reviewPagePath === "/";
const reviewsRoot = staticReview ? null : reviewRootURL();
const reviewBase = reviewsRoot && new URL(reviewPagePath.slice(1), reviewsRoot);
const cleanReviewLinks = location.pathname === reviewPagePath;
const KIND_LABEL = { finding: "Finding", behavior: "Behavior", decision: "Decision", data: "Data", state: "State", architecture: "Architecture", "not-verified": "Not verified" };
const ITEM_KIND_TITLE = { decision: "Product choice", data: "Data change", state: "Test coverage" };
const STATE_CHECK = {
  empty: "What users see when there’s nothing to show.",
  loading: "What happens while content loads.",
  error: "What happens when something goes wrong.",
  "no permission": "What happens when someone doesn’t have access.",
  "very long text": "What happens when text is very long.",
  "many items": "What happens when there are many items.",
  "narrow width": "How the screen looks at a narrow width, such as on a phone.",
  "other languages": "How the app works in other languages.",
  "right-to-left": "How the app looks in languages that read from right to left."
};
const STATES = Object.keys(STATE_CHECK);
const TONE = { approve: "var(--approval-fill)", question: "var(--question-fill)", change: "var(--change-fill)",
  "request-fix": "var(--change-fill)", "accept-risk": "var(--approval-fill)" };
const WORD = { approve: "Approved", question: "Question posted", change: "Change requested",
  "request-fix": "Fix requested", "accept-risk": "Risk accepted" };
const ACTION = { approve: "approve", question: "question", change: "suggest", "request-fix": "request-fix", "accept-risk": "accept-risk" };
const VERDICT = { approve: "approve", question: "question", suggest: "change", "request-fix": "request-fix", "accept-risk": "accept-risk" };
const FINDING_DECISIONS = new Set(["request-fix", "accept-risk"]);
const EFFECT_WORD = { api: "API", data: "Data", message: "Message", other: "Effect" };

const S = {
  view: "summary", evidence: null, comparisons: new Map(), flowZoom: new Map(), showEarlier: false, details: false, railOpen: false,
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
    if (next.phase === "complete" && next.id && next.id === planState?.id &&
        (planState.phase !== "complete" || planState.completedAt !== next.completedAt)) {
      captureCompletedItem = S.view;
    }
    if (JSON.stringify(next) !== JSON.stringify(planState)) { planState = next; changed = true; }
  }
  if (agent.ok) {
    const next = await agent.json();
    if (JSON.stringify(next) !== JSON.stringify(agentState)) {
      agentState = next; changed = true;
      if (codeDraftDialog?.open) codeDraftDialog.dispatchEvent(new Event(codeThreadChange));
    }
  }
  if (changed) renderReviewUpdate();
  if (S.code || itemCodeModal || codeCommentsDialog?.open || codeDraftDialog?.open) refreshCodeThreads().catch(() => {});
  if (firstRender) revealInitialReviewLocation();
}

/* ---------- Review data ---------- */

const cards = () => arr(review.cards);
const cardById = id => cards().find(card => card.id === id);
// The agent chooses one reading order for all item kinds. An update can
// narrow the list, but the relative order stays the same on every surface.
const orderedReviewCards = list => list.slice().sort((a, b) =>
  (a.priority > 0 ? a.priority : Infinity) - (b.priority > 0 ? b.priority : Infinity));
const isUpdateRound = () => !staticReview && review.reviewedRound > 0 && review.reviewedRound < review.round;
function inReadingList(card) {
  if (card.change === "removed") return false;
  if (!isUpdateRound() || card.round > review.reviewedRound) return true;
  const call = reviewDecision(card);
  return (needsDecision(card) && !call) || call?.kind === "change" || call?.kind === "request-fix";
}
const readingList = () => orderedReviewCards(cards().filter(c => inReadingList(c) && activeItem(c)));
const reviewedItem = card => needsDecision(card) ? Boolean(reviewDecision(card)) : markedReviewed(card);
const decidable = card => card && !staticReview && card.change !== "pending" && card.change !== "removed";
function evidenceFor(card) {
  const primary = new Set(arr(review.checks).filter(q => q.card === card.id && !q.gap).map(q => q.scenario));
  const references = [...arr(card.scenarios)].sort((a,b) => Number(primary.has(b)) - Number(primary.has(a)));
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
function screenshotFrame(e, shot, n) {
  const scenario = arr(review.scenarios).find(s => s.id === e.scenario);
  const ref = e.scenario + "#" + n;
  const steps = arr(review.journeys).flatMap(journey => arr(journey.steps)).filter(step => arr(step.shots).includes(ref));
  const partial = scenario?.beforeUnavailable;
  const isNew = !partial && (shot.new || scenario?.afterOnly || Boolean(steps.length && steps.every(step => step.new)));
  const before = !isNew && !partial && shot.before;
  const cropped = !shot.beforeRoute && !shot.afterRoute && Boolean(arr(scenario?.steps).filter(step => step.action === "shot")[n - 1]?.target);
  const start = scenario?.route?.split(/[?#]/)[0];
  const route = shot.afterRoute || shot.beforeRoute;
  const paths = before && shot.beforeRoute && shot.afterRoute && shot.beforeRoute !== shot.afterRoute ? shot.beforeRoute + " → " + shot.afterRoute : route;
  const context = [partial, cropped && "Cropped capture", paths ? "Page " + paths : start && "Started at " + start, scenario?.role].filter(Boolean).join(" · ");
  return { ...shot, new: isNew, partial, before, highlight: before && shot.after && shot.highlight, context, cropped,
    kind: "shot", key: e.id + "#" + n, e, n, title: shot.title || e.title };
}
function framesFor(item) {
  const frames = [];
  const evidence = item.sweep ? [item.sweep] : evidenceFor(item);
  // Keep a missing scenario in its place even when other captures succeeded.
  if (!item.sweep) {
    arr(item.scenarios).forEach((id, index) => {
      if (evidence.some(e => e.scenario === id)) return;
      const scenario = arr(review.scenarios).find(s => s.id === id);
      evidence.splice(index, 0, { id: "missing:" + id, scenario: id, title: scenario?.title || id });
    });
  }
  for (const e of evidence) {
    if (e.text) {
      // Only a claim tied to this capture alone can summarize this item's result.
      const results = e.status === "verified" && !e.flaky ? arr(item.claims).filter(c =>
        c.status === "verified" && c.evidence?.length === 1 && c.evidence[0] === e.id) : [];
      const result = results.find(c => c.example && c.answers) || results.find(c => c.answers) || results.find(c => c.example) || results[0];
      const shared = cards().some(c => c.id !== item.id && activeItem(c) &&
        (arr(c.evidence).includes(e.id) || arr(c.scenarios).includes(e.scenario)));
      frames.push({ kind: "text", key: e.id, e, title: e.title, label: e.text.label,
        before: e.text.before, after: e.text.after, result, compact: Boolean(result || shared || e.kind === "command") });
    }
    // Keep original shot numbers for comments, annotations and deep links.
    // The authored outcome can be the last step of a longer capture.
    const shots = arr(e.shots).map((shot, i) => screenshotFrame(e, shot, i + 1));
    const states = arr(review.visualStates).filter(s => shots.some(f => s.shot === e.scenario + "#" + f.n));
    const focus = states.find(s => arr(s.cards).includes(item.id)) || states[0];
    const index = focus && shots.findIndex(f => focus.shot === e.scenario + "#" + f.n);
    if (index > 0) shots.unshift(...shots.splice(index, 1));
    frames.push(...shots);
    if (!e.text && !arr(e.shots).length) frames.push({ kind: "missing", key: e.id, e, title: e.title });
  }
  // Show the first supporting result with the risk, before asking for a decision.
  if (item.kind === "finding") {
    const direct = frames.find(f => f.result?.answers && !f.result.example && !f.result.effect);
    const supporting = direct || (!arr(review.checks).some(q => q.card === item.id) && frames.find(f => f.result && !f.result.example && !f.result.effect));
    if (supporting) supporting.inline = true;
  }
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
  return needsDecision(card) && v?.kind === "question" ? null : v;
}
function findingStatus(card) {
  if (card.change === "pending") return "Waiting for an update";
  if (card.change === "removed") return "Removed";
  const v = reviewDecision(card);
  return v ? WORD[v.kind] : "Needs decision";
}
function pendingDecisions() {
  return orderedReviewCards(cards().filter(card =>
    needsDecision(card) && activeItem(card) && !reviewDecision(card)));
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
function agentConnectionPrompt({ pending = 0, composing = false, lines = false, code = false } = {}) {
  if (agentState.listening || agentState.answering || (agentState.wake && agentState.wake !== "failed")) return null;
  const preparationFailed = agentState.reviewer === "failed";
  const branch = JSON.stringify(review.branch);
  const task = review.working ? "working-tree Vire review" : "Vire review";
  const prompt = (preparationFailed ? "Continue the " + task + " for branch " + branch +
    " in this repo. Use the Vire review skill to finish preparing the review and connect a follow-up agent." :
    "Connect to the " + task + " for branch " + branch +
    " in this repo. Follow “Connect a separate agent for web feedback” in the Vire review skill to pick up " +
    (code ? "inline code questions and PR actions using the Vire feedback skill." : lines ? "the saved request to find exact lines using vire inbox." : "saved questions and change requests.")) +
    (review.working ? " Use --working for the Vire commands." : "");
  const preview = el("p", { class: "agent-prompt-text" }, prompt);
  const compact = composing || lines || code;
  const details = el("details", { class: "agent-prompt-preview" }, el("summary", {}, "View prompt"), preview);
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
      details.open = true;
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
  }, { class: "btn", "data-focus": lines ? "diff:line-agent" : "copy-agent-prompt" });
  const lead = pending ? (pending === 1 ? "1 message needs a reply. " : pending + " messages need a reply. ") :
    composing ? "Your message will be saved. " : "";
  const directions = lines ? "The request is saved. Copy the prompt into this project’s AI chat to continue." :
    composing ? "Paste the copied prompt into this project’s AI chat." :
      "Paste the prompt into this project’s AI chat to get replies in Vire.";
  const title = preparationFailed ? "Background reviewer paused" : agentState.wake === "failed" ? "Reconnect your AI agent" : "Connect your AI agent";
  const headingID = code ? "code-agent-prompt-title" : lines ? "line-agent-prompt-title" : "agent-prompt-title";
  return el("section", { class: "agent-prompt" + (compact ? " compact" : ""), "aria-labelledby": headingID },
    el("div", { class: "agent-prompt-heading" }, el("span", { class: "agent-prompt-icon" }, icon("message", 18, 1.8)),
      el("div", {}, el(pending || preparationFailed ? "h2" : "h3", { id: headingID }, title),
        el("p", { id: composing ? "question-delivery" : null }, lead, directions))),
    action, details);
}
function nextItem(fromId) {
  const list = readingList();
  const index = list.findIndex(item => item.id === fromId);
  if (index >= 0) return list[index + 1]?.id || "summary";
  const others = [...orderedReviewCards(cards().filter(c => !inReadingList(c))), ...sweepItems()];
  const at = others.findIndex(item => item.id === fromId);
  return at >= 0 && others[at + 1] ? others[at + 1].id : "summary";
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
  if (!e?.shots[n - 1]) return null;
  const shot = screenshotFrame(e, e.shots[n - 1], n);
  return shot.before || shot.after ? { ref, e, n, shot } : null;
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
  if (step.new || shots.length && shots.every(s => s.shot.new)) status = "new";
  else if (shots.some(s => s.shot.changedPixels > 0)) status = "changed";
  else if (shots.length) status = "same";
  else if (arr(step.cards).length || effects.length) status = "changed";
  else status = "same";
  const statusLabel = status === "same" ? (shots.length ? "Same image" : "Context") :
    status === "changed" && !shots.length ? "Behavior" : null;
  return { step, shots, effects, findings, findingCue, status, statusLabel, reviewItems, otherOutcomes, linked, noShot: !j.map && status !== "same" && !shots.length };
}

/* ---------- Rendering ---------- */

const DETAILS_ITEM_KEY = "vire-details:" + (reviewID || location.pathname) + ":";
const DETAILS_DEFAULT_KEY = "vire-details-default";
const unsavedDetails = new Map();

// Reading depth belongs to the open review, never to a card revision.
// Keep it separate from the technical panel and from any review decisions.
const reading = {
  detailed: new URLSearchParams(location.search).get("reading") === "detailed",
  overrides: new Map()
};
const expandedItem = id => reading.overrides.get(id) ?? reading.detailed;
function setReadingMode(detailed) {
  if (reading.detailed === detailed && !reading.overrides.size) return;
  reading.detailed = detailed;
  reading.overrides.clear();
  render();
}
function toggleExplanation(id) {
  if (reading.overrides.has(id)) reading.overrides.delete(id);
  else reading.overrides.set(id, !reading.detailed);
  render();
}

function readingMode() {
  const options = [["Concise", false], ["Detailed", true]];
  return el("div", { class: "reading-mode" },
    el("div", { class: "tabs", role: "group", "aria-label": "Reading mode for this review" },
      options.map(([name, detailed]) => btn(name, () => setReadingMode(detailed), {
        class: "seg", "aria-pressed": String(reading.detailed === detailed),
        title: name + " view for all items", "data-focus": "reading:" + name
      }))),
    el("select", { "aria-label": "Reading mode for this review", "data-focus": "reading-select",
      onchange: event => setReadingMode(event.target.value === "Detailed") },
      options.map(([name, detailed]) => el("option", { selected: reading.detailed === detailed }, name))));
}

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

function readReviewLocation(initial = false) {
  const params = new URLSearchParams(location.search);
  const view = params.get("item") || "summary";
  if (initial && params.has("explain") && view !== "summary") {
    const expanded = params.get("explain") === "1";
    if (expanded !== reading.detailed) reading.overrides.set(view, expanded);
  }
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
    view,
    journey: params.get("flow"), step: params.get("step"), full: params.get("expanded") === "1",
    code: ["all", "item"].includes(params.get("files")) ? params.get("files") : null, codeFile: params.get("file"),
    evidence: view === "summary" ? null : evidence, comparisons: new Map(),
    showEarlier: params.get("earlier") === "1", details: detailsOpen(view, params.get("details")),
    compose: null, draft: "", marking: false, box: null, railOpen: false
  });
  if (S.evidence) S.comparisons.set(evidence, {
    mode: ["swipe", "diff", "changes", "full"].includes(mode) ? mode : "pair",
    swipe: Number.isInteger(divider) && divider >= 0 && divider <= 100 ? divider : 50
  });
}

function writeReviewLocation(method = "replaceState") {
  const url = new URL(location.href);
  const hasItem = S.view !== "summary";
  const comparison = S.comparisons.get(S.evidence);
  const values = {
    reading: reading.detailed && "detailed",
    explain: hasItem && reading.overrides.has(S.view) && (expandedItem(S.view) ? "1" : "0"),
    item: hasItem && S.view, flow: S.journey, step: S.step, expanded: S.full && "1",
    evidence: hasItem && S.evidence, compare: comparison && comparison.mode !== "pair" && comparison.mode,
    divider: comparison?.mode === "swipe" && comparison.swipe !== 50 && String(comparison.swipe),
    details: hasItem && cardById(S.view) && (S.details ? "1" : "0"),
    earlier: S.showEarlier && "1",
    files: S.code, file: S.code && S.codeFile
  };
  for (const [name, value] of Object.entries(values)) {
    if (value) url.searchParams.set(name, value);
    else url.searchParams.delete(name);
  }
  url.searchParams.delete("view");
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
  if (!S.code && S.view !== "summary") revealEvidence(initialEvidence);
  else if (reloaded && S.view === "summary" && !S.code && !S.journey) scrollReviewToTop();
  else revealSelectedStep();
}

const evidenceElementId = key => "evidence-" + encodeURIComponent(key);
function revealEvidence(key) {
  const stage = key && $(evidenceElementId(key));
  if (!stage) return;
  stage.scrollIntoView({ block: "start" });
  const earlier = Array.from(stage.parentElement.children);
  const pending = earlier.slice(0, earlier.indexOf(stage)).flatMap(box => Array.from(box.querySelectorAll("img")))
    .filter(img => !img.complete);
  if (!pending.length) return;
  // A deep link can open before earlier lazy images take up their final space.
  const address = location.href;
  for (const img of pending) img.loading = "eager";
  Promise.allSettled(pending.map(img => img.decode())).then(() => {
    if (location.href === address) $(stage.id)?.scrollIntoView({ block: "start" });
  });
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
  if (historyMethod || $("loading")) revealActiveRailRow();
  content.classList.toggle("code-page", Boolean(S.code));
  if (S.code) {
    fill(content, renderCodePage(item));
    hideDock();
    restoreCodePosition(codePosition);
  } else {
    if (item) fill(content, renderItem(item));
    else fill(content, renderSummary());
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

function go(view, evidence = null) {
  Object.assign(S, { view, evidence, comparisons: new Map(), compose: null, draft: "", marking: false, box: null, details: detailsOpen(view), railOpen: false, code: null, codeFile: null });
  if (view === "summary") Object.assign(S, { journey: null, step: null, full: false });
  render("pushState");
  scrollReviewToTop();
  $("content").focus({ preventScroll: true });
}

function renderTop() {
  const branch = $("branch");
  branch.textContent = review.branch;
  branch.title = review.branch;
  const switcher = branch.closest("button");
  if (switcher) switcher.hidden = false;
  const top = $("top-actions");
  const list = readingList();
  const pending = pendingDecisions();
  const left = pending.length;
  const kind = pending.every(c => c.kind === "finding") ? "risk" :
    pending.every(c => c.kind === "decision") ? "choice" : "decision";
  const remaining = left + " " + kind + (left === 1 ? "" : "s") + " left";
  const summary = S.view === "summary" && !S.code;
  const showRemaining = !staticReview && !summary && left > 0;
  const parts = [btn([icon(S.railOpen ? "close" : "menu", 16, 1.8),
    showRemaining ? el("span", { class: "menu-items" }, "Items", el("span", { class: "open-calls" }, remaining)) : "Items (" + list.length + ")"], () => {
    S.railOpen = !S.railOpen;
    render();
    if (S.railOpen) revealActiveRailRow();
  }, { class: "btn menu-toggle", "aria-label": "Review items (" + list.length + ")" + (showRemaining ? ", " + remaining : ""), "aria-controls": "rail",
    "aria-expanded": String(S.railOpen), "data-focus": "rail-toggle" })];
  if (!S.code && cards().length) parts.push(readingMode());
  if (staticReview) parts.push(el("span", { class: "shared" }, "Shared copy · feedback is off"));
  else if (showRemaining) parts.push(el("span", { class: "hide-sm" }, remaining));
  const needsFinish = !staticReview && review.round > 0 && review.reviewedRound !== review.round;
  const item = !S.code && cardById(S.view);
  const finishInDock = item && needsDecision(item) && reviewDecision(item) && !left && nextItem(item.id) === "summary";
  if (needsFinish && !finishInDock && (!summary || !list.length || list.some(c => !reviewedItem(c)))) {
    parts.push(btn("Finish round", finishRound, { class: "btn finish-action",
      "data-focus": "finish" }));
  }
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
  return [days && days + "d", hours && hours + "h", !days && remainder && remainder + "m"].filter(Boolean).join(" ") + " ago";
}

const reviewMetaID = entry => "review-meta-" + entry.path.split("/").at(-2);
const ROUND_STATUS = { "not-started": "Not started", "in-progress": "In progress", finished: "Finished" };

function paintReviewMeta(node, entry) {
  const label = entry.reviewing ? "Reviewing…" : reviewAge(entry.savedAt);
  const datetime = entry.reviewing ? "" : entry.savedAt || "";
  const status = ROUND_STATUS[entry.roundStatus];
  const round = entry.round && status ? "Round " + entry.round + " · " + status : "";
  if (node.dataset.label === label && node.dataset.datetime === datetime && node.dataset.round === round) return;
  Object.assign(node.dataset, { label, datetime, round });
  fill(node,
    round && el("span", { class: "review-round " + entry.roundStatus },
      entry.roundStatus === "finished" && icon("approve", 14),
      entry.roundStatus === "in-progress" && icon("clock", 14), round),
    entry.reviewing
      ? el("span", { class: "review-list-preparing" }, el("span", { class: "reviewing-dot", "aria-hidden": "true" }), label)
      : label && el("time", { datetime, title: new Date(datetime).toLocaleString() }, label));
}

function reviewListLink(entry) {
  const href = cleanReviewLinks ? entry.path.replace(keyPath, "/") : entry.path;
  const meta = reviewsHome && el("span", { class: "review-list-meta", id: reviewMetaID(entry) });
  if (meta) paintReviewMeta(meta, entry);
  if (entry.roundStatus === "unavailable") {
    return el("span", { class: "review-home-link", "aria-disabled": "true" },
      el("span", { class: "review-branch-name" }, entry.branch), el("span", { class: "review-list-meta" }, "Unavailable"));
  }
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
          [tree.id, tree.name, tree.primary, tree.reviews.map(entry => [reviewMetaID(entry), entry.branch, entry.codeDrafts, entry.draftStamp, entry.roundStatus === "unavailable"])])]));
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
      const panel = control.closest(".diff-pane, dialog");
      const limit = (panel || $("main")).getBoundingClientRect().bottom - (panel?.querySelector(".code-draft-footer")?.offsetHeight || 0);
      menu.toggleAttribute("data-above", menu.getBoundingClientRect().bottom > limit);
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
  const entries = entry ? [entry] : scope.tree.reviews;
  const drafts = entries.reduce((total, entry) => total + (entry.codeDrafts || 0), 0);
  const confirmed = Object.fromEntries(entries.map(entry => [entry.path.split("/").at(-2), entry.draftStamp]));
  const location = scope.split ?
    [el("strong", {}, scope.name), " in ", el("strong", {}, scope.repo.name)] : el("strong", {}, scope.repo.name);
  const description = entry
    ? ["This permanently removes the review for ", el("strong", {}, entry.branch), " from ", location, ", including its screenshots, feedback, and notes."]
    : ["This permanently removes the reviews listed under ", location, ", including their screenshots, feedback, and notes."];
  const dialog = el("dialog", { class: "delete-review-dialog", "aria-labelledby": "delete-review-title",
    "aria-describedby": "delete-review-description delete-review-scope" });
  const canOfferCleanup = !scope.tree.primary && !scope.tree.legacy && entries.length === scope.tree.reviews.length;
  const cleanup = canOfferCleanup && el("input", { type: "checkbox", disabled: true, "aria-describedby": "delete-cleanup-status" });
  const cleanupStatus = el("p", { id: "delete-cleanup-status", class: "cleanup-status", role: "status", hidden: true });
  const cleanupDetails = el("div", { class: "cleanup-details", hidden: true });
  const reviewOnlyScope = entry ? "You keep your Git branch and all changes in the repository."
    : "You keep your Git branches, repository changes, and AI review instructions.";
  const deleteScope = el("p", { id: "delete-review-scope" }, reviewOnlyScope);
  let plan;
  const error = el("p", { class: "delete-review-error", role: "alert", hidden: true });
  const cancel = btn("Cancel", () => dialog.close(), { autofocus: true });
  const remove = btn(label, async () => {
    const requested = cleanup?.checked && plan?.stamp ? { worktree: scope.tree.id, stamp: plan.stamp } : null;
    cancel.disabled = remove.disabled = true;
    if (cleanup) cleanup.disabled = true;
    remove.textContent = requested ? "Cleaning up…" : "Deleting…";
    error.hidden = true;
    try {
      await post(entry ? entry.path + "delete" : worktreeResource(scope.tree, "delete-reviews"),
        { drafts: confirmed, ...(requested && { cleanup: requested }) });
    } catch (failure) {
      error.textContent = failure.message.trim() || "Vire could not delete this review.";
      error.hidden = false;
      updateCleanupLabel();
      cancel.disabled = false;
      if (failure.status === 412) {
        cancel.textContent = "Close";
        cancel.focus();
        await loadReviewList(list);
      } else {
        remove.disabled = false;
        remove.focus();
        if (requested) await loadCleanup();
      }
      return;
    }
    dialog.close();
    $("content").focus({ preventScroll: true });
    await loadReviewList(list);
    const manual = requested && arr(plan.resources).filter(resource => resource.status === "manual");
    toast(requested ? (manual.length ? "Worktree removed. Manual cleanup remains for " + manual.map(resource => resource.label).join(", ") + "."
      : "Worktree and review data removed.") : entry ? "Review deleted." : "All reviews deleted.");
  }, { class: "btn delete-review-confirm" });
  function updateCleanupLabel() {
    remove.textContent = cleanup?.checked ? (entry ? "Delete review and clean up" : "Delete reviews and clean up") : label;
    cleanupDetails.hidden = !cleanup?.checked;
    deleteScope.textContent = cleanup?.checked ? "Vire will remove the checkout and its managed resources." : reviewOnlyScope;
  }
  async function loadCleanup() {
    cleanup.disabled = true;
    try {
      const response = await fetch(worktreeResource(scope.tree, "cleanup"));
      if (!response.ok) throw new Error("Vire couldn’t check the worktree.");
      const current = await response.json();
      if (!dialog.open || cancel.disabled) return;
      plan = current;
      cleanupStatus.textContent = plan.blocker || "";
      cleanup.disabled = !plan.stamp;
      fill(cleanupDetails, el("p", {}, plan.removed ? "Worktree already removed" : el("code", {}, plan.path)),
        arr(plan.resources).length && el("ul", {}, plan.resources.map(resource => {
          const label = el("span", {}, resource.label);
          const status = resource.status === "manual" ? "Manual cleanup" : resource.status === "done" ? "Cleaned up" : "";
          const result = status && el("span", { class: "cleanup-result" }, status);
          return el("li", {}, resource.location ? el("details", {},
            el("summary", {}, label, result), el("code", {}, resource.location)) : el("p", {}, label, result));
        })));
    } catch (failure) {
      if (!dialog.open || cancel.disabled) return;
      plan = null;
      cleanupStatus.textContent = failure.message;
    }
    if (cleanup.disabled) cleanup.checked = false;
    cleanupStatus.hidden = !cleanupStatus.textContent;
    updateCleanupLabel();
  }
  if (cleanup) cleanup.addEventListener("change", updateCleanupLabel);
  fill(dialog, el("h2", { id: "delete-review-title" }, label + "?"),
    el("p", { id: "delete-review-description" }, description, drafts > 0 && " This also deletes " + drafts + (drafts === 1 ? " unsent draft." : " unsent drafts.")),
    deleteScope,
    canOfferCleanup && el("div", { class: "delete-cleanup" }, el("label", {}, cleanup, "Also clean up " + scope.name), cleanupStatus, cleanupDetails),
    error, el("div", { class: "review-dialog-actions" }, cancel, remove));
  dialog.addEventListener("close", () => dialog.remove(), { once: true });
  dialog.addEventListener("cancel", event => {
    if (cancel.disabled) event.preventDefault();
  });
  document.body.append(dialog);
  dialog.showModal();
  if (canOfferCleanup) loadCleanup();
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
  await Promise.all([codeIndex?.ready, refreshCodeThreads().catch(() => {})]);
  if (round !== review.round || $("finish-round-dialog")) return;
  const open = pendingDecisions();
  if (open.length) {
    go(open[0].id);
    toast(open.length === 1 ? "One decision remains." : open.length + " decisions remain.", { problem: true });
    return;
  }
  const { remaining } = fileReviewProgress() || { remaining: codeIndex?.files?.length };
  const draftCount = codeDiscussion.drafts.length, unfinished = codeWriting().size;
  if (remaining > 0 || codeIndex?.error || draftCount || unfinished) {
    const trigger = document.activeElement;
    const dialog = el("dialog", { id: "finish-round-dialog", class: "finish-round-dialog", "aria-labelledby": "finish-round-title", "aria-describedby": "finish-round-description" });
    const checkFiles = remaining > 0 || codeIndex?.error;
    const checkDrafts = draftCount || unfinished;
    const returnToFiles = checkFiles && btn("Review remaining files", () => {
      dialog.close();
      const file = nextUnviewedFile(arr(codeIndex?.files));
      openCodePage("all", file?.path || null, { needsReview: true });
    }, { class: checkDrafts ? "btn" : "btn yellow", autofocus: !checkDrafts });
    const reviewDrafts = checkDrafts && btn("Review drafts", () => {
      dialog.close();
      openCodeDrafts(trigger);
    }, { class: "btn yellow", autofocus: true });
    const finish = btn(checkDrafts ? "Finish with drafts" : "Finish round", () => {
      dialog.close();
      submitRound(round, Boolean(checkFiles), Boolean(checkDrafts));
    });
    fill(dialog, el("header", { class: "dialog-header" }, el("h2", { id: "finish-round-title" }, "Finish this round?"), closeDialogButton(dialog, { autofocus: false })),
      el("div", { id: "finish-round-description", class: "finish-round-issues" },
        checkFiles ? el("p", {}, remaining === undefined ? "File review progress is unavailable." :
          [el("strong", {}, remaining + (remaining === 1 ? " file" : " files")), remaining === 1 ? " is still unviewed." : " are still unviewed."]) : null,
        draftCount ? el("p", {}, el("strong", {}, draftCount + (draftCount === 1 ? " PR draft" : " PR drafts")), draftCount === 1 ? " is still unsent." : " are still unsent.") : null,
        unfinished ? el("p", {}, unfinished + (unfinished === 1 ? " comment is still being written." : " comments are still being written.")) : null),
      el("div", { class: "review-dialog-actions" }, finish, returnToFiles, reviewDrafts));
    dialog.addEventListener("close", () => {
      dialog.remove();
      if (document.activeElement === document.body && trigger?.dataset.focus) restoreDialogFocus(trigger);
    }, { once: true });
    document.body.append(dialog);
    dialog.showModal();
    return;
  }
  await submitRound(round, false, false);
}

async function submitRound(round, allowUnviewed, allowDrafts) {
  try {
    await post("round", { round, allowUnviewed, allowDrafts });
    S.reopen.clear();
    await refresh();
    toast(allowDrafts ? "Round finished. Drafts are still available in Vire." : "Round finished.");
  } catch (error) {
    if (error.status === 409) {
      await refresh().catch(() => {});
      await refreshCodeThreads().catch(() => {});
      if (!allowDrafts && review.round === round && codeDiscussion.drafts.length) {
        await finishRound();
        return;
      }
    }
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
  if (card.change === "changed" && review.reviewedRound > 0 && card.round > review.reviewedRound) return ["moved", "Changed since your review"];
  const question = feedbackFor(card).findLast(f => f.action === "question" && f.revision === card.revision);
  if (question) return feedbackStatus(question);
  return null;
}
const markedReviewed = card => Boolean(card.revision && review.reviewedItems?.[card.id] === card.revision);
const savingMarks = new Set();

function reviewMark(card, place) {
  if (!decidable(card) || needsDecision(card)) return null;
  const checked = markedReviewed(card);
  const action = checked ? "Mark as unreviewed" : "Mark as reviewed";
  const circle = el("span", { class: "ring", "aria-hidden": "true" }, checked && icon("approve", 13, 2.6));
  const sidebar = place === "sidebar";
  return btn([circle, !sidebar && (checked ? "Reviewed" : action)], async () => {
    if (savingMarks.has(card.id)) return;
    savingMarks.add(card.id);
    try {
      await post("item-reviewed", { card: card.id, revision: card.revision, reviewed: !checked });
      await refresh();
    } catch (error) {
      toast(error.message, { problem: true });
      if (error.status === 409) await refresh().catch(() => {});
    } finally { savingMarks.delete(card.id); }
  }, {
    class: "review-mark " + (sidebar ? "sidebar-mark" : place === "dock" ? "btn big" : "btn"),
    role: "checkbox", "aria-checked": String(checked), "aria-label": sidebar ? "Reviewed · " + card.title : "Mark as reviewed",
    title: action, "data-focus": "review-mark:" + place + ":" + card.id
  });
}

function railRow(item, { needsDecision: pending = false } = {}) {
  const card = item.sweep ? null : item;
  const v = card && verdictOf(card);
  const note = card && rowNote(card);
  const findingDecision = card?.kind === "finding" && card.change !== "pending" && card.change !== "removed" && FINDING_DECISIONS.has(v?.kind);
  const mark = reviewMark(card, "sidebar");
  const status = mark ? (markedReviewed(card) ? "Reviewed" : "Not reviewed") :
    item.sweep ? "visual sweep" : pending ? "Needs decision" : WORD[v?.kind] || "Details";
  const marker = pending ? icon(card.kind === "finding" ? "flag" : "question", 18, 1.8,
    { class: "rail-finding-icon " + (card.kind === "finding" ? "rail-risk-icon" : "rail-choice-icon") }) :
    findingDecision ? icon(verdictIcon(v.kind), 18, 1.6, { class: "rail-finding-icon" }) : !v && card && !needsDecision(card) ? icon("right", 16) : ringFor(v);
  const link = el("button", { type: "button", class: "row", "aria-current": String(!S.code && S.view === item.id), "data-focus": "row:" + item.id,
    "aria-label": [item.title, status, note?.[1]].filter(Boolean).join(", "), onclick: () => go(item.id) },
  !mark && marker, el("span", { class: "row-text" }, el("span", {}, item.title),
    pending && el("span", { class: "row-note " + (card.kind === "finding" ? "warn" : "moved") }, card.kind === "finding" ? "Risk" : "Product choice"),
    !pending && card && needsDecision(card) && activeItem(card) && v && el("span", { class: "row-note" }, WORD[v.kind]),
    mark && v?.kind === "change" && el("span", { class: "row-note" }, "Change requested"),
    note && el("span", { class: "row-note " + note[0] }, note[1])));
  return mark ? el("div", { class: "review-row" }, mark, link) : link;
}

const mobileRail = matchMedia("(max-width: 1000px)");
function closeRail() {
  if (!S.railOpen) return;
  S.railOpen = false;
  render();
}
mobileRail.addEventListener("change", closeRail);
document.addEventListener("keydown", event => {
  if (event.key === "Escape" && S.railOpen && !document.querySelector("dialog[open]")) {
    closeRail();
    document.querySelector('[data-focus="rail-toggle"]')?.focus({ preventScroll: true });
  }
});

function revealActiveRailRow() {
  const list = $("rail-items");
  const row = list.querySelector('[aria-current="true"]');
  if (!row || !list.clientHeight) return;
  const bounds = list.getBoundingClientRect(), target = row.getBoundingClientRect();
  if (target.bottom > bounds.bottom) list.scrollTop += target.bottom - bounds.bottom + 8;
  else if (target.top < bounds.top) list.scrollTop += target.top - bounds.top - 8;
}

function renderRail() {
  const rail = $("rail");
  rail.classList.toggle("open", S.railOpen);
  $("main").inert = mobileRail.matches && S.railOpen;
  rail.classList.toggle("code-review-expanded", codePage.expanded);
  const list = orderedReviewCards(cards().filter(inReadingList));
  const readable = list.filter(activeItem);
  const archived = orderedReviewCards(cards().filter(c => !inReadingList(c)));
  const extra = sweepItems();
  const earlier = [...archived, ...extra];
  const earlierLabel = !archived.length ? "Other screenshots" : !extra.length ? "Earlier items" : "Earlier items and screenshots";
  const showEarlier = S.showEarlier || !list.length || earlier.some(item => item.id === S.view);
  const progressLabel = !staticReview && readable.length ?
    readable.filter(reviewedItem).length + "/" + readable.length + " reviewed" : String(list.length);
  fill($("rail-nav"),
    el("button", { type: "button", class: "row summary-row", "aria-current": String(!S.code && S.view === "summary"), "data-focus": "row:summary", onclick: () => go("summary") },
      icon("summary", 18, 1.6), "Summary"),
    !staticReview && changedFilesButton(),
    !staticReview && review.round > 0 && review.reviewedRound !== review.round &&
      btn([icon("approve", 17), "Finish round"], () => { closeRail(); finishRound(); },
        { class: "row summary-row rail-finish", "data-focus": "finish-mobile" }));
  fill($("rail-items"),
    list.length && el("div", { class: "rail-head" }, el("span", {}, isUpdateRound() ? "This round" : "Review"), el("span", {}, progressLabel)),
    list.map(item => railRow(item, { needsDecision: needsDecision(item) && activeItem(item) && !reviewDecision(item) })),
    !list.length && !earlier.length && el("p", { class: "rail-empty" }, "Nothing new to review."),
    earlier.length && el("button", { type: "button", class: "earlier", "aria-expanded": String(showEarlier), "data-focus": "earlier",
      onclick: () => { S.showEarlier = !showEarlier; render(); } },
    icon("right", 12, 2.2), el("span", { class: "grow" }, earlierLabel), el("span", { class: "mono" }, String(earlier.length))),
    showEarlier && earlier.map(item => railRow(item))
  );
}

function capturePlanPending() {
  return !staticReview && planState?.needsRun && !planState.approved && planState.phase !== "running";
}

const captureSetupLabel = "Review before-and-after setup";
const capturePrompts = {
  "set-up": ["Copy setup prompt", "Set up real screenshots that show the surrounding page. Pair changed states and use afterOnly for new states. Work out how to start the real app and seed test data from the project’s scripts and fixtures. Record the missing web scenarios and use vire capture plan --setup for a review-specific setup. Use the repository’s Vire capture setting."],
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
  }, { class: "btn", "data-focus": "capture-prompt:" + key });
}

const captureNoticeStorageKey = "vire-dismissed-capture:" + reviewPagePath;
let dismissedCapture;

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
      class: "btn", "aria-haspopup": "dialog", "aria-controls": "review-evidence-dialog",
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
    const completion = JSON.stringify([planState.id, review.commits?.mergeBase, review.commits?.head, planState.completedAt]);
    if (dismissedCapture === undefined) {
      try { dismissedCapture = localStorage.getItem(captureNoticeStorageKey); }
      catch { dismissedCapture = null; }
    }
    if (dismissedCapture === completion) return null;
    title = screenshots ? "Screenshots are ready" : "Before-and-after results are ready";
    tone = "complete";
    action = btn(icon("close", 16, 1.8), event => {
      dismissedCapture = completion;
      try { localStorage.setItem(captureNoticeStorageKey, completion); }
      catch { /* This page still remembers the dismissal. */ }
      const target = event.currentTarget;
      if (document.activeElement === target) $("content").focus({ preventScroll: true });
      target.closest(".capture-approval-notice")?.remove();
    }, { class: "btn icon plain capture-notice-close", "aria-label": "Dismiss capture completion notice",
      title: "Dismiss", "data-focus": "dismiss-capture-complete" });
  }
  if (!title) return null;
  return el("div", { class: "capture-approval-notice", "data-tone": tone },
    el("div", { class: "capture-approval-copy", role: "status" },
      el("strong", {}, title), el("span", {}, description)), action);
}

const supportingNotes = () => arr(review.groups).filter(group => group.description || group.table);
const stateCards = () => cards().filter(card => card.kind === "state" && card.change !== "removed");
const evidenceVersion = () => JSON.stringify([review.readiness, review.overview, reviewGaps(), planState, supportingNotes(), stateCards()]);

function evidenceButton() {
  const state = review.readiness?.status;
  const notes = review.overview;
  let label, tone = "";
  if (state === "draft") {
    label = "Draft · screenshots missing";
    tone = " problem";
  } else {
    if (state === "waived") label = "Screenshots skipped";
    else if (reviewGaps().length) {
      label = "View evidence";
    } else if (notes?.verified?.length || stateCards().length || supportingNotes().length) label = "View evidence";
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
  if (evidenceSnapshot !== evidenceVersion()) renderReviewEvidence(evidencePane, true);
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
  evidenceSnapshot = evidenceVersion();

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
        toast(remember?.checked ? "Automatic runs enabled for this repository." : "Permission saved. Vire can now run this capture.");
      } catch (error) { showError(error.message); }
      finally { approve.disabled = false; }
    }, true);
    const reasons = arr(plan.askReasons);
    body = [
      el("p", {}, "Vire will run the versions needed to collect evidence on your computer. Check the commands, test data, and outside services below."),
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
    const verification = [noteList("Checked", notes?.verified), noteList("Still to check", reviewGaps()), renderStates(),
      ...supportingNotes().map(group => el("section", { class: "evidence-notes" }, el("h3", {}, group.title),
        group.description && el("p", {}, group.description), group.table && quickTable(group.table)))
    ].filter(Boolean);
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

function quickTable({ title, columns, rows }) {
  return el("div", { class: "quick-table-wrap scroll", role: "region", "aria-label": title || "Review table", tabindex: "0" },
    el("table", { class: "quick-table" }, el("caption", {}, title || "Review table"),
      el("thead", {}, el("tr", {}, columns.map(label => el("th", { scope: "col" }, label)))),
      el("tbody", {}, rows.map(row => el("tr", {}, row.map((value, i) => el(i ? "td" : "th", i ? {} : { scope: "row" }, value)))))));
}

function stateChecked(card) {
  return card.checked && card.change !== "pending" && card.change !== "removed" &&
    evidenceFor(card).some(e => e.status === "verified" && !e.flaky && arr(e.shots).some(shot => shot.after));
}

function renderStates() {
  const rows = stateCards();
  if (!rows.length) return null;
  return el("section", { class: "evidence-notes", "aria-labelledby": "states" },
    el("h3", { id: "states" }, "States checked"),
    el("div", { class: "states" }, STATES.map(name => {
      const row = rows.find(card => card.state === name);
      const checked = row && stateChecked(row);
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
    el("span", {}, el("i"), "Context or same image"), list.some(j => !j.map) && el("span", {}, el("i", { class: "none" }), "No screenshot"));
  return el("section", { class: "review-flows", "aria-label": "Flows", id: "review-flows", tabindex: "-1", "data-focus": "quick-jump-flow" },
    !S.full && el("header", { class: "flow-section-head" }, el("h2", {}, "Selected path"), legend),
    list.map(j => renderFlow(j, S.full && j === selected ? legend : null)));
}

function renderFlow(j, legend) {
  const active = S.journey === j.id;
  const full = active && S.full;
  const vertical = narrowFlow.matches && !full;
  const { board, layout: lay, step, zoomControls } = createDiagram(j, {
    vertical, describeStep: stepInfo, selectedStep: active ? S.step : null, detailsId: flowDetailsId(j.id),
    renderDetails: renderInspector,
    onSelect: (node, event, toggle) => chooseFlowStep(j, node, event, toggle),
    defaultZoom: full ? 125 : 100, zoom: S.flowZoom.get(j.id),
    onZoom: level => {
      if (level === null) S.flowZoom.delete(j.id);
      else S.flowZoom.set(j.id, level);
    },
    onZoomEnd: writeReviewLocation,
    onInteractionEnd: () => { if (pendingReviewRender) renderReviewUpdate(); }
  });
  if (active) S.step = step;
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
    el("div", { class: "flow-controls" }, zoomControls,
      btn([icon(full ? "exitFull" : "full", 16, 1.8), vertical && diagramAction], toggleFull,
        { class: "btn flow-full-toggle" + (vertical ? "" : " icon"), "aria-pressed": String(full), "aria-label": diagramAction,
          title: diagramAction, "data-focus": "full:" + j.id })));
  return el("figure", { id: flowId(j.id), class: "flow" + (full ? " full" : ""), "aria-label": "Flow: " + j.title,
    inert: S.full && !full, onkeydown: event => { if (full && event.key === "Escape") toggleFull(); } },
  head, board, !vertical && renderInspector(j, lay, step));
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

narrowFlow.addEventListener("change", () => {
  if (review && S.view === "summary" && !S.code && !S.full) renderReviewUpdate();
});

function selectFlow(id) {
  Object.assign(S, { journey: id, step: null });
  render("pushState");
  revealSelectedStep();
  $(flowId(id))?.querySelector(".flow-title")?.focus({ preventScroll: true });
}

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
  go(id, key);
  revealEvidence(key);
}

function stepDescription(info) {
  if (info.step.note?.trim()) return info.step.note;
  const items = arr(info.step.cards).map(cardById).filter(c => c && activeItem(c));
  const effects = info.effects.map(e => e.label);
  if (effects.length) return [...new Set(effects)].join(" · ");
  if (items.length === 1) {
    const c = items[0];
    return c.impact || c.failure || (c.before && c.after ? "Before — " + c.before + " Now — " + c.after : c.choice || c.stored);
  }
  return items.map(c => c.impact || c.failure || c.after || c.choice || c.stored).filter(Boolean).join(" · ");
}

function renderInspector(j, lay, stepId) {
  const n = stepId && lay.byId.get(stepId);
  const id = flowDetailsId(j.id);
  if (!n) return renderStepDetails({ id });
  const titleId = flowStepTitleId(j.id);
  if (n.pill) return renderStepDetails({
    id, titleId, status: "same", statusLabel: "Context", title: n.members.map(m => stepTitle(j, m)).join(", "),
    text: "These steps provide context for the next change."
  });
  const i = n.info, step = i.step;
  const first = i.shots[0];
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
  const shot = first?.shot;
  return renderStepDetails({
    id, titleId, stepId: step.id, status: i.status, statusLabel: i.statusLabel, title: step.title, text: stepDescription(i), missingScreenshot: i.noShot,
    frame: shot && { before: shot.before && reviewResource(shot.before), after: shot.after && reviewResource(shot.after) },
    captureContext: shot?.context,
    openScreenshots: (trigger, side) => showScreenshots(shot, trigger, side),
    links, onReview: target && target.card.kind !== "finding" ? () => openAt(target.card.id, target.key) : null
  });
}

/* ---------- Item ---------- */

function itemNotes(card) {
  const notes = [];
  if (card.change === "pending") notes.push(["", "clock", "The code behind this changed. Vire is waiting for the agent to describe it again."]);
  if (card.change === "removed") {
    const check = recheckFor(card);
    notes.push(["", "clock", check ? statusText(check.status) + " · " + check.text + " The original report follows." :
      "This is an earlier report. The item is no longer listed in the current review."]);
  }
  const older = feedbackFor(card).findLast(f => f.revision < card.revision && (f.action === "suggest" || f.action === "request-fix") && f.text);
  if (older) notes.push(["ask", verdictIcon(VERDICT[older.action]),
    "You asked for a change: “" + older.text + "” This has changed since."]);
  return notes;
}
function itemPairRows(card) {
  if (card.before || card.after) {
    const impact = card.impact && ![card.title, card.before, card.after].includes(card.impact) && card.impact;
    return [
      ["Before", card.before || "—"],
      ["Now", [card.after || "—", impact && el("p", { class: "outcome-limit" }, impact)]]
    ];
  }
  if (card.case || card.choice) return [
    ...(!card.prompt ? [["Question", card.case || "—"]] : []), ["Chosen approach", card.choice || "—"],
    ["Reason", card.reason], ["Other options", arr(card.alternatives).join(" · ")]
  ];
  if (card.existing || card.stored) return [
    ["Existing data", card.existing || "—"], ["New data", card.stored || "—"]
  ];
  if (card.state) return [
    ["What did we want to check?", STATE_CHECK[card.state] || card.state],
    ["Was it checked?", [el("strong", {}, stateChecked(card) ? "Yes." : card.checked ? "Not yet." : "No."), !card.checked && card.reason && " " + card.reason]]
  ];
  return [];
}
function renderPairText(card) {
  const pair = itemPairRows(card);
  if (!pair.length) return null;
  const className = card.before || card.after ? "item-pair before-after" : "item-pair";
  return el("dl", { class: className }, pair.map(([label, answer]) => el("div", {}, el("dt", {}, label), el("dd", {}, answer))));
}
function detailRows(card) {
  const t = review.ticket || {};
  const notes = feedbackFor(card).filter(f => f.action !== "question");
  const sources = arr(card.sources).length ? sourceFileLinks(card) : null;
  return [
    ["Who", card.role], ["Where", card.surface], ["When", card.trigger],
    ["Checked", cardStatusText(card)],
    ...arr(review.checks).filter(q => q.card === card.id && q.gap).flatMap(q =>
      [["Not tested", q.gap], ["What was tried", q.attempt]]),
    ...arr(card.claims).map(claim => [claim.example ? exampleLabel(claim) : statusText(claim.status), claim.text]),
    ["Label", card.label], ["Original question", card.prompt && card.case],
    ["Ticket", card.kind === "decision" ? (t.found ? (t.title || t.reference) + (t.title && t.reference ? " · " + t.reference : "") :
      "No ticket found" + (arr(t.searched).length ? ". Checked " + t.searched.join(", ") : "")) : null],
    ["Why", !["state", "decision"].includes(card.kind) ? card.reason : null],
    ["Migration", card.migration], ["Deletion and undo", card.deletion],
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
  if (!conversation.length) return null;
  return el("section", { class: "conversation", id: "conversation", "aria-labelledby": "conversation-title" },
    el("div", { class: "conversation-head" },
      el("h2", { id: "conversation-title", tabindex: "-1" }, conversation.some(isChangeRequest) ? "Conversation" : "Questions"),
      canAsk && card.kind !== "summary" && btn(hasQuestions ? "Ask a follow-up" : "Ask a question", startQuestion,
        { class: "btn", "data-focus": "follow-up" })),
    card.kind !== "summary" && !S.compose && conversation.some(f => isWebFollowUp(f) && !f.answer) && agentConnectionPrompt(),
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
const notesButtonLabel = hasNotes => [icon("notes", 17, 1.65),
  el("span", { class: "tool-label" }, hasNotes ? "My notes" : "Add note")];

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
    button.title = hasNotes ? "My notes" : "Add note";
    fill(button, notesButtonLabel(hasNotes));
  }
}

function itemNotesButton(item) {
  if (!itemsWithNotes.has(item.id)) {
    itemsWithNotes.set(item.id, false);
    loadItemNotes(item.id).then(result => showNotePresence(item.id, result.notes.length > 0)).catch(() => {});
  }
  return btn(notesButtonLabel(itemsWithNotes.get(item.id)), event => openItemNotes(item, event.currentTarget), {
    id: "open-item-notes", title: itemsWithNotes.get(item.id) ? "My notes" : "Add note", "data-item": item.id, "data-focus": "item-notes",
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
  // For a mixed case the two rows label prediction and observation separately.
  const mixed = finding && card.status === "inferred" && arr(card.claims).some(c => c.example && c.status === "verified");
  const frames = framesFor(item);
  if (S.evidence && !frames.some(frame => frame.key === S.evidence)) S.evidence = null;
  const list = readingList();
  const index = list.findIndex(c => c.id === item.id);
  const kind = item.sweep ? "Additional screenshot" : watchLabels.get(card.watch) || ITEM_KIND_TITLE[card.kind];
  const codeButton = card && itemCodeButton(card);
  const notesButton = !staticReview && itemNotesButton(item);
  const tools = (codeButton || notesButton) && el("div", { class: "item-tools" },
    decidable(card) && !S.compose && btn([icon("question", 15), "Ask"], startQuestion,
      { class: "btn phone-tool", "aria-label": "Ask a question", "data-focus": "phone-ask" }),
    decidable(card) && !needsDecision(card) && !S.compose && btn([icon("change", 15), "Request a change"], () => startFeedback("change"),
      { class: "btn phone-tool", "data-focus": "phone-change" }),
    codeButton, notesButton);
  const head = el("header", { class: "item-head" },
    el("div", { class: "item-context" },
      finding ? el("span", { class: "risk-label" }, icon("flag", 16), "Risk") :
        kind && el("span", { class: "item-kind" }, kind),
      finding && !mixed && el("span", {}, cardStatusText(card)),
      index >= 0 && el("span", {}, "Item " + (index + 1) + " of " + list.length),
      !finding && card?.role && el("span", {}, card.role)),
    tools,
    el("div", { class: "item-story" },
      card && itemNotes(card).map(([cls, name, text]) => el("p", { class: "note " + cls }, icon(name, 15, 1.8), text)),
      el("h1", {}, item.title),
      item.sweep ? el("p", { class: "lead" }, "Vire captured this page to check for side effects.") :
        finding ? renderRisk(card, frames) : renderChange(card, frames)));
  const parts = [head, card && !staticReview && renderConversation(card)];
  if (frames.length) {
    parts.push(el("div", { class: "evidence-stack" }, frames.map((frame, i) =>
      renderStage(item, frame, i, frames.length))));
  }
  parts.push(captureStatusNotice());
  if (card) {
    parts.push(el("div", { class: "details" },
      el("button", { type: "button", class: "disclose", "aria-expanded": String(S.details), "aria-controls": "item-details", "data-focus": "details",
        onclick: () => toggleDetails(card.id) }, "Technical details", icon("right", 16, 2)),
      el("dl", { class: "facts", id: "item-details", hidden: !S.details }, S.details && detailRows(card).flatMap(([label, value, menu]) =>
        [el("dt", { class: menu && "detail-file-label" }, label, menu), el("dd", {}, value)]))));
  }
  return el("div", { class: "stack", style: { gap: "22px" } }, parts);
}

function renderChange(card, frames) {
  const impact = !card.before && !card.after && card.impact !== card.title && card.impact;
  const pair = renderPairText(card);
  const explanation = !pair && (card.reason || arr(card.claims).find(c => !c.example && !c.effect)?.text);
  const example = arr(card.claims).find(c => c.example);
  return [
    impact && el("p", { class: "item-impact" }, impact),
    pair || (explanation && explanation !== impact && el("p", { class: "item-explanation" }, explanation)),
    secondaryEffects(card),
    example && el("p", { class: "claim-limit" }, el("strong", {}, exampleLabel(example)), " ", example.text),
    card.prompt && el("p", { class: "decision-prompt" }, card.prompt),
    renderBasis(card, [card.title, card.before, card.after, card.impact, explanation, example?.text]),
    card.example && quickTable(card.example),
    itemExplanation(card, frames, explanation)
  ];
}

// Keep the consequence in the story even with its explanation closed.
function secondaryEffects(card) {
  const effects = arr(card.claims).filter(c => c.effect);
  if (!effects.length) return null;
  // The item already names the basis when all claims agree. Qualify effects
  // individually if their evidence differs or a test limitation takes its place.
  const mixed = arr(card.claims).some(c => c.status !== card.status);
  const hasGap = arr(review.checks).some(q => q.card === card.id && q.gap);
  const line = c => [(mixed || (hasGap && c.status !== "verified")) && el("strong", {}, statusText(c.status), " "), c.effect];
  return el("dl", { class: "item-pair before-after secondary-effects" },
    el("div", {}, el("dt", {}, "Also"), el("dd", {}, effects.length === 1 ? line(effects[0]) :
      el("ul", {}, effects.map(c => el("li", {}, line(c)))))));
}

function itemExplanation(card, frames, lead) {
  const expanded = expandedItem(card.id);
  const risk = card.kind === "finding";
  const claims = arr(card.claims);
  const example = claims.find(c => c.example);
  const checks = arr(review.checks).filter(q => q.card === card.id && q.gap);
  // Keep one copy of the example, the visible limit and any result already
  // shown beside a comparison. Older reports can use their supporting claims.
  const visible = new Set([lead, card.title, card.before, card.after, card.scenario, card.failure,
    card.existing, card.stored, card.prompt, card.choice, example?.text, checks[0]?.gap]);
  if (!risk) visible.add(card.impact);
  if (!card.prompt) visible.add(card.expected);
  if (!checks.length) visible.add(uncertainClaim(card)?.text);
  for (const frame of frames) {
    if (frame.result && !frame.result.effect) visible.add(frame.result.text);
  }
  const rows = [];
  function add(label, text) {
    if (!text || visible.has(text)) return;
    visible.add(text);
    const last = rows.at(-1);
    if (last?.label === label) last.lines.push(text);
    else rows.push({ label, lines: [text] });
  }
  add("How it works", card.explanation);
  if (risk) {
    if (card.prompt) add("Expected", card.expected);
    add("Context", card.impact);
  }
  for (const c of claims) {
    if (c.effect) add(statusText(c.status), c.text);
  }
  if (card.kind === "data") {
    add("Migration", card.migration);
    add("Deletion and undo", card.deletion);
  }
  if (card.kind !== "state" && card.kind !== "decision") add("Why", card.reason);
  for (const c of claims) {
    if (!c.effect && !c.example) add(statusText(c.status), c.text);
  }
  for (const q of checks) {
    add("Not tested", q.gap);
    add("What was tried", q.attempt);
  }
  const table = risk && example && card.example;
  if (!rows.length && !table) return null;
  return el("div", { class: "item-depth" },
    btn([icon(expanded ? "down" : "right", 16, 2), expanded ? "Hide item details" : "Explain this item"],
      () => toggleExplanation(card.id), { class: "depth-toggle", "data-focus": "item-depth",
        "aria-expanded": String(expanded), "aria-controls": "item-explanation" }),
    el("div", { id: "item-explanation", hidden: !expanded },
      expanded && rows.length && el("dl", { class: "item-pair explanation-rows" }, rows.map(({ label, lines }) =>
        el("div", {}, el("dt", {}, label), el("dd", {}, lines.length === 1 ? lines[0] :
          el("ul", {}, lines.map(text => el("li", {}, text))))))),
      expanded && table && quickTable(table)));
}

function uncertainClaim(card) {
  const claims = arr(card.claims).filter(c => !c.example && !c.effect);
  return claims.find(c => c.status === "unverified") ||
    (card.status === "verified" && claims.find(c => c.status === "inferred"));
}

function renderBasis(card, visible) {
  // A captured screen may support one part of the story without proving the
  // outcome. Surface the most uncertain claim and keep all sources in Details.
  const checks = arr(review.checks).filter(q => q.card === card.id && q.gap && !visible.includes(q.gap));
  if (checks.length) {
    const first = checks[0];
    const remaining = new Set(checks.map(q => q.gap)).size - 1;
    const observed = arr(review.scenarios).some(s => s.id === first.scenario && s.beforeUnavailable) &&
      evidenceFor(card).some(e => e.scenario === first.scenario && e.status === "verified" && !e.flaky && arr(e.shots).some(s => s.after));
    return el("p", { class: "claim-limit" }, el("strong", {}, observed ? "Screenshot comparison unavailable" : "Not tested"), " ", first.gap,
      remaining > 0 && !expandedItem(card.id) && " (+" + remaining + " in item details)");
  }
  const limit = uncertainClaim(card);
  if (limit && !visible.includes(limit.text)) {
    return el("p", { class: "claim-limit" }, el("strong", {}, statusText(limit.status)), " ", limit.text);
  }
  if (card.kind === "finding" || (card.status === "verified" && arr(card.claims).some(c => c.example && c.status === "verified"))) return null;
  return el("p", { class: "item-basis" }, cardStatusText(card));
}

function exampleLabel(claim) {
  return claim.status === "verified" ? "Tested example" :
    arr(claim.evidence).length ? "Example to recheck" : "Illustrative example";
}

function renderRisk(card, frames) {
  const tested = card.status === "verified" && (arr(card.claims).some(c => c.answers && c.status === "verified") ||
    arr(card.claims).every(c => c.status === "verified"));
  const rows = [["When", card.scenario], [tested ? "What happened" : "Possible impact", card.failure], [!card.prompt && "Expected", card.expected]]
    .filter(([label, text]) => label && text && text !== card.title);
  const example = arr(card.claims).find(c => c.example);
  // An illustrative case explains the risk. A test may only establish part of it.
  const result = frames.find(f => f.inline)?.result;
  if (example) rows.push([exampleLabel(example), example.text]);
  if (result) rows.push(["Test result", result.text]);
  return [
    el("dl", { class: "finding-facts item-pair" },
      rows.map(([name, text]) => el("div", {}, el("dt", {}, name), el("dd", {}, text)))),
    !example && card.example && quickTable(card.example),
    secondaryEffects(card),
    renderBasis(card, [card.title, card.scenario, card.failure, example?.text, result?.text]),
    card.prompt && el("p", { class: "decision-prompt" }, card.prompt),
    itemExplanation(card, frames)
  ];
}

// Only the last inspected comparison is linked in the URL. Other comparisons
// keep their own controls while the reviewer works through this item.
function renderStage(item, f, index, total) {
  const id = evidenceElementId(f.key);
  const titleId = id + "-title";
  const isShot = f.kind === "shot" && Boolean(f.before || f.after);
  const isText = f.kind === "text";
  const step = isShot && arr(review.journeys).flatMap(j => arr(j.steps)).find(s =>
    s.note && arr(s.shots).includes(f.e.scenario + "#" + f.n) && arr(s.cards).includes(item.id));
  const comparison = S.comparisons.get(f.key) || { mode: "pair", swipe: 50 };
  const setMode = mode => {
    S.evidence = f.key;
    S.comparisons.set(f.key, { ...comparison, mode });
    const focus = document.activeElement?.dataset.focus;
    const updated = renderStage(item, f, index, total);
    $(id).replaceWith(updated);
    if (focus) updated.querySelector('[data-focus="' + CSS.escape(focus) + '"]')?.focus({ preventScroll: true });
    writeReviewLocation();
  };
  const fullText = comparison.mode === "full";
  const folded = f.compact && !fullText && comparison.mode !== "changes";
  const paired = isShot && Boolean(f.before && f.after);
  const modes = [["pair", [el("span", { class: "wide-pair" }, "Side by side"), el("span", { class: "stacked-pair" }, "Both")]], ["swipe", "Swipe"], ...(f.highlight ? [["diff", "Pixel diff"]] : [])];
  const mode = !S.marking && paired && modes.some(([key]) => key === comparison.mode) ? comparison.mode : "pair";
  const summary = f.result && !f.inline && !f.result.example && !f.result.effect && f.result.text;
  const related = isShot && item.kind === "finding" && item.status !== "verified";
  const control = isText && f.result && !f.result.answers && arr(review.checks).some(q => q.card === item.id);
  const kind = related ? "Related screen" : control ? "Supporting test" : summary ? "Test result" : "Evidence";
  const count = total > 1 ? "Evidence " + (index + 1) + " of " + total : "";
  const position = count && kind !== "Evidence" ? count + " · " + kind : count || kind;
  const outputLabel = folded ? "View full output" : "Hide output";
  const head = el("div", { class: "stage-head" + (folded && f.result && !summary ? " output-link" : "") },
    folded && f.result ? el("div", { class: "frame-heading" },
      el("h2", { class: "evidence-position", id: titleId }, !summary && f.title ? position + " · " + f.title : position),
      summary && el("p", { class: "test-result" }, summary)) :
    el("div", { class: "frame-heading" }, el("div", { class: "evidence-position" }, position),
      el("div", { class: "frame-title" }, el("h2", { id: titleId }, f.title),
      paired && f.changedPixels === 0 && el("span", { class: "muted" }, "Identical screenshots"),
      isText && f.label && el("span", { class: "muted" }, f.label)),
    f.context && el("p", { class: "capture-context" }, f.context)),
    el("div", { class: "grow" }),
    isText && !folded && el("div", { class: "tabs", role: "group", "aria-label": "Text comparison" },
      [["Changes", false], ["Full text", true]].map(([label, full]) => btn(label, () => {
        if (full !== fullText) setMode(full ? "full" : "changes");
      }, { class: "seg", "aria-pressed": String(full === fullText), "data-focus": "text-mode:" + f.key + ":" + full }))),
    f.compact && btn([icon(folded ? "right" : "down", 15), outputLabel],
      () => setMode(folded ? "full" : "pair"),
      { class: "btn", "aria-expanded": String(!folded), "aria-label": outputLabel + " for " + f.title, "data-focus": "output:" + f.key }),
    paired && !S.marking && el("div", { class: "tabs", role: "group", "aria-label": "Compare " + f.title },
      modes.map(([key, label]) => el("button", { type: "button", class: "seg",
        "aria-pressed": String(mode === key), "data-focus": "mode:" + f.key + ":" + key,
        onclick: () => setMode(key) }, label))),
    isShot && !S.marking && btn([icon("full", 15), "Enlarge"], event => showScreenshots(f, event.currentTarget, mode),
      { class: "btn", "aria-haspopup": "dialog", "data-focus": "stage-preview:" + f.key }));
  let body;
  if (isText) body = !folded && (fullText ? fullTextEvidence(f) : textEvidenceDiff(f));
  else if (!isShot) body = el("p", { class: "note" }, icon("clock", 16), f.e?.problem || "Evidence hasn’t been captured yet.");
  else if (mode === "swipe") body = swipeView(f, comparison.swipe, {
    onInput: value => { comparison.swipe = value; },
    onChange: () => { S.evidence = f.key; writeReviewLocation(); }
  });
  else if (mode === "diff") body = pixelDiffView(f, { expandable: true });
  else body = pairView(f);
  const notes = [
    f.e?.problem && (isShot || isText) && el("p", { class: "stage-note warn" }, f.e.problem),
    f.e && f.e.flaky && el("p", { class: "stage-note warn" }, "Captures of this differed between runs, so treat it as unsure.")
  ];
  return el("section", { id, class: "stage", tabindex: "-1", "aria-labelledby": titleId }, head,
    !folded && summary && el("p", { class: "test-result" }, summary),
    step && el("p", { class: "step-explanation" }, step.note),
    (body || notes.some(Boolean)) && el("div", { class: "stage-in" }, body, notes));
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
function screenshotButton(frame, view, attrs, ...children) {
  return btn(children, event => showScreenshots(frame, event.currentTarget, view), { ...attrs, "aria-haspopup": "dialog" });
}
function showScreenshots(frame, trigger, initialView = "pair") {
  const dialog = $("screenshot-dialog");
  const sides = [["before", "Before", "ArrowLeft"], ["after", afterCaption(frame), "ArrowRight"]].filter(([key]) => frame[key]);
  const paired = sides.length === 2;
  const views = [...sides];
  if (paired) views.push(["pair", "Compare"], ["swipe", "Swipe"]);
  if (frame.highlight) views.push(["diff", "Pixel diff"]);
  const images = el("div", { class: "screenshot-images" }, sides.map(([key, label]) =>
    el("figure", { "data-side": key }, el("figcaption", {}, label), el("img", { src: reviewResource(frame[key]), alt: label + ": " + frame.title }))));
  const swipe = paired && swipeView(frame, S.comparisons.get(frame.key)?.swipe ?? 50);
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
  fill(dialog, el("div", { class: "screenshot-head" }, el("div", { class: "screenshot-heading" },
    el("h2", { id: "screenshot-title" }, frame.title), frame.context && el("p", { class: "capture-context" }, frame.context)),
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
function afterCaption(frame) {
  return frame.partial ? "Updated version only" : frame.new ? "New screen" : "After";
}
function pairView(f) {
  const afterLabel = afterCaption(f);
  const shotClass = "shot" + (f.cropped ? " cropped-shot" : "");
  const open = side => screenshotButton(f, "pair", {
    class: shotClass + " shot-button", "aria-label": "Open " + side + " screenshot", "data-focus": "frame-preview:" + f.key + ":" + side
  }, shotImg(f[side], "", { loading: "lazy" }), screenshotExpandIcon());
  const after = f.after && (S.marking ? el("div", { class: shotClass }, shotImg(f.after, afterLabel + ": " + f.title)) : open("after"));
  if (after) markable(after, f);
  return el("div", { class: f.before && after ? "pair" : "pair single" },
    f.before && el("figure", {}, el("figcaption", {}, "Before"), open("before")),
    after && el("figure", {}, el("figcaption", { class: "after" }, afterLabel, S.marking && el("span", { class: "mark-hint" }, "Drag to mark an area")), after));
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
      S.evidence = frame.key;
      S.comparisons.delete(frame.key);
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

async function decide(card, kind, text) {
  if (S.sending) return;
  const body = { card: card.id, revision: card.revision, action: ACTION[kind], text: text || "" };
  if (kind !== "approve" && kind !== "accept-risk" && S.box) {
    if (!framesFor(card).some(f => f.key === S.box.key && f.after === S.box.image)) {
      toast("This screenshot changed. Clear the marked area and mark it again.", { problem: true });
      return;
    }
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
    const isCurrent = S.view === card.id || S.view === "summary" && card.id === "@review";
    if (isCurrent) Object.assign(S, { compose: null, draft: "", marking: false, box: null });
    await refresh();
    if (!isCurrent || S.view !== card.id && !(S.view === "summary" && card.id === "@review")) return;
    if (kind === "question") {
      $("conversation")?.scrollIntoView({ block: "nearest" });
      return;
    }
    if (needsDecision(card)) {
      go(nextItem(card.id));
      toast(WORD[kind]);
    } else render();
  } catch (error) { render(); toast("Feedback saved. Refresh the review to see it.", { problem: true }); }
}

function hideDock() {
  const dock = $("dock");
  dock.hidden = true;
  dock.replaceChildren();
}

function renderDock(item) {
  const dock = $("dock");
  const allDone = !pendingDecisions().length;
  const finish = !staticReview && review.reviewedRound !== review.round;
  let row;
  if (!item && S.compose) item = reviewThread();
  if (!item) return hideDock();
  const next = nextItem(item.id);
  const forward = [next === "summary" ? "Summary" : "Next item", icon("right", 15)];
  if (!decidable(item.sweep ? null : item)) {
    row = el("div", { class: "dock-row" },
      el("span", { class: "dock-text fill" }, staticReview ? "This is a shared copy, so feedback is off." :
        item.sweep ? "Nothing to approve here." : "You can't respond to this change right now."),
      btn(forward, () => go(next), { "data-focus": "next-item" }));
  } else if (S.compose) {
    const question = S.compose === "question";
    const fix = S.compose === "request-fix";
    const connection = agentConnectionPrompt({ composing: true });
    const color = question ? "var(--question)" : "var(--change)";
    const fillColor = question ? TONE.question : TONE.change;
    const canMark = framesFor(item).some(frame => frame.kind === "shot" && frame.after);
    const marked = Boolean(S.box);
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
        (canMark || marked) && btn([svg("svg", { width: 15, height: 15, viewBox: "0 0 20 20", fill: "none", stroke: "currentColor", "stroke-width": 1.7, "aria-hidden": "true" },
          svg("rect", { x: 3, y: 3, width: 14, height: 14, rx: 2, "stroke-dasharray": "3 2.6" })),
        S.marking ? "Drag on a screenshot" : marked ? "Clear the marked area" : "Mark an area"], () => {
          if (marked) S.box = null; else S.marking = !S.marking;
          render();
        }, { "aria-pressed": String(S.marking), "data-focus": "mark", style: S.marking || marked ? { borderColor: "var(--question)", color: "var(--question)" } : {} }),
        el("div", { class: "grow" }),
        btn("Cancel", () => { Object.assign(S, { compose: null, draft: "", marking: false, box: null }); render(); }, { "data-focus": "cancel" }),
        send));
  } else {
    const finding = item.kind === "finding";
    const ask = () => btn([icon("question", 16, 2, { stroke: "var(--question)" }), "Ask a question"], startQuestion, { class: "btn big plain desktop-tool", "data-focus": "ask" });
    const hasConversation = feedbackFor(item).some(f => f.action === "question" || isChangeRequest(f));
    const v = reviewDecision(item);
    if (needsDecision(item) && v) {
      const [status, label] = isWebFollowUp(v.f) ? feedbackStatus(v.f) : ["", ""];
      row = el("div", { class: "dock-row" },
        el("span", { class: "verdict" }, el("span", { class: "verdict-dot", "aria-hidden": "true", style: { background: TONE[v.kind] } }, icon(verdictIcon(v.kind), 12, 2.6)), WORD[v.kind]),
        el("span", { class: "grow dock-text " + status }, label && el("span", { class: "desktop-tool" }, label)),
        !hasConversation && ask(),
        btn("Edit", () => { S.reopen.add(item.id); render(); }, { class: "btn plain", "aria-label": "Edit decision", "data-focus": "undo" }),
        allDone && finish && next === "summary" ? btn("Finish round", finishRound, { class: "btn yellow" })
          : btn(forward, () => go(next), { "data-focus": "next-item" }));
    } else if (finding) {
      row = el("div", { class: "dock-row" },
        btn([icon("change", 16, 2), "Request fix"], () => startFeedback("request-fix", item.expected.slice(0, 8000)),
          { class: "btn big strong", "data-focus": "request-fix" }),
        btn([icon("flag", 16, 2), "Accept risk"], () => decide(item, "accept-risk"),
          { class: "btn big", "data-focus": "accept-risk" }),
        !hasConversation && ask(),
        el("div", { class: "grow" }),
        btn("Decide later", () => go(next), { class: "btn big plain defer", "data-focus": "skip" }));
    } else {
      row = el("div", { class: "dock-row" + (needsDecision(item) ? " choice-dock" : " info-dock") },
        reviewMark(item, "dock"),
        needsDecision(item) && btn([icon("approve", 16, 2.4), el("span", {}, "Approve", el("span", { class: "wide-action" }, " choice"))], () => decide(item, "approve"), { class: "btn big strong", "data-focus": "approve", "aria-label": "Approve choice" }),
        !needsDecision(item) && ask(),
        btn([icon("change", 16, 2, { stroke: "var(--change)" }), "Request a change"], () => startFeedback("change"), { class: "btn big" + (needsDecision(item) ? "" : " plain desktop-tool"), "data-focus": "change" }),
        needsDecision(item) && ask(),
        el("div", { class: "grow" }),
        btn(needsDecision(item) ? "Decide later" : forward,
          () => go(next), { class: "btn big " + (needsDecision(item) ? "plain defer" : "yellow"), "data-focus": "skip" }));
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
  readReviewLocation(true);
  window.addEventListener("popstate", () => {
    const wasCodePage = Boolean(S.code);
    const evidence = new URLSearchParams(location.search).get("evidence");
    readReviewLocation();
    render();
    revealActiveRailRow();
    const restoredURL = location.href;
    // Let the browser finish restoring its scroll position before revealing the URL's target.
    requestAnimationFrame(() => {
      if (location.href !== restoredURL) return;
      if (wasCodePage && !S.code) {
        revealSelectedStep();
        restoreCodeOrigin();
      } else if (S.view === "summary" && !S.code && !S.journey) {
        scrollReviewToTop();
      } else if (!S.code && S.view !== "summary") {
        revealEvidence(evidence);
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
