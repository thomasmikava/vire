"use strict";

// Summary introduces the review. The sidebar is the only item index.
// All decisions and replies stay on their original item and revision.
const watchLabels = new Map([
  ["access", "Access"], ["existing", "Existing data"], ["removed", "No longer available"],
  ["side-effect", "Side effect"], ["choice", "Product choice"], ["uncertain", "Still uncertain"]
]);
const activeItem = card => card.change !== "removed" && card.change !== "pending";
const needsDecision = card => card.kind === "finding" || card.kind === "decision";
const reviewThread = () => ({ id: "@review", revision: review.round, kind: "summary" });
const statusText = status => ({ verified: "Seen in a test", inferred: "Inferred from code", unverified: "Unverified" })[status] || "Unverified";
function cardStatusText(card) {
  // A control or a supporting fact does not establish the main outcome.
  if (card.status !== "verified") return statusText(card.status);
  const statuses = new Set([card.status, ...arr(card.claims).map(c => c.status)]);
  if (statuses.size === 1) return statusText(card.status);
  return statuses.has("verified") ? "Partly tested" : "Some details unverified";
}

function briefRow(card, label, description, tone = "", key = "brief") {
  return btn([
    el("span", { class: "brief-label" }, label),
    el("span", { class: "brief-copy" }, el("strong", {}, card.title),
      description && description !== card.title && el("span", {}, description)),
    icon("right", 16)
  ], () => go(card.id), { class: "brief-row " + tone, "data-focus": key + ":" + card.id });
}

const recheckFor = card => arr(review.overview?.rechecks).find(r => r.card === card.id);

function renderRoundChanges() {
  if (!review.reviewedRound || review.round <= review.reviewedRound || staticReview) return null;
  const updated = cards().filter(c => c.round > review.reviewedRound);
  const removed = updated.filter(c => c.change === "removed");
  const fresh = updated.filter(c => c.change === "new").length;
  const changed = updated.filter(c => c.change === "changed").length;
  const waiting = updated.filter(c => c.change === "pending").length;
  const counts = [fresh && fresh + " new", changed && changed + " changed", removed.length && removed.length + " removed",
    waiting && waiting + " awaiting an update"].filter(Boolean);
  return el("section", { class: "round-changes" },
    el("strong", {}, "Since your review"), el("span", {}, counts.join(" · ") || "No new review items"),
    removed.length && el("div", { class: "brief-list" }, removed.map(c => {
      const check = recheckFor(c);
      const previous = "Previously reported · " + c.title;
      if (check) return briefRow({ ...c, title: check.text }, statusText(check.status), previous, "", "removed");
      return briefRow({ ...c, title: previous }, "Removed", needsDecision(c) ?
        "No longer listed. A fix hasn’t been confirmed." : "", "", "removed");
    })));
}

function reviewScope(list) {
  if (!list.length) return null;
  const open = list.filter(c => needsDecision(c) && !reviewDecision(c));
  const risks = open.filter(c => c.kind === "finding").length;
  const choices = open.length - risks;
  const reviewed = list.filter(reviewedItem).length;
  const finished = !staticReview && review.reviewedRound === review.round;
  const count = (n, word) => n + " " + word + (n === 1 ? "" : "s");
  const labels = [count(list.length, "item")];
  if (finished) labels.push("Round finished");
  else if (open.length) {
    const calls = [risks && count(risks, "risk"), choices && count(choices, "product choice")].filter(Boolean);
    const subject = calls.join(" and ");
    labels.push(staticReview ? "Includes " + subject : subject + (open.length === 1 ? " needs" : " need") + " a decision");
  } else if (!staticReview) {
    labels.push(list.some(needsDecision) ? "All decisions made" : "No decisions needed");
  }
  const next = list.find(c => !reviewedItem(c));
  const start = next && !finished ? btn([staticReview ? "Explore review" : reviewed ? "Continue review" : "Start review", icon("arrow", 17)],
    () => go(next.id), { class: "btn yellow big", "data-focus": "quick-start" }) : null;
  const finish = !staticReview && !finished && !open.length && !next;
  return [
    el("p", { class: "summary-scope" }, labels.join("   ·   ")),
    !finished && open.length > 0 && el("ul", { class: "compact-calls", "aria-label": "Open review questions" },
      open.slice(0, 2).map(c => el("li", {}, c.title)),
      open.length > 2 && el("li", {}, (open.length - 2) + " more in Items")),
    el("div", { class: "summary-actions" }, start,
      finish && btn("Finish round", finishRound, { class: "btn yellow big", "data-focus": "finish" }),
      finished && btn(["Revisit review", icon("arrow", 16)], () => go(list[0].id), { class: "btn", "data-focus": "revisit" }),
      !staticReview && btn([icon("message", 16), "Ask about this review"], startQuestion,
        { class: "btn plain", "data-focus": "ask-review" }))
  ];
}

function renderRequests(list) {
  if (staticReview) return null;
  const requested = list.filter(c => ["request-fix", "change"].includes(reviewDecision(c)?.kind));
  if (!requested.length) return null;
  return el("section", { class: "brief-section" }, el("h2", {}, "Changes requested"),
    el("div", { class: "brief-list" }, requested.map(c =>
      briefRow(c, WORD[reviewDecision(c).kind], reviewDecision(c).f.text, "", "request"))));
}

function reviewGaps() {
  const checks = arr(review.checks);
  const main = orderedReviewCards(cards().filter(activeItem)).map(c => checks.find(q => q.card === c.id)).find(Boolean);
  return [...new Set([main?.gap, ...arr(review.overview?.gaps), ...checks.map(q => q.gap)].filter(Boolean))];
}

function summaryEvidence() {
  const gaps = reviewGaps();
  const verified = [...new Set(arr(review.overview?.verified).filter(Boolean))];
  const notice = captureStatusNotice(true);
  const button = evidenceButton();
  if (!notice && !button && !gaps.length && !verified.length) return null;
  const completed = notice?.dataset.tone === "complete";
  const lines = items => reading.detailed && items.length > 1
    ? el("ul", {}, items.map(text => el("li", {}, text))) : items[0];
  return el("section", { class: "summary-evidence", "aria-label": "Evidence" },
    el("div", { class: "summary-check" },
      verified.length || gaps.length ? el("dl", { class: "item-pair proof-summary" },
        verified.length && el("div", {}, el("dt", {}, "Tested"), el("dd", {}, lines(verified))),
        gaps.length && el("div", {}, el("dt", {}, "Test limits"), el("dd", {}, lines(gaps))))
        : completed ? notice : !notice && el("h2", {}, "Verification"),
      button),
    !completed && notice);
}

// Diagrams are optional. Render only the selected path, including old deep links.
function renderPathPicker(list) {
  const selected = list.find(j => j.id === S.journey);
  if (!selected) Object.assign(S, { journey: null, step: null, full: false });
  const paths = list.filter(j => j === selected || j.steps.length > 1 &&
    (!j.map || j.steps.some(s => s.new || s.cards.length)));
  if (!paths.length) return null;
  return el("section", { class: "brief-section path-picker" },
    el("h2", {}, "Explore a flow"), el("div", { class: "path-options" }, paths.map(j => {
      const linked = [...j.steps.flatMap(s => arr(s.cards)), ...arr(j.effects).map(effect => effect.card)];
      const risks = new Set(linked.filter(id => {
        const card = cardById(id);
        return card && needsDecision(card) && activeItem(card) && !reviewDecision(card);
      }));
      return btn([icon("flow", 15), j.title, risks.size && el("span", { class: "path-count" }, String(risks.size), " ", icon("flag", 13))], () => {
        if (selected !== j) return selectFlow(j.id);
        Object.assign(S, { journey: null, step: null, full: false });
        render("pushState");
      }, { class: "btn", "aria-expanded": String(selected === j), "data-focus": "path:" + j.id });
    })), selected && renderFlows([selected]));
}

function renderSummary() {
  const ticket = review.ticket || {}, commits = review.commits || {};
  const preparing = agentState.reviewer === "queued" || agentState.reviewer === "preparing";
  const thread = reviewThread();
  const questions = feedbackFor(thread);
  const pending = arr(review.feedback).filter(f => isWebFollowUp(f) && !f.answer).length;
  const list = readingList();
  const intro = el("header", { class: "intro review-intro" },
    el("div", { class: "intro-labels" }, el("span", { class: "kicker" }, "Summary · Round " + review.round),
      !staticReview && questions.length && btn([icon("message", 15), "Questions (" + questions.length + ")"], () => {
        $("conversation")?.scrollIntoView({ block: "start" });
        $("conversation-title")?.focus({ preventScroll: true });
      }, { class: "btn plain", "data-focus": "review-questions" })),
    el("h1", {}, review.headline || (review.summary || list.length ? "What changed" : "Preparing the review")),
    review.summary ? el("p", { class: "brief-lead" }, review.summary.trim()) :
      !list.length && !isUpdateRound() && el("p", { class: "lead" }, "The review will appear here as the agent works."),
    reviewScope(list),
    !list.length && !staticReview && review.round > 0 && btn([icon("message", 16), "Ask about this review"], startQuestion,
      { class: "btn plain", "data-focus": "ask-review" }));
  return el("div", { class: "stack briefing" }, intro,
    renderRoundChanges(), renderRequests(list),
    !staticReview && preparing && el("p", { class: "note" }, icon("clock", 16), "Review in progress"),
    !staticReview && !S.compose && (pending || agentState.reviewer === "failed") && agentConnectionPrompt({ pending }),
    summaryEvidence(),
    !staticReview && renderConversation(thread),
    renderPathPicker(journeys()),
    el("footer", { class: "meta" }, ticket.found && "Ticket · " + (ticket.title || ticket.reference),
      commits.mergeBase && el("span", { class: "mono", title: commits.mergeBase + " → " + commits.head },
        commits.mergeBase.slice(0, 7) + " → " + (commits.head || "").slice(0, 7))));
}
