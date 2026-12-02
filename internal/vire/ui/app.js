"use strict";

const $ = id => document.getElementById(id);
const sections = [
  ["behavior", "Behavior changes"], ["decision", "Decisions the ticket did not cover"],
  ["state", "States and edge cases"], ["data", "Data changes"],
  ["architecture", "Product-level architecture"], ["not-verified", "Not verified"]
];
const states = ["empty", "loading", "error", "no permission", "very long text", "many items",
  "narrow width", "other languages", "right-to-left"];
const actions = { approve: "Approve", question: "Question", suggest: "Suggest change" };
const staticReview = Boolean(window.VIRE_REVIEW);
let review, etag, currentMap, selectedNode, role, onlyChanges, planState, toastTimer;

function el(tag, attrs, ...children) {
  const node = document.createElement(tag);
  for (const [key, value] of Object.entries(attrs || {})) {
    if (value === undefined || value === null || value === false) continue;
    if (key === "class") node.className = value;
    else if (key.startsWith("on")) node.addEventListener(key.slice(2), value);
    else node.setAttribute(key, value === true ? "" : value);
  }
  for (const child of children.flat(Infinity)) {
    if (child === undefined || child === null || child === false) continue;
    node.append(child);
  }
  return node;
}
const p = (text, cls) => el("p", { class: cls }, text);
const pill = status => el("span", { class: "status " + status }, status);
const btn = (label, run, attrs) => el("button", { type: "button", ...attrs, onclick: run }, label);
const arr = value => value || [];

function toast(message) {
  $("toast").textContent = message;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { $("toast").textContent = ""; }, 4800);
}
async function post(path, body) {
  const response = await fetch(path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
  if (!response.ok) throw new Error(await response.text());
}
async function refresh() {
  const res = await fetch("api", { headers: etag ? { "If-None-Match": etag } : {} });
  if (res.ok) {
    etag = res.headers.get("ETag");
    setReview(await res.json());
  } else if (res.status !== 304) throw new Error("The live review is unavailable.");
  const plan = await fetch("plan");
  if (plan.ok) {
    const next = await plan.json();
    if (JSON.stringify(next) !== JSON.stringify(planState)) renderPlan(next);
  }
}
function setReview(data) {
  if (!review || review.round !== data.round || review.reviewedRound !== data.reviewedRound)
    onlyChanges = !staticReview && Boolean(data.reviewedRound && data.reviewedRound < data.round);
  review = data;
  $("loading").hidden = true;
  $("summary").hidden = false;
  $("workspace").hidden = false;
  render();
}
function render() {
  $("branch").textContent = review.branch + (staticReview ? " · Shared review" : "");
  const top = $("round-actions");
  top.replaceChildren();
  if (review.reviewedRound && review.reviewedRound < review.round)
    top.append(btn(onlyChanges ? "Show all changes" : "Show this round", () => { onlyChanges = !onlyChanges; selectedNode = undefined; render(); }));
  if (!staticReview && review.reviewedRound !== review.round)
    top.append(btn("Finish round", async () => {
      try { await post("round", {}); await refresh(); toast("Round saved"); }
      catch (error) { toast(error.message); }
    }));
  const c = review.commits;
  $("summary").replaceChildren(
    el("h1", {}, "Behavior review"),
    p(review.summary || "The agent is preparing this review."),
    el("div", { class: "summary-meta fine" },
      review.summary && pill(review.summaryStatus),
      el("span", { title: c.mergeBase }, "Before " + c.mergeBase.slice(0, 8)),
      el("span", { title: c.head }, "After " + c.head.slice(0, 8)),
      el("span", {}, "Round " + review.round))
  );
  renderNavigation();
  renderMap();
  renderCards();
}
function renderNavigation() {
  const nav = $("navigation");
  nav.replaceChildren(el("a", { href: "#behavior-map" }, "Behavior map"));
  if (arr(review.undeclared).length) nav.append(el("a", { href: "#independent" }, "Undeclared changes"));
  for (const [id, label] of sections) {
    if (!onlyChanges || visibleCards().some(card => card.kind === id)) nav.append(el("a", { href: "#" + id }, label));
  }
  if (arr(review.evidence).some(e => e.sweep)) nav.append(el("a", { href: "#sweep" }, "Visual sweep"));
  const roles = [...new Set(arr(review.cards).map(card => card.role).filter(Boolean))].sort();
  if (roles.length > 1) {
    const select = el("select", { "aria-label": "Filter by role", onchange: event => {
      role = event.target.value || undefined;
      selectedNode = undefined;
      render();
    }}, el("option", { value: "" }, "All roles"), roles.map(value => el("option", { value }, value)));
    select.value = role || "";
    nav.append(select);
  }
}
function visibleCards() {
  return arr(review.cards).filter(card => {
    if (role && card.role && role !== card.role) return false;
    return onlyChanges ? card.round > review.reviewedRound : card.change !== "removed";
  });
}
function renderMap() {
  const target = $("behavior-map");
  const flows = arr(review.flows);
  const title = el("h2", { id: "map-title" }, "Behavior map");
  const header = el("div", { class: "map-head" }, title);
  target.replaceChildren(header);
  if (!flows.length) {
    target.append(p("This branch has no saved product map.", "map-foot"));
    return;
  }
  let flow = flows.find(f => f.id === currentMap) || flows[0];
  const mapSelect = el("select", { class: "map-select", "aria-label": "Product area", onchange: event => {
    currentMap = event.target.value;
    selectedNode = undefined;
    render();
  }}, flows.map(f => el("option", { value: f.id }, f.title)));
  mapSelect.value = flow.id;
  header.append(mapSelect);
  const nodes = arr(flow.nodes).filter(node => !role || !arr(node.roles).length || node.roles.includes(role));
  const edges = arr(flow.edges).filter(edge => nodes.some(n => n.id === edge.from) && nodes.some(n => n.id === edge.to));
  const graph = el("div", { class: "graph" });
  const canvas = el("canvas", { "aria-hidden": "true" });
  graph.append(canvas);
  const boxes = new Map(), levels = graphLevels(nodes, edges);
  const cards = visibleCards();
  nodes.forEach(node => {
    const changed = cards.some(card => card.surface === node.id);
    const label = el("span", {}, node.title);
    const button = btn(label, () => {
      if (node.map && !changed) {
        currentMap = node.map;
        selectedNode = undefined;
      } else {
        selectedNode = selectedNode === node.id ? undefined : node.id;
      }
      render();
      if (selectedNode) {
        const firstCard = [...document.querySelectorAll("article")].find(card => card.dataset.surface === selectedNode);
        if (firstCard) firstCard.scrollIntoView({ block: "start" });
      }
    }, { class: "node" + (changed || node.new ? " changed" : ""), "aria-pressed": String(selectedNode === node.id) });
    button.append(el("small", {}, [node.kind, node.new && "New", changed && "Changed"].filter(Boolean).join(" · ")));
    button.style.gridColumn = levels.get(node.id) + 1;
    graph.append(button);
    boxes.set(node.id, button);
  });
  const scroll = el("div", { class: "graph-scroll" }, graph);
  target.append(scroll);
  if (!nodes.length) target.append(p("No surfaces for this role.", "map-foot"));
  if (selectedNode) target.append(p("Showing cards for " + (nodes.find(n => n.id === selectedNode)?.title || selectedNode) + ".", "map-foot"),
    btn("Clear map selection", () => { selectedNode = undefined; render(); }));
  if (nodes.find(n => n.id === selectedNode)?.map) target.append(btn("Open nested map", () => {
    currentMap = nodes.find(n => n.id === selectedNode).map; selectedNode = undefined; render();
  }));
  if (edges.length) target.append(el("details", { class: "trigger-list" }, el("summary", {}, "Actions and triggers"),
    el("ul", {}, edges.map(edge => el("li", {}, boxes.get(edge.from).firstChild.textContent + " → " +
      boxes.get(edge.to).firstChild.textContent + " · " + edge.trigger)))));
  requestAnimationFrame(() => drawEdges(graph, canvas, boxes, edges));
}
function graphLevels(nodes, edges) {
  const levels = new Map();
  const visit = (id, level) => {
    if (levels.has(id)) return;
    levels.set(id, level);
    for (const edge of edges.filter(e => e.from === id)) visit(edge.to, Math.min(3, level + 1));
  };
  nodes.filter(n => !edges.some(e => e.to === n.id)).forEach(n => visit(n.id, 0));
  nodes.forEach(n => visit(n.id, 0));
  return levels;
}
function drawEdges(graph, canvas, boxes, edges) {
  const root = graph.getBoundingClientRect();
  const ratio = window.devicePixelRatio || 1;
  if (!root.width || !root.height) return;
  canvas.width = root.width * ratio; canvas.height = root.height * ratio;
  canvas.style.width = root.width + "px"; canvas.style.height = root.height + "px";
  const ctx = canvas.getContext("2d");
  ctx.scale(ratio, ratio);
  ctx.strokeStyle = "#799888"; ctx.fillStyle = "#4d7662"; ctx.lineWidth = 1.5;
  for (const edge of edges) {
    const a = boxes.get(edge.from).getBoundingClientRect();
    const b = boxes.get(edge.to).getBoundingClientRect();
    const forward = b.left > a.right;
    const x = (forward ? a.right : a.left) - root.left;
    const targetX = b.left - 4 - root.left;
    const y = a.top + a.height / 2 - root.top, targetY = b.top + b.height / 2 - root.top;
    const bend = forward ? (x + targetX) / 2 : Math.max(0, Math.min(x, targetX) - 13);
    ctx.beginPath(); ctx.moveTo(x, y); ctx.bezierCurveTo(bend, y, bend, targetY, targetX, targetY); ctx.stroke();
    ctx.beginPath(); ctx.moveTo(targetX + 4, targetY); ctx.lineTo(targetX - 3, targetY - 4);
    ctx.lineTo(targetX - 3, targetY + 4); ctx.fill();
  }
}
window.addEventListener("resize", () => { if (review) renderMap(); });

function renderCards() {
  const independent = $("independent");
  independent.replaceChildren();
  if (arr(review.undeclared).length) independent.append(el("div", { class: "notice" },
    el("h2", {}, "Undeclared changes"),
    p("A separate pass found these user-visible changes outside the original cards."),
    el("ul", {}, review.undeclared.map(f => el("li", {}, f.title)))));
  const groups = $("cards");
  const cards = visibleCards().filter(card => !selectedNode || card.surface === selectedNode);
  groups.replaceChildren();
  if (onlyChanges && !cards.length) groups.append(p("No cards changed in this round.", "muted"));
  for (const [kind, title] of sections) {
    const group = cards.filter(card => card.kind === kind);
    if (onlyChanges && !group.length) continue;
    const section = el("section", { id: kind, class: kind }, el("h2", {}, title));
    if (kind === "decision" && !selectedNode) {
      const t = review.ticket;
      section.append(p(t.found ? "Ticket: " + (t.title || t.reference) + (t.title && t.reference !== t.title ? " · " + t.reference : "") :
        "No ticket was found." + (arr(t.searched).length ? " Checked " + t.searched.join(", ") + "." : ""), "muted"));
    }
    if (kind === "state" && !selectedNode) {
      section.append(el("div", { class: "state-list" }, states.map(state => {
        const row = group.find(card => card.state === state);
        const checked = row?.checked && evidenceFor(row).some(e => e.status === "verified" && !e.flaky && arr(e.shots).length);
        return p(state + " · " + (checked ? "Checked" : "Not checked") + (row?.reason ? " · " + row.reason : ""));
      })));
    }
    if (group.length) section.append(...group.map(renderCard));
    else if (kind !== "state") section.append(p(onlyChanges ? "No changes in this round." : "No cards recorded.", "muted"));
    groups.append(section);
  }
  const sweep = $("sweep");
  const results = arr(review.evidence).filter(e => e.sweep);
  sweep.replaceChildren();
  if (results.length) sweep.append(el("h2", {}, "Visual sweep"), ...results.map(e => renderEvidence(e)));
}
function evidenceFor(card) {
  const references = arr(card.scenarios);
  return arr(review.evidence).filter(e => arr(card.evidence).includes(e.id) || references.includes(e.scenario))
    .sort((a, b) => rank(a) - rank(b));
  function rank(e) { const i = references.indexOf(e.scenario); return i < 0 ? references.length : i; }
}
function renderCard(card) {
  const article = el("article", { "data-surface": card.surface || "" });
  article.style.scrollMarginTop = "85px";
  const historical = ["removed", "pending"].includes(card.change);
  article.append(el("div", { class: "card-head" }, el("h3", {}, card.title), pill(historical ? "unverified" : card.status)));
  const changedLabel = { removed: "Removed", pending: "Awaiting update", changed: "Changed since your review", new: "New" }[card.change];
  article.append(el("div", { class: "card-meta fine" }, [card.role, card.surface, card.label,
    card.round > review.reviewedRound ? changedLabel : undefined].filter(Boolean).map(value => el("span", {}, value))));
  if (card.trigger) article.append(p("When " + card.trigger));
  if (card.before || card.after) article.append(el("div", { class: "two" },
    el("div", {}, el("h4", {}, "Before"), p(card.before)),
    el("div", {}, el("h4", {}, "After"), p(card.after))));
  for (const claim of arr(card.claims)) article.append(el("p", {}, pill(historical ? "unverified" : claim.status), " ", claim.text));
  const fields = [
    ["Case", card.case], ["Chosen", card.choice], ["Alternatives", arr(card.alternatives).join("; ")],
    ["Reason", card.reason], ["Stored", card.stored], ["Migration", card.migration], ["Existing records", card.existing], ["Deletion and undo", card.deletion]
  ].filter(([, value]) => value);
  if (fields.length) article.append(el("dl", { class: "facts" }, fields.flatMap(([label, value]) => [el("dt", {}, label), el("dd", {}, value)])));
  if (card.schema) article.append(el("details", { class: "details" }, el("summary", {}, "Show SQL or schema"), el("pre", {}, card.schema)));
  if (arr(card.sources).length) article.append(el("details", { class: "details" },
    el("summary", {}, "Show source files"), el("pre", {}, card.sources.join("\n"))));
  if (!historical) for (const e of evidenceFor(card)) article.append(renderEvidence(e, card));
  if (!staticReview) article.append(renderFeedback(card, historical));
  return article;
}
function renderEvidence(e, card) {
  const box = el("div", { class: "evidence" }, el("div", { class: "card-head" }, el("h4", {}, e.title), pill(e.flaky ? "flaky" : e.status)));
  if (e.problem) box.append(p(e.problem, "muted"));
  if (e.text) box.append(el("div", { class: "two" },
    ...[["Before", e.text.before], ["After", e.text.after]].map(([label, value]) =>
      el("div", {}, el("h4", {}, label + " · " + e.text.label), el("pre", {}, value)))));
  const shots = arr(e.shots);
  if (shots.length > 1) {
    const views = [el("div")];
    box.append(el("div", { class: "flow-strip", "aria-label": "Flow steps" }, shots.map((shot, i) => btn([
      shot.after && el("img", { src: shot.after, loading: "lazy", alt: "" }), shot.title || "Step " + (i + 1)
    ], () => views[0].replaceChildren(renderShot(shot, card))))), views[0]);
    views[0].append(renderShot(shots[0], card));
  } else if (shots.length === 1) box.append(renderShot(shots[0], card));
  return box;
}
function image(path, alt) { return path ? el("img", { src: path, loading: "lazy", alt }) : undefined; }
function renderShot(shot, card) {
  const content = el("div");
  const compare = el("fieldset", { class: "compare" }, el("legend", {}, shot.title || "Screenshot"));
  const controls = el("div", { class: "button-row" });
  const options = [["pair", "Side by side"], ["slider", "Slider"], ["diff", "Changed pixels"]];
  function show(mode) {
    for (const button of controls.querySelectorAll("[data-mode]"))
      button.setAttribute("aria-pressed", String(button.dataset.mode === mode));
    if (mode === "pair") {
      content.replaceChildren(el("div", { class: "frames" }, [["Before", shot.before], ["After", shot.after]].map(([label, path]) =>
        el("figure", {}, el("figcaption", {}, label), el("div", { class: "image-layer" }, image(path, label)),
          !path && p("Unavailable", "muted"),
          path && card && !staticReview && btn("Mark an area", () => openFeedback(card, "question", path))))));
    } else if (mode === "slider") {
      const base = image(shot.before, "Before"), head = image(shot.after, "After");
      const slider = el("input", { type: "range", min: 0, max: 100, value: 50, class: "slider", "aria-label": "Amount of before image shown" });
      const clip = () => { head.style.clipPath = "inset(0 0 0 " + slider.value + "%)"; };
      slider.addEventListener("input", clip); clip();
      content.replaceChildren(el("div", { class: "image-layer" }, base, head), slider);
    } else {
      content.replaceChildren(el("div", { class: "image-layer" }, image(shot.highlight, "Changed pixels highlighted")),
        p(shot.changedPixels.toLocaleString() + " changed pixels", "fine"));
    }
  }
  for (const [mode, label] of options) {
    if (mode === "slider" && (!shot.before || !shot.after) || mode === "diff" && !shot.highlight) continue;
    controls.append(btn(label, () => show(mode), { "data-mode": mode, "aria-pressed": "false" }));
  }
  compare.append(controls, content);
  show("pair");
  return compare;
}
function renderFeedback(card, historical) {
  const rows = arr(review.feedback).filter(f => f.card === card.id);
  const root = el("div", { class: "feedback" });
  if (!historical) root.append(el("div", { class: "button-row" },
    Object.entries(actions).map(([action, label]) => btn(label, () => openFeedback(card, action)))));
  for (const f of rows) {
    const old = f.revision !== card.revision || (f.image && !evidenceFor(card).some(e => arr(e.shots).some(s => s.before === f.image || s.after === f.image)));
    root.append(el("p", {}, el("strong", {}, actions[f.action]), old && " · Earlier evidence",
      f.image && !old && " · Screenshot", f.text && " · " + f.text,
      f.image && f.box && btn("View marked area", () => showAnnotation(f))));
  }
  return root;
}
function annotation(path, existing) {
  const mark = el("span", { class: "box", hidden: true });
  const layer = el("div", { class: "image-layer" }, image(path, "Screenshot with annotation area"), mark);
  function paint(box) {
    mark.hidden = !box;
    if (box) Object.assign(mark.style, { left: box.x * 100 + "%", top: box.y * 100 + "%",
      width: box.width * 100 + "%", height: box.height * 100 + "%" });
  }
  paint(existing);
  return { layer, paint };
}
function showAnnotation(feedback) {
  const dialog = $("dialog");
  dialog.replaceChildren(el("h2", {}, "Marked screenshot"), annotation(feedback.image, feedback.box).layer,
    p(feedback.text || actions[feedback.action]), btn("Close", () => dialog.close()));
  dialog.showModal();
}
function openFeedback(card, action, path) {
  const dialog = $("dialog");
  const form = el("form");
  const select = el("select", { "aria-label": "Feedback action" },
    Object.entries(actions).map(([value, name]) => el("option", { value }, name)));
  select.value = action;
  const text = el("textarea", { maxlength: 8000, "aria-label": "Feedback", placeholder: "Add your feedback" });
  form.append(el("h2", {}, card.title), select);
  let region;
  if (path) {
    const { layer, paint } = annotation(path);
    let start;
    const point = event => {
      const box = layer.getBoundingClientRect();
      return { x: Math.min(1, Math.max(0, (event.clientX - box.left) / box.width)),
        y: Math.min(1, Math.max(0, (event.clientY - box.top) / box.height)) };
    };
    layer.addEventListener("pointerdown", event => { layer.setPointerCapture(event.pointerId); start = point(event); });
    layer.addEventListener("pointermove", event => {
      if (!start) return;
      const end = point(event);
      region = { x: Math.min(start.x, end.x), y: Math.min(start.y, end.y), width: Math.abs(start.x - end.x), height: Math.abs(start.y - end.y) };
      paint(region);
    });
    layer.addEventListener("pointerup", () => { start = undefined; });
    layer.addEventListener("pointercancel", () => { start = undefined; });
    form.append(p("Drag a box around the area you mean.", "fine"), layer);
  }
  form.append(text, el("div", { class: "button-row" },
    el("button", { type: "submit", class: "primary" }, "Save feedback"), btn("Cancel", () => dialog.close())));
  form.addEventListener("submit", async event => {
    event.preventDefault();
    try {
      await post("feedback", { card: card.id, revision: card.revision, action: select.value, text: text.value,
        image: path, box: region?.width && region?.height ? region : undefined });
      dialog.close(); await refresh(); toast("Feedback saved");
    } catch (error) { toast(error.message); }
  });
  dialog.replaceChildren(form);
  dialog.showModal();
}
function renderPlan(plan) {
  planState = plan;
  const target = $("plan");
  target.hidden = !plan.id || plan.approved;
  if (target.hidden) return;
  target.replaceChildren(el("h2", {}, "Approve capture"),
    p("Capture runs the two revisions in test environments. Confirm the plan before the agent captures evidence."),
    el("dl", { class: "facts" }, Object.entries(plan.details || {}).flatMap(([key, value]) =>
      [el("dt", {}, key), el("dd", {}, value)])),
    btn("Approve this plan", async () => {
      try { await post("approve", { id: plan.id }); await refresh(); toast("Capture approved"); }
      catch (error) { toast(error.message); }
    }, { class: "primary" }));
}
if (staticReview) setReview(window.VIRE_REVIEW);
else {
  let refreshing = false;
  const update = async () => {
    if (refreshing) return;
    refreshing = true;
    try { await refresh(); }
    catch (error) { if (!review) $("loading").textContent = error.message; }
    finally { refreshing = false; }
  };
  update();
  setInterval(update, 1250);
}
