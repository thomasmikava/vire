"use strict";

let codeDiscussion = { local: [], drafts: [] };
let codeDiscussionTag, codeDiscussionLoad, codeJump, codeCommentsDialog, codeDraftDialog, codeDraftNavigation;
const codeThreadChange = "code-threads-changed";
const codeCheckWindow = 2 * 60 * 1000;
const codeHosts = { github: "GitHub", gitlab: "GitLab", bitbucket: "Bitbucket" };

let codeWritingBuffer, codeCreationIDs, codeDraftEdits;
const codeWritingKey = () => "vire-code-writing:" + reviewPagePath;
const codeCreationKey = () => "vire-code-creation:" + reviewPagePath;
const codeDraftEditKey = () => "vire-draft-edit:" + reviewPagePath;

function readCodeSessionMap(key) {
  try { return new Map(JSON.parse(sessionStorage.getItem(key) || "[]")); }
  catch { return new Map(); }
}

function saveCodeSessionMap(key, entries) {
  try {
    if (entries.size) sessionStorage.setItem(key, JSON.stringify([...entries]));
    else sessionStorage.removeItem(key);
  } catch {
    // Keep the state available on this page when browser storage is disabled.
  }
}

function codeWriting() {
  return codeWritingBuffer ??= readCodeSessionMap(codeWritingKey());
}

function codeWritingSlot(selection, thread = "") {
  const { path, base, head, side, start, end, target } = selection;
  if (thread && target) return JSON.stringify(["pr-reply", target, thread]);
  return JSON.stringify([path, base, head, side, start, end, target, thread]);
}

function saveCodeWriting(slot, selection, thread, body, mode) {
  const drafts = codeWriting();
  const previous = drafts.get(slot);
  drafts.delete(slot);
  if (body.trim()) drafts.set(slot, { selection, thread, body, mode: mode || previous?.mode });
  saveCodeSessionMap(codeWritingKey(), drafts);
}

function rememberDraftEdit(edit, finished = false) {
  codeDraftEdits ??= readCodeSessionMap(codeDraftEditKey());
  if (finished || edit.body === edit.original) codeDraftEdits.delete(edit.id);
  else codeDraftEdits.set(edit.id, { id: edit.id, body: edit.body, original: edit.original });
  saveCodeSessionMap(codeDraftEditKey(), codeDraftEdits);
}

function codeCommentEntry(pane) {
  return btn([icon("other", 14), "Add line comment"], () => {
    const first = pane.querySelector('.diff-cell:is(.mark-add, .mark-del) [data-code-side]') || pane.querySelector("[data-code-side]");
    if (!first) return;
    pane.classList.add("code-choosing-line");
    first.focus({ preventScroll: true });
    scrollToDiffLine(pane, first.closest(".diff-line"), 36);
    pane.dispatchEvent(new Event("code-line-help"));
  }, { class: "btn code-comment-entry" });
}

function activeCodeAgent() {
  return agentState.listening || agentState.answering || agentState.wake && agentState.wake !== "failed";
}

async function refreshCodeThreads() {
  if (staticReview || reviewsHome) return;
  if (codeDiscussionLoad) return codeDiscussionLoad;
  codeDiscussionLoad = (async () => {
    const response = await fetch(reviewResource("code-threads"), {
      headers: codeDiscussionTag ? { "If-None-Match": codeDiscussionTag } : {}
    });
    if (response.status === 304) return;
    if (!response.ok) throw new Error("Vire could not load code comments.");
    const next = await response.json();
    codeDiscussionTag = response.headers.get("ETag");
    if (JSON.stringify(next) === JSON.stringify(codeDiscussion)) return;
    codeDiscussion = next;
    for (const node of document.querySelectorAll("[data-code-discussion]")) node.dispatchEvent(new Event(codeThreadChange));
  })();
  try { await codeDiscussionLoad; }
  finally { codeDiscussionLoad = null; }
}

function codeHex(bytes) {
  return Array.from(bytes, byte => byte.toString(16).padStart(2, "0")).join("");
}

async function changeCodeThreads(action, body = {}) {
  const creation = ["draft", "local", "question"].includes(action);
  let key, creationId;
  if (creation) {
    const data = new TextEncoder().encode(JSON.stringify([action, body.body?.trim(), body.thread, body.selection]));
    key = codeHex(new Uint8Array(await crypto.subtle.digest("SHA-256", data)));
    codeCreationIDs ??= readCodeSessionMap(codeCreationKey());
    creationId = codeCreationIDs.get(key);
    if (!creationId) {
      creationId = codeHex(crypto.getRandomValues(new Uint8Array(18)));
      codeCreationIDs.set(key, creationId);
      saveCodeSessionMap(codeCreationKey(), codeCreationIDs);
    }
  }
  await post("code-threads", { action, ...body, creationId });
  if (creation) {
    codeCreationIDs.delete(key);
    saveCodeSessionMap(codeCreationKey(), codeCreationIDs);
  }
  // An older poll may have started before this write. A read failure
  // after a confirmed write must not send the user back to Save.
  if (codeDiscussionLoad) await codeDiscussionLoad.catch(() => {});
  try {
    await refreshCodeThreads();
  } catch {
    toast(creation ? "Saved. The list will update when Vire reconnects." : "Action saved. The list will update when Vire reconnects.");
  }
}

function codeDiscussionTools() {
  if (staticReview) return null;
  const tools = el("div", { class: "code-discussion-tools", "data-code-discussion": "" });
  function paint() {
    const drafts = codeDiscussion.drafts.length;
    const open = codeThreads().filter(([thread]) => !thread.resolved).length;
    fill(tools,
      codeDiscussion.updated && btn(codeDiscussion.prUpdated ? "Review new changes" : "Compare with PR", () => openLatestPR(), { class: "btn code-pr-updated" }),
      btn([icon("message", 15), open ? "Comments (" + open + ")" : "Comments"],
        event => openCodeComments(event.currentTarget), { "aria-haspopup": "dialog", "data-focus": "code:comments" }),
      drafts > 0 && btn("Review " + drafts + (drafts === 1 ? " draft" : " drafts"), event => openCodeDrafts(event.currentTarget),
        { class: "btn code-drafts-button", "aria-haspopup": "dialog", "data-focus": "code:review-drafts" }));
  }
  tools.addEventListener(codeThreadChange, paint);
  paint();
  refreshCodeThreads().catch(() => {});
  return tools;
}

function safeCodeLink(value) {
  try {
    const url = new URL(value);
    return url.protocol === "https:" && !url.username && !url.password ? url.href : null;
  } catch { return null; }
}

function codeLineLabel(anchor) {
  if (!anchor?.start) return "Earlier version";
  return (anchor.side === "before" ? "Before" : "After") + " · " +
    (anchor.start === anchor.end ? "line " + anchor.start : "lines " + anchor.start + "–" + anchor.end);
}

function codeDialog(title, trigger, extraClass, modal = true) {
  const dialog = el("dialog", { class: "code-discussion-dialog " + (extraClass || ""), "aria-label": title });
  const body = el("div", { class: "code-discussion-body" });
  dialog.append(el("header", { class: "dialog-header" }, el("h2", {}, title), closeDialogButton(dialog)), body);
  dialog.addEventListener("close", () => {
    dialog.remove();
    if (dialog.returnValue !== "navigate") restoreDialogFocus(trigger);
  }, { once: true });
  document.body.append(dialog);
  if (modal) {
    dismissOnBackdrop(dialog);
    dialog.showModal();
  } else {
    dialog.show();
    dialog.addEventListener("keydown", event => {
      if (event.key === "Escape" && !event.defaultPrevented) {
        event.preventDefault();
        dialog.close();
      }
    });
  }
  return { dialog, body };
}

function codeDraftEditor(draft) {
  codeDraftEdits ??= readCodeSessionMap(codeDraftEditKey());
  const edit = codeDraftEdits.get(draft.id) || { id: draft.id, original: draft.body, body: draft.body };
  const { dialog, body } = codeDialog("Edit draft", document.activeElement);
  const input = el("textarea", { class: "code-thread-text", "aria-label": "Draft comment", rows: 5,
    oninput: event => { edit.body = event.target.value; rememberDraftEdit(edit); } }, edit.body);
  const error = el("p", { class: "problem-text", role: "alert", hidden: true });
  const save = btn("Save draft", async () => {
    save.disabled = true;
    try {
      await changeCodeThreads("edit", { id: draft.id, body: edit.body, expectedBody: edit.original });
      rememberDraftEdit(edit, true);
      dialog.close();
    } catch (failure) {
      error.textContent = failure.message; error.hidden = false; save.disabled = false;
    }
  }, { class: "btn yellow" });
  fill(body, input, error, el("div", { class: "review-dialog-actions" },
    btn("Cancel edit", () => { rememberDraftEdit(edit, true); dialog.close(); }), save));
  input.focus();
}

function codeDestinationName(remote) {
  return remote.target.repository.split("/").slice(1).join("/") + " #" + remote.target.url.split("/").at(-1);
}

function recentCodeCheck() {
  const age = Date.now() - Date.parse(codeDiscussion.checkedAt);
  return age >= 0 && age < codeCheckWindow;
}

function codeCheckedLabel(checkedAt) {
  if (!checkedAt) return "PR check needed";
  const minutes = Math.max(0, Math.floor((Date.now() - Date.parse(checkedAt)) / 60000));
  return minutes === 0 ? "PR checked just now" : "PR checked " + reviewAge(checkedAt);
}

function codeAnchorPreview(anchor) {
  if (!arr(anchor?.lines).length) return null;
  return el("pre", { class: "code-anchor-preview", "aria-label": "Selected code",
    tabindex: anchor.lines.length > 4 ? "0" : null }, el("code", {}, anchor.lines.map((line, i) =>
      el("span", { class: "code-anchor-line" }, el("span", { class: "code-anchor-num", "aria-hidden": "true" },
        String(anchor.start + i)), el("span", {}, line || " ")))));
}

function openCodeDrafts(trigger = document.activeElement, editDestination = false) {
  if (codeDraftDialog?.open) return;
  let inputURL = "", errorText = "", selectedAccount = "", remember = true;
  let adjust = editDestination || undefined;
  let comparison, expiryTimer;
  codeDraftEdits ??= readCodeSessionMap(codeDraftEditKey());
  let editor = [...codeDraftEdits.values()].at(-1);
  const toggling = new Map();
  const title = () => editDestination && !codeDiscussion.drafts.length ? "Link PR" : "Review PR drafts";
  const { dialog, body } = codeDialog(title(), trigger, "code-draft-dialog");
  codeDraftDialog = dialog;
  codeDraftNavigation = options => {
    const scroll = dialog.scrollTop;
    comparison?.stop();
    dialog.classList.add("code-latest-dialog");
    comparison = showLatestPR(dialog, body, options, () => {
      comparison?.stop();
      comparison = null;
      dialog.classList.remove("code-latest-dialog");
      draw();
      dialog.scrollTop = scroll;
      body.querySelector(".code-pr-updated, .code-draft-line button, button")?.focus({ preventScroll: true });
    });
    dialog.scrollTop = 0;
  };
  dialog.setAttribute("data-code-discussion", "");
  dialog.addEventListener(codeThreadChange, draw);
  dialog.addEventListener("close", () => {
    clearTimeout(expiryTimer);
    comparison?.stop();
    if (codeDraftDialog === dialog) codeDraftNavigation = null;
  }, { once: true });
  async function act(action, data = {}) {
    errorText = "";
    try {
      await changeCodeThreads(action, data);
      return true;
    } catch (error) {
      errorText = error.message;
      return false;
    } finally {
      draw();
    }
  }
  async function include(id, included) {
    if (toggling.has(id)) return;
    toggling.set(id, included);
    draw(id);
    try {
      await act("include", { id, included });
    } finally {
      toggling.delete(id);
      draw(id);
    }
  }
  function openEditor(draft) {
    if (editor?.id === draft.id) return;
    if (editor && editor.body !== editor.original) {
      const current = body.querySelector(".code-draft-edit textarea");
      current?.focus();
      toast("Save or cancel the current draft edit first.");
      return;
    }
    editor = codeDraftEdits.get(draft.id) || { id: draft.id, body: draft.body, original: draft.body };
    draw("edit:" + draft.id);
  }
  async function saveEditor() {
    if (!editor || editor.saving || !editor.body.trim()) return;
    const current = codeDiscussion.drafts.find(draft => draft.id === editor.id);
    if (!current || current.body !== editor.original) {
      errorText = "This draft changed while you were editing. Copy your text or cancel the edit.";
      draw("edit:" + editor.id);
      return;
    }
    const edit = editor;
    edit.saving = true;
    if (await act("edit", { id: edit.id, body: edit.body, expectedBody: edit.original })) {
      rememberDraftEdit(edit, true);
      editor = null;
    } else edit.saving = false;
    draw((editor ? "edit:" : "") + edit.id);
  }
  function draw(focusDraft) {
    if (!dialog.open || comparison) return;
    clearTimeout(expiryTimer);
    const active = body.contains(document.activeElement) && document.activeElement;
    const editingURL = active && active.matches('input[type="url"]');
    const editCaret = active && active.matches(".code-draft-edit textarea") ? [active.selectionStart, active.selectionEnd] : null;
    const unfinishedOpen = body.querySelector(".code-unfinished")?.open;
    const { remote, drafts, busy, targets, accounts, preview, notice, checkedAt } = codeDiscussion;
    const editingDraft = editor && drafts.some(draft => draft.id === editor.id);
    const anchored = drafts.filter(d => d.remote && !d.sending);
    const selected = anchored.filter(d => !d.excluded);
    const held = drafts.filter(d => d.excluded).length;
    const needsAttention = remote ? drafts.filter(d => !d.excluded && !d.sending && !d.remote).length : 0;
    const fresh = recentCodeCheck();
    if (fresh) expiryTimer = setTimeout(draw, Math.min(60000, Date.parse(checkedAt) + codeCheckWindow - Date.now() + 50));
    const provider = codeHosts[remote?.target.provider];
    const canSend = preview && selected.length > 0 && selected.length <= 100 && activeCodeAgent() && !busy && !toggling.size && !editingDraft && fresh;
    const separate = remote && (remote.method === "individual" || selected.some(d => d.thread));
    const choice = adjust ?? (!preview && Boolean(notice || arr(targets).length || arr(accounts).length));
    const currentURL = () => inputURL.trim() || remote?.target.url || (targets?.length === 1 ? targets[0].url : "");
    const url = el("input", { type: "url", name: "target", "aria-label": "Pull or merge request URL",
      placeholder: "Paste a pull or merge request URL", value: inputURL,
      oninput: event => { inputURL = event.target.value; const submit = event.target.form?.querySelector("button[type=submit]"); if (submit) submit.textContent = currentURL() ? "Check PR" : "Find PR"; } });
    const preferredURL = currentURL();
    const accountHost = safeCodeLink(preferredURL) && new URL(preferredURL).host;
    const accountsList = accountHost === codeDiscussion.accountHost ? arr(accounts) : [];
    const accountChoice = accountsList.length > 0 && el("div", { class: "code-account-choice" },
      el("label", {}, "Posting account", el("select", { "aria-label": "Posting account",
        onchange: event => { selectedAccount = event.target.value; } },
        el("option", { value: "" }, "Choose an account"),
        accountsList.map((a, i) => el("option", { value: String(i), selected: String(i) === selectedAccount }, a.label)))),
      el("label", {}, el("input", { type: "checkbox", checked: remember, onchange: e => { remember = e.target.checked; } }), "Remember for this repository"));
    const targetOptions = arr(targets).map(t => btn(t.repository + " #" + t.url.split("/").at(-1), () => {
      inputURL = t.url;
      draw();
    }, { class: "btn" }));
    const connection = !activeCodeAgent() && Boolean(busy || remote && selected.length || choice) && agentConnectionPrompt({ code: true });
    const adjustConnection = () => { adjust = !choice; draw(adjust ? "connection" : null); };
    const destination = el("div", { class: "code-pr-target" },
      remote ? el("div", { class: "code-pr-destination" },
        el("a", { href: safeCodeLink(remote.target.url), target: "_blank", rel: "noopener noreferrer" },
          provider + " · " + codeDestinationName(remote), icon("external", 13)),
        el("span", { class: "code-pr-account" }, codeCheckedLabel(checkedAt), remote.state === "open" ? "" : " · " + remote.state)) :
        el("div", { class: "code-pr-destination" }, el("strong", {}, "No PR linked")),
      remote ? reviewActions("code-pr-options", "PR options", [
        { label: "Check latest PR", symbol: "clock", run: () => { if (!busy) act("refresh"); } },
        { label: "Change PR or account", symbol: "edit", run: adjustConnection }
      ]) : btn(choice ? "Hide setup" : "Link PR", adjustConnection, { class: "btn", disabled: Boolean(busy) }));
    const form = choice && el("form", { class: "code-pr-connect", onsubmit: event => {
      event.preventDefault();
      const url = currentURL();
      const sameHost = safeCodeLink(url) && new URL(url).host === accountHost;
      const account = !sameHost || selectedAccount === "" ? undefined : accountsList[Number(selectedAccount)];
      adjust = undefined;
      act("refresh", { url, account, remember });
    } }, targetOptions.length ? el("div", { class: "code-pr-choices" }, targetOptions) : null,
    url, accountChoice, el("div", { class: "code-thread-actions" },
      el("button", { class: "btn", type: "submit", disabled: Boolean(busy) }, currentURL() ? "Check PR" : "Find PR")));
    dialog.querySelector(".dialog-header h2").textContent = title();
    dialog.setAttribute("aria-label", title());
    fill(body, destination, connection, form,
      codeDiscussion.updated && btn(codeDiscussion.prUpdated ? "Review new changes" : "Compare with PR", () => openLatestPR(), { class: "btn code-pr-updated" }),
      errorText && el("p", { class: "problem-text", role: "alert" }, errorText),
      (busy || notice) && el("p", { class: "code-delivery-status", role: "status" },
        busy ? (activeCodeAgent() ? ({ refresh: "Checking the PR…", send: "Checking and sending selected drafts…", reconcile: "Checking delivery…" }[busy] || "Checking the thread…") : "Waiting for the agent…") : notice),
      unfinishedCodeWriting(dialog, draw, unfinishedOpen),
      [
        editor && !editingDraft && codeDiscussionTag && el("section", { class: "code-draft-row" },
          el("strong", {}, "Edit from a removed draft"), el("p", { class: "code-thread-body" }, editor.body),
          el("div", { class: "code-thread-actions" },
            btn("Copy text", () => copyCodeDraftText(editor.body), { class: "code-inline-action" }),
            btn("Discard", () => confirmCodeTextDiscard("Discard edit", editor.body, () => {
              rememberDraftEdit(editor, true); editor = null; draw();
            }), { class: "code-inline-action" }))),
        draftList(drafts, dialog, act, include, toggling, fresh, { editor, openEditor, saveEditor, cancel: () => {
          rememberDraftEdit(editor, true); editor = null; draw();
        } }),
        remote && drafts.length ? el("div", { class: "code-draft-footer" },
          el("div", { class: "code-submit-summary" },
            el("strong", { id: "code-send-identity" }, codeDestinationName(remote) + " · " + remote.account.label),
            el("span", {}, editingDraft ? "Save or cancel the edit before sending." : selected.length > 100 ? "Select up to 100 drafts" :
              [selected.length + " selected", held && held + " held back", needsAttention && (needsAttention === 1 ? "1 needs attention" : needsAttention + " need attention"),
                separate && selected.length && "Sent one at a time"].filter(Boolean).join(" · "))),
          preview && selected.length && !fresh ? btn(busy ? "Checking…" : "Check latest PR", () => act("refresh"),
            { class: "btn yellow", disabled: Boolean(busy) || !activeCodeAgent(), "aria-describedby": "code-send-identity" }) :
            btn(!selected.length ? "Send comments to PR" : "Send " + selected.length + (selected.length === 1 ? " comment to PR" : " comments to PR"),
              () => act("send", { preview, drafts: selected.map(d => d.id) }),
              { class: "btn yellow", disabled: !canSend, "aria-describedby": "code-send-identity" })) : null]);
    if ((editingURL || focusDraft === "connection") && url.isConnected) url.focus({ preventScroll: true });
    else if (editCaret || typeof focusDraft === "string" && focusDraft.startsWith("edit:")) {
      const input = body.querySelector(".code-draft-edit textarea");
      input?.focus({ preventScroll: true });
      if (editCaret && input) input.setSelectionRange(...editCaret);
    } else if (typeof focusDraft === "string") {
      body.querySelector(`[data-draft-choice="${CSS.escape(focusDraft)}"]`)?.focus({ preventScroll: true });
    }
  }
  draw();
  refreshCodeThreads().then(() => {
    if (!dialog.open) return;
    draw();
    if (codeDiscussion.preview && codeDiscussion.drafts.some(d => !d.excluded) &&
        !recentCodeCheck() && !codeDiscussion.busy && activeCodeAgent()) act("refresh");
  }).catch(error => { errorText = error.message; draw(); });
}

function unfinishedCodeWriting(dialog, update, open = false) {
  const items = [...codeWriting().values()];
  if (!items.length) return null;
  return el("details", { class: "code-outdated-threads code-unfinished", open }, el("summary", {}, "Unfinished comments (" + items.length + ")"),
    items.map(({ selection, thread, body }) => {
      const current = !thread && !selection.remote && selection.head === review.commits.head && selection.base === review.commits.mergeBase;
      const remote = codeDiscussion.remote;
      const reply = thread && selection.target && selection.target === remote?.target.url &&
        arr(remote.threads).find(t => t.id === thread && !t.resolved);
      return el("article", { class: "code-draft-row" }, el("strong", {}, selection.path),
        el("span", {}, codeLineLabel(selection)), el("p", { class: "code-thread-body" }, body),
        el("div", { class: "code-thread-actions" },
          reply ? btn("Continue reply", () => draftCodeReply(reply, selection.target, update), { class: "code-inline-action" }) :
          current ? btn("Continue writing", () => { dialog.close("navigate"); jumpToCodeAnchor(selection, true); }, { class: "code-inline-action" }) :
            btn("Copy text", () => copyCodeDraftText(body), { class: "code-inline-action" }),
          btn("Discard", () => confirmCodeTextDiscard("Discard unfinished comment", body, () => {
            saveCodeWriting(codeWritingSlot(selection, thread), selection, thread, "");
            update();
          }), { class: "code-inline-action", "aria-label": "Discard unfinished comment" })));
    }));
}

function draftList(drafts, dialog, act, include, toggling, fresh, editing) {
  if (!drafts.length) return el("p", { class: "code-drafts-empty" }, "Select a line number in the diff to draft a comment.");
  const linked = Boolean(codeDiscussion.remote);
  const attention = drafts.filter(d => linked && !d.sending && (d.uncertain || d.blocked && !d.excluded));
  const others = drafts.filter(d => !attention.includes(d));
  function files(entries) {
    return [...Map.groupBy(entries, d => (d.remote || d.position || d.anchor).path)].map(([file, entries]) => el("section", { class: "code-draft-file" },
      el("h3", {}, file), entries.map(d => draftRow(d, file, dialog, act, include, toggling, fresh, linked, editing))));
  }
  return el("div", { class: "code-draft-list" },
    attention.length ? el("section", { class: "code-draft-attention" },
      el("h3", { class: "code-queue-label" }, "Needs attention", el("span", {}, String(attention.length))), files(attention)) : null,
    files(others));
}

async function copyCodeDraftText(text) {
  try { await navigator.clipboard.writeText(text); toast("Text copied."); }
  catch { toast("Select the text to copy it.", { problem: true }); }
}

function draftRow(d, path, dialog, act, include, toggling, fresh, linked, editing) {
  const shown = d.remote || d.position || d.anchor;
  const moved = d.remote && (d.remote.path !== d.anchor.path || d.remote.start !== d.anchor.start);
  const locked = d.sending || d.uncertain;
  const canInclude = !locked && (!linked || Boolean(d.remote));
  const edit = editing.editor?.id === d.id ? editing.editor : null;
  const badge = d.sending ? "Sending…" : d.uncertain ? "Delivery unknown" : d.excluded ? "Held back" :
    linked && d.blocked ? d.blocked : moved ? "Line moved" : d.remote && !fresh ? "Needs PR check" : "";
  const actions = [
    { label: "Make private note", symbol: "notes", run: () => act("keep-local", { id: d.id }) },
    { label: "Copy text", symbol: "copy", run: () => copyCodeDraftText(d.body) },
    { label: "Discard draft", symbol: "trash", run: () => confirmCodeDiscard(d, act) }
  ];
  if (!canInclude && !locked) actions.unshift(d.excluded ?
    { label: "Include when ready", symbol: "approve", run: () => include(d.id, true) } :
    { label: "Hold back", symbol: "clock", run: () => include(d.id, false) });
  const recovery = d.uncertain ? btn("Check delivery", () => act("reconcile", { id: d.id }), { class: "btn", disabled: Boolean(codeDiscussion.busy) }) :
    d.blocked === "Needs a new line" || d.thread && ["Thread is unavailable", "Draft is for another PR"].includes(d.blocked) ?
      btn("Pick new line", () => openLatestPR(d.anchor.path, d.id), { class: "btn" }) :
    d.blocked === "Draft is for another PR" ? btn("Use this PR", () => act("retarget", { id: d.id }), { class: "btn" }) : null;
  return el("article", { class: "code-draft-row" },
    el("div", { class: "code-draft-head" },
      el("div", { class: "code-draft-line" },
        canInclude && el("input", { type: "checkbox", checked: toggling.get(d.id) ?? !d.excluded, disabled: toggling.has(d.id),
          "data-draft-choice": d.id, "aria-label": "Include " + codeLineLabel(shown) + " in send",
          onchange: event => include(d.id, event.target.checked) }),
        d.position || d.remote ? btn(codeLineLabel(shown), () => {
          if (d.position && d.position.path === shown.path && d.position.start === shown.start) {
            dialog.close("navigate");
            jumpToCodeAnchor(d.position);
          } else openLatestPR(shown.path, null, shown);
        }, { class: "code-inline-action" }) : el("span", {}, codeLineLabel(shown))),
      badge && el("span", { class: "code-thread-badge", "data-attention": Boolean(linked && d.blocked && !d.excluded || d.uncertain) }, badge),
      !locked && !edit ? el("div", { class: "code-draft-row-actions" },
        btn("Edit", () => editing.openEditor(d), { class: "code-inline-action", "aria-label": "Edit draft on " + path + ", " + codeLineLabel(shown) }),
        reviewActions("code-draft-actions-" + d.id, "More draft actions", actions)) : null),
    edit ? el("form", { class: "code-draft-edit", onsubmit: event => { event.preventDefault(); editing.saveEditor(); } },
      el("textarea", { class: "code-thread-text", rows: 3, "aria-label": "Edit draft text", disabled: Boolean(edit.saving),
        oninput: event => { edit.body = event.target.value; rememberDraftEdit(edit); } }, edit.body),
      el("div", { class: "code-thread-actions" },
        btn("Cancel", editing.cancel, { class: "btn", disabled: Boolean(edit.saving) }),
        el("button", { class: "btn yellow", type: "submit", disabled: Boolean(edit.saving) }, edit.saving ? "Saving…" : "Save draft"))) :
      el("p", { class: "code-thread-body" }, d.body),
    codeAnchorPreview(shown),
    d.problem && d.problem !== d.blocked && d.problem !== badge ? el("p", { class: "problem-text" }, d.problem) : null,
    moved ? el("span", { class: "code-draft-hint" }, "Moved from ", d.anchor.path !== shown.path ? d.anchor.path + " · " : "",
      codeLineLabel(d.anchor).split(" · ").at(-1)) : null,
    recovery);
}

function confirmCodeDiscard(draft, act) {
  confirmCodeTextDiscard("Discard draft", draft.body, () => act("discard", { id: draft.id }));
}

function confirmCodeTextDiscard(label, text, discard) {
  const { dialog, body } = codeDialog(label + "?", document.activeElement);
  fill(body, el("p", { class: "code-thread-body" }, text),
    el("div", { class: "review-dialog-actions" },
      btn("Cancel", () => dialog.close()),
      btn(label, () => { dialog.close(); discard(); }, { class: "btn danger" })));
}

function codeThreads() {
  return [...codeDiscussion.local.map(thread => [thread, false]),
    ...arr(codeDiscussion.remote?.threads).map(thread => [thread, true])];
}

function openCodeComments(trigger) {
  if (codeCommentsDialog?.open) {
    codeCommentsDialog.querySelector(".dialog-close").focus();
    return;
  }
  const modal = Boolean(itemCodeModal) || matchMedia("(max-width: 700px)").matches;
  const { dialog, body } = codeDialog("Comments", trigger, "code-comments-drawer", modal);
  codeCommentsDialog = dialog;
  let errorText = "";
  dialog.addEventListener("close", () => {
    if (codeCommentsDialog === dialog) codeCommentsDialog = null;
  }, { once: true });
  async function act(action, data = {}) {
    errorText = "";
    try { await changeCodeThreads(action, data); }
    catch (error) { errorText = error.message; }
    draw();
  }
  function draw() {
    if (!dialog.open) return;
    const resolvedOpen = body.querySelector(".code-resolved-threads")?.open;
    const unfinishedOpen = body.querySelector(".code-unfinished")?.open;
    const active = body.contains(document.activeElement) && document.activeElement.dataset.threadJump;
    fill(body, errorText && el("p", { class: "problem-text", role: "alert" }, errorText),
      codeThreadList(dialog, trigger, act, resolvedOpen, draw),
      unfinishedCodeWriting(dialog, draw, unfinishedOpen),
      !codeDiscussion.remote && btn("Link PR to see its comments", () => {
        dialog.close("navigate");
        openCodeDrafts(trigger, true);
      }, { class: "code-inline-action code-comments-link" }));
    if (active) body.querySelector(`[data-thread-jump="${CSS.escape(active)}"]`)?.focus({ preventScroll: true });
  }
  dialog.setAttribute("data-code-discussion", "");
  dialog.addEventListener(codeThreadChange, draw);
  draw();
  refreshCodeThreads().catch(error => { errorText = error.message; draw(); });
}

function codeThreadList(dialog, trigger, act, resolvedOpen, update) {
  const threads = codeThreads();
  const open = threads.filter(([thread]) => !thread.resolved);
  const resolved = threads.filter(([thread]) => thread.resolved);
  const imported = new Set(arr(codeDiscussion.remote?.threads).flatMap(thread => arr(thread.messages).map(message => message.id)));
  const sent = arr(codeDiscussion.receipts).filter(receipt => safeCodeLink(receipt.url) && !imported.has(receipt.providerId));
  function rows(entries) {
    return el("ul", { class: "code-thread-list", role: "list" }, entries.map(([thread, external]) => {
      const location = thread.position || thread.anchor;
      const message = arr(thread.messages)[0];
      const title = el("strong", { class: "code-thread-file" }, location.path);
      const place = el("span", { class: "code-thread-location" }, codeLineLabel(location));
      const preview = el("span", { class: "code-thread-snippet" }, message?.body);
      if (thread.position || external && !thread.outdated) {
        return el("li", {}, btn([title, place, preview, icon("right", 14)], () => {
          dialog.close("navigate");
          if (thread.position) jumpToCodeAnchor(thread.position);
          else openLatestPR(location.path, null, location, trigger);
        }, { class: "code-thread-jump", "data-thread-jump": (external ? "pr:" : "local:") + thread.id }));
      }
      const target = codeDiscussion.remote?.target.url;
      return el("li", {}, el("details", { class: "code-earlier-thread" },
        el("summary", { class: "code-thread-jump" }, title, el("span", { class: "code-thread-location" }, "Earlier version"), preview, icon("down", 14)),
        codeAnchorPreview(thread.anchor),
        renderCodeConversation(thread, external, act, external ? item => draftCodeReply(item, target, update) : null)));
    }));
  }
  return [
    !open.length ? el("p", { class: "code-drafts-empty" }, resolved.length ? "No open threads." : "Comments, private notes, and AI answers appear here.") : rows(open),
    resolved.length ? el("details", { class: "code-resolved-threads code-outdated-threads", open: resolvedOpen },
      el("summary", {}, "Resolved (" + resolved.length + ")"), rows(resolved)) : null,
    sent.length ? el("details", { class: "code-sent-receipts" }, el("summary", {}, "Sent comments (" + sent.length + ")"),
      sent.map((receipt, i) => el("a", { href: safeCodeLink(receipt.url), target: "_blank", rel: "noopener noreferrer" },
        "Comment " + (i + 1), icon("external", 13)))) : null
  ];
}

function openLatestPR(path, reattach, jump, trigger = document.activeElement) {
  if (!codeDiscussion.remote) return;
  const options = { path, reattach, jump };
  if (codeDraftDialog?.open && codeDraftNavigation) {
    codeDraftNavigation(options);
    return;
  }
  const { dialog, body } = codeDialog(reattach ? "Pick a new line" : "Latest PR changes", trigger, "code-latest-dialog");
  const latest = showLatestPR(dialog, body, options, null);
  dialog.addEventListener("close", latest.stop, { once: true });
}

function showLatestPR(dialog, body, { path, reattach, jump }, back, backLabel = "Back to drafts") {
  let remote, ticket = 0, selection = path, lastMark, diffRequest = {}, jumpTo = jump;
  const listeners = new AbortController();
  const panel = el("div", { class: "code-latest-content" });
  const status = el("p", { class: "code-draft-hint", role: "status" });
  const error = el("p", { class: "problem-text", role: "alert" });
  const chooser = el("div", { class: "code-pr-file-controls" });
  const title = reattach ? "Pick a new line" : "Latest PR changes";
  const heading = dialog.querySelector(".dialog-header h2");
  heading.textContent = title;
  dialog.setAttribute("aria-label", title);
  const knownViews = new Map();
  function stop() {
    listeners.abort();
    ticket++;
  }
  function returnToDrafts() {
    stop();
    back();
  }
  function fileViewed(file) {
    return codeDiscussion.prViews?.[file] ?? knownViews.get(file) ?? false;
  }
  function filesBar() {
    const files = arr(remote?.files);
    const index = files.findIndex(file => file.path === selection);
    const refocus = chooser.contains(document.activeElement) && document.activeElement.matches("select");
    const list = el("select", { "aria-label": "Changed PR file", onchange: event => navigate(event.target.value) },
      files.map(file => el("option", { value: file.path, selected: file.path === selection },
        (fileViewed(file.path) ? "✓ " : "") + file.path)));
    const remaining = files.filter(f => !fileViewed(f.path));
    const next = [...files.slice(index + 1), ...files.slice(0, Math.max(0, index))].find(f => !fileViewed(f.path));
    fill(chooser, files.length ? [
      el("label", { class: "code-latest-file" }, "File", list),
      el("div", { class: "code-pr-file-navigation" },
        el("span", { class: "code-draft-hint" }, (files.length - remaining.length) + " of " + files.length + " viewed"),
        btn(icon("left", 16), () => navigate(files[index - 1]?.path),
          { class: "btn icon", disabled: index <= 0, "aria-label": "Previous PR file" }),
        btn(icon("right", 16), () => navigate(files[index + 1]?.path),
          { class: "btn icon", disabled: index >= files.length - 1, "aria-label": "Next PR file" }),
        next ? btn("Next unviewed file", () => navigate(next.path), { class: "btn" }) : null)
    ] : el("p", { class: "code-drafts-empty" }, "The PR has no available changed files."));
    if (refocus && files.length) list.focus({ preventScroll: true });
  }
  function navigate(file) {
    if (!file || file === selection) return;
    selection = file;
    diffRequest = {};
    lastMark = codeDiscussion.prViews?.[selection];
    filesBar();
    paint();
  }
  async function markFile(input, refs) {
    input.disabled = true;
    try {
      await changeCodeThreads("view-pr-file", { selection: refs, viewed: input.checked });
    } catch (failure) {
      input.checked = !input.checked;
      error.textContent = failure.message;
    } finally {
      input.disabled = false;
    }
  }
  async function paint(keepPosition = false) {
    const number = ++ticket, selected = selection;
    error.textContent = "";
    const oldPane = panel.querySelector(".diff-pane");
    const scroll = keepPosition && oldPane?.scrollTop || 0;
    const wasViewed = keepPosition && panel.querySelector(".code-pr-viewed input") === document.activeElement;
    if (!keepPosition) fill(panel, selected && el("p", { class: "code-drafts-empty" }, "Loading diff…"));
    if (!selected || !remote) return;
    const refs = { path: selected, base: remote.base, head: remote.head, target: remote.target.url };
    try {
      const response = await fetch(reviewResource("code-pr-diff?" + new URLSearchParams(refs)));
      if (!response.ok) throw new Error((await response.text()).trim());
      const file = await response.json();
      if (ticket !== number) return;
      knownViews.set(selected, Boolean(file.fileViewed));
      filesBar();
      const { blocks } = parseCodePatch({ ...file, patch: file.patch || "" });
      markViewedDiffLines(blocks, false, arr(file.viewed));
      const newLines = arr(file.new);
      for (const block of blocks) for (const line of block.lines) {
        const side = line.mark === "+" ? "after" : line.mark === "-" ? "before" : null;
        const lineNumber = side === "before" ? line.old : line.next;
        line.newPRLine = Boolean(side && newLines.some(r => r.side === side && r.start <= lineNumber && r.end >= lineNumber));
      }
      const pane = el("div", { class: "diff-pane code-latest-pane", "data-mode": "inline" }, blocks.map(block =>
        el("section", { class: "diff-block" }, el("h3", { class: "diff-hunk" }, block.title), diffLines(block.lines, "inline", true))));
      const viewed = el("input", { type: "checkbox", checked: file.fileViewed, "aria-label": "Mark PR file viewed",
        onchange: event => markFile(event.target, refs) });
      const count = newLines.reduce((sum, r) => sum + r.end - r.start + 1, 0);
      const unviewedStatus = el("span", { class: "visually-hidden", role: "status" });
      fill(panel, el("div", { class: "code-pr-file-navigation" },
        count ? el("span", { class: "code-pr-updated code-pr-new-count" }, count + (count === 1 ? " new changed line" : " new changed lines")) : null,
        !reattach && el("label", { class: "code-pr-viewed" }, viewed, "Viewed"),
        !reattach && blocks.length ? codeCommentEntry(pane) : null,
        !file.fileViewed && blocks.some(block => block.lines.some(line => !line.viewed && (line.mark === "+" || line.mark === "-"))) &&
          btn("Next unviewed change", () => jumpToUnviewedChange(pane, unviewedStatus), { class: "btn" }),
        unviewedStatus),
        blocks.length ? pane : el("p", { class: "code-drafts-empty" }, "This file has no text diff available."));
      if (blocks.length) {
        wireCodeThreads(pane, file, diffRequest, { ...refs, remote: true, reattach, close: back ? returnToDrafts : () => dialog.close() });
        pane.scrollTop = scroll;
        if (jumpTo?.path === selected) { focusCodeAnchor(pane, jumpTo); jumpTo = null; }
      }
      if (wasViewed) viewed.focus({ preventScroll: true });
    } catch (failure) {
      if (ticket === number) { fill(panel); error.textContent = failure.message || "The latest diff is unavailable."; }
    }
  }
  function sync() {
    const next = codeDiscussion.remote;
    const revisionChanged = !remote || !next || remote.head !== next.head || remote.base !== next.base || remote.target.url !== next.target.url;
    const mark = codeDiscussion.prViews?.[selection];
    if (revisionChanged) {
      if (remote && next) status.textContent = "PR updated. This view now shows the latest comparison.";
      remote = next;
      knownViews.clear();
      const files = arr(remote?.files);
      const file = files.find(f => f.path === selection) || files.find(f => f.oldPath === selection) || files[0];
      selection = file?.path;
      diffRequest = {};
      lastMark = codeDiscussion.prViews?.[selection];
      filesBar();
      paint();
    } else if (mark !== lastMark) {
      lastMark = mark;
      paint(true);
    } else {
      filesBar();
    }
  }
  dialog.setAttribute("data-code-discussion", "");
  dialog.addEventListener(codeThreadChange, sync, { signal: listeners.signal });
  fill(body, back && btn([icon("left", 15), backLabel], returnToDrafts, { class: "code-inline-action code-back-to-drafts" }),
    reattach && el("p", { class: "code-draft-hint" }, "Choose a line or range for this draft."), status, chooser, error, panel);
  sync();
  if (back) body.querySelector(".code-back-to-drafts")?.focus({ preventScroll: true });
  return { stop };
}

function jumpToCodeAnchor(anchor, compose = false) {
  const jump = { ...anchor, compose };
  if (S.code === "all" && S.codeFile === anchor.path) {
    const pane = document.querySelector(`.code-page-body .diff-pane[data-path="${CSS.escape(anchor.path)}"][data-code-discussion]`);
    if (pane) {
      focusCodeAnchor(pane, jump);
      return;
    }
  }
  codeJump = jump;
  if (itemCodeModal) $("item-code-dialog").close();
  openCodePage("all", anchor.path);
}

function focusCodeAnchor(pane, anchor) {
  requestAnimationFrame(() => {
    const key = anchor.side === "before" ? "old" : "next";
    const line = pane.querySelector(`.diff-line[data-${key}="${anchor.end}"]`);
    if (!line) return;
    const button = line.querySelector(`[data-code-side="${anchor.side}"][data-code-line="${anchor.end}"]`);
    button?.focus({ preventScroll: true });
    scrollToDiffLine(pane, line, 36);
    if (button) pane.dispatchEvent(new CustomEvent("code-focus-anchor", { detail: anchor }));
  });
}

let codeThreadMenuID = 0;

function renderCodeConversation(thread, external, act, compose, editor, replyLabel) {
  const href = safeCodeLink(thread.url);
  const provider = codeHosts[codeDiscussion.remote?.target?.provider] || "PR";
  const [first, ...replies] = arr(thread.messages);
  const author = message => message?.author || (message?.question ? "Your question" : "You");
  const resolution = !external || codeDiscussion.preview && !codeDiscussion.busy
    ? reviewActions("code-thread-actions-" + ++codeThreadMenuID, "More thread actions", [{
        label: (thread.resolved ? "Reopen" : "Resolve") + (external ? " on " + provider : " thread"),
        symbol: thread.resolved ? "message" : "approve",
        run: () => external ? confirmCodeResolution(thread, act) : act(thread.resolved ? "reopen-local" : "resolve-local", { thread: thread.id })
      }]) : null;
  const messageBody = m => [
    el("p", { class: "code-thread-body" }, m.body),
    m.question && (m.answer ? el("div", { class: "code-ai-answer" }, el("strong", {}, "AI reply"), el("p", { class: "code-thread-body" }, m.answer))
      : el("p", { role: "status" }, activeCodeAgent() ? "Waiting for the agent…" : "Question saved · agent disconnected"))];
  return el("article", { class: "code-inline-conversation" },
    el("div", { class: "code-thread-meta" },
      el("div", { class: "code-thread-identity" }, first && el("strong", {}, author(first)),
        el("span", { class: "code-thread-badge" }, external ? provider : "Private"),
        thread.resolved && el("span", { class: "code-thread-badge" }, "Resolved"),
        thread.outdated && el("span", { class: "code-thread-badge" }, "Outdated")),
      (href || resolution) && el("div", { class: "code-thread-utilities" },
        href && el("a", { href, target: "_blank", rel: "noopener noreferrer" }, "Open thread", icon("external", 12)),
        resolution)),
    first && messageBody(first),
    replies.length && el("div", { class: "code-thread-replies" }, replies.map(m =>
      el("div", { class: "code-thread-message" }, el("strong", {}, author(m)), messageBody(m)))),
    editor || (!thread.resolved && compose && btn([icon("message", 14), replyLabel || (external ? "Draft reply" : "Reply")],
      () => compose(thread, external), { class: "btn code-thread-reply", "data-reply-thread": thread.id })));
}

function confirmCodeResolution(thread, act) {
  const { remote, preview } = codeDiscussion;
  if (!remote || !preview) return;
  const label = thread.resolved ? "Reopen thread" : "Resolve thread";
  const { dialog, body } = codeDialog(label, document.activeElement);
  fill(body, el("p", {}, codeHosts[remote.target.provider] + " · " + remote.target.repository + " · " + remote.account.label),
    el("div", { class: "review-dialog-actions" },
      btn("Cancel", () => dialog.close()),
      btn(label, () => { dialog.close(); act(thread.resolved ? "reopen" : "resolve", { thread: thread.id, preview }); },
        { class: "btn yellow" })));
}

function codeReplySelection(thread, target) {
  const { path, base, head, side, start, end } = thread.anchor;
  return { path, base, head, side, start, end, remote: true, target };
}

function draftCodeReply(thread, target, update) {
  const { dialog, body } = codeDialog("Draft reply", document.activeElement);
  const selection = codeReplySelection(thread, target);
  const slot = codeWritingSlot(selection, thread.id);
  const input = el("textarea", { class: "code-thread-text", "aria-label": "Reply", rows: 4,
    oninput: event => { saveCodeWriting(slot, selection, thread.id, event.target.value, "draft"); } }, codeWriting().get(slot)?.body || "");
  const problem = el("p", { class: "problem-text", role: "alert", hidden: true });
  const save = btn("Save draft", async () => {
    save.disabled = true;
    try {
      await changeCodeThreads("draft", { thread: thread.id, body: input.value, selection });
      saveCodeWriting(slot, selection, thread.id, "");
      dialog.close();
    } catch (error) {
      problem.textContent = error.message; problem.hidden = false; save.disabled = false;
    }
  }, { class: "btn yellow" });
  fill(body, input, problem, el("div", { class: "review-dialog-actions" }, save));
  dialog.addEventListener("close", () => update?.(), { once: true });
  input.focus();
}

function wireCodeThreads(pane, file, request, config = {}) {
  if (staticReview) return;
  const base = config.base || review.commits.mergeBase, head = config.head || review.commits.head;
  const isRemote = Boolean(config.remote);
  pane.setAttribute("data-code-discussion", "");
  let box, selected = request.threadSelection, reply = request.threadReply;
  let extending = false, errorText = "";
  const matches = a => a && a.path === file.path && a.base === base && a.head === head;
  const selectionFor = range => ({ path: file.path, base, head, remote: isRemote, target: config.target,
    side: range.side, start: range.start, end: range.end });
  const writingSelection = (range, replying) => {
    if (replying?.external) return codeReplySelection(replying.thread, replying.target);
    const selection = selectionFor(range);
    if (replying) delete selection.target;
    return selection;
  };
  const replyTarget = (id, target) => {
    if (target) {
      const remote = codeDiscussion.remote;
      const thread = remote?.target.url === target && arr(remote.threads).find(t => t.id === id);
      return thread && { thread, external: true, target };
    }
    const local = codeDiscussion.local.find(t => t.id === id);
    return local && { thread: local, external: false };
  };
  if (!selected && !config.reattach && !request.threadDismissed) {
    const unfinished = [...codeWriting().values()].reverse().find(item =>
      matches(item.selection) &&
      (item.thread ? replyTarget(item.thread, item.selection.target) : item.selection.target === config.target));
    if (unfinished) {
      selected = request.threadSelection = { ...unfinished.selection, from: unfinished.selection.start };
      reply = request.threadReply = unfinished.thread ? replyTarget(unfinished.thread, unfinished.selection.target) : null;
      request.threadComposing = true;
    }
  }
  const entries = () => [
    ...codeDiscussion.local.filter(t => matches(t.position) || isRemote && matches(t.anchor))
      .map(t => [t.position && matches(t.position) ? t.position : t.anchor, t, "local"]),
    ...arr(codeDiscussion.remote?.threads).filter(t => !t.outdated && matches(t.anchor)).map(t => [t.anchor, t, "remote"]),
    ...codeDiscussion.drafts.filter(d => matches(isRemote ? d.remote || d.anchor : d.position))
      .map(d => [isRemote ? d.remote || d.anchor : d.position, d, "draft"])
  ];
  const threadsAt = range => entries().filter(([a]) => a.side === range.side && a.end >= range.start && a.start <= range.end);
  function stamp() {
    const counts = new Map();
    for (const [anchor] of entries()) {
      const key = anchor.side + ":" + anchor.end;
      counts.set(key, (counts.get(key) || 0) + 1);
    }
    for (const button of pane.querySelectorAll("[data-code-side]")) {
      const { codeSide, codeLine, codeLabel } = button.dataset;
      const count = counts.get(codeSide + ":" + codeLine);
      button.toggleAttribute("data-has-thread", Boolean(count));
      button.setAttribute("aria-label", codeLabel + (count ? " · " + count + " saved" : ""));
      button.toggleAttribute("data-selected", selected?.side === codeSide && Number(codeLine) >= selected.start && Number(codeLine) <= selected.end);
    }
  }
  async function act(action, data = {}) {
    try {
      await changeCodeThreads(action, data);
      if (action === "resolve-local" || action === "reopen-local") {
        const target = action === "resolve-local" ? ".code-inline-resolved > summary" :
          `[data-reply-thread="${CSS.escape(data.thread)}"]`;
        box?.querySelector(target)?.focus({ preventScroll: true });
      }
      return true;
    } catch (error) {
      errorText = error.message;
      paint();
      return false;
    }
  }
  function paint(focus = false) {
    stamp();
    if (!selected) return;
    const key = selected.side === "before" ? "old" : "next";
    const line = pane.querySelector(`.diff-line[data-${key}="${selected.end}"]`);
    if (!line) { box?.remove(); box = null; return; }
    const resolvedOpen = box?.previousElementSibling === line && box.dataset.side === selected.side &&
      box.querySelector(".code-inline-resolved")?.open;
    box?.remove();
    const threads = threadsAt(selected);
    const linkedTarget = codeDiscussion.remote?.target.url;
    const replyingTo = ([, t, kind]) => reply?.thread.id === t.id && !t.resolved &&
      (reply.external ? kind === "remote" && reply.target === linkedTarget : kind === "local");
    if (reply && !threads.some(replyingTo)) {
      reply = request.threadReply = null;
      request.threadComposing = false;
    }
    const selection = writingSelection(selected, reply);
    const thread = reply?.thread.id || "";
    const slot = codeWritingSlot(selection, thread);
    const composing = request.threadComposing;
    const lineButton = line.querySelector(`[data-code-side="${selected.side}"][data-code-line="${selected.end}"]`);
    const options = reply?.external ? [
      { action: "draft", label: "PR reply", submit: "Save PR reply draft", hint: "Send it later from the draft list.", placeholder: "Write a PR reply…" }
    ] : [
      reply ?
        { action: "local", label: "Private reply", submit: "Save private reply", hint: "This stays in Vire.", placeholder: "Write a private reply…" } :
        { action: "draft", label: "PR draft", submit: "Save PR draft", hint: "Send it later from the draft list.", placeholder: "Write a PR comment…" },
      ...(!reply ? [{ action: "local", label: "Private note", submit: "Save private note", hint: "This stays in Vire.", placeholder: "Write a private note…" }] : []),
      { action: "question", label: "Ask AI", submit: "Ask AI", hint: "The agent replies here in Vire.", placeholder: "What do you want to understand?" }
    ];
    const savedWriting = codeWriting().get(slot);
    const chosen = options.find(option => option.action === (savedWriting?.mode || (request.composeSlot === slot ? request.composeMode : null))) || options[0];
    const submit = el("button", { class: "btn yellow", type: "submit", disabled: !savedWriting?.body.trim() }, chosen.submit);
    const input = el("textarea", { rows: 3, class: "code-thread-text", "aria-label": chosen.label, placeholder: chosen.placeholder,
      oninput: event => {
        saveCodeWriting(slot, selection, thread, event.target.value, chosen.action);
        submit.disabled = !event.target.value.trim();
      } }, savedWriting?.body || "");
    async function save() {
      if (!input.value.trim()) { input.focus(); return; }
      if (request.threadSaving) return;
      input.disabled = submit.disabled = request.threadSaving = true;
      const saved = await act(chosen.action, { body: input.value, selection, thread: thread || undefined });
      request.threadSaving = false;
      input.disabled = submit.disabled = false;
      if (!saved) return;
      saveCodeWriting(slot, selection, thread, "");
      request.threadComposing = false;
      reply = request.threadReply = null;
      errorText = "";
      paint();
      lineButton?.focus({ preventScroll: true });
    }
    const modes = options.length > 1 && el("div", { class: "code-composer-modes", role: "group", "aria-label": "Comment type" },
      options.map(option => btn(option.label, () => {
        if (option === chosen || request.threadSaving) return;
        request.composeSlot = slot;
        request.composeMode = option.action;
        saveCodeWriting(slot, selection, thread, input.value, option.action);
        paint(true);
      }, { class: "code-comment-tab", "aria-pressed": String(option === chosen) })));
    const form = composing && el("form", { class: "code-inline-form", onsubmit: event => { event.preventDefault(); save(); } },
      modes, input, el("div", { class: "code-composer-footer" },
        el("span", { class: "code-draft-hint" }, chosen.hint),
        el("div", { class: "code-composer-actions" }, btn(threads.length ? "Hide editor" : "Cancel", () => {
          if (request.threadSaving) return;
          if (!threads.length) {
            closeDiscussion();
            return;
          }
          const replyID = reply?.thread.id;
          request.threadComposing = false;
          reply = request.threadReply = null;
          extending = false;
          errorText = "";
          paint();
          const control = replyID && box?.querySelector(`[data-reply-thread="${CSS.escape(replyID)}"]`);
          (control || box?.querySelector("[data-compose-new]"))?.focus({ preventScroll: true });
        }, { class: "btn plain" }), submit)));
    const open = [], resolved = [];
    for (const entry of threads) {
      const [, t, kind] = entry;
      if (kind === "draft") {
        open.push(el("article", { class: "code-inline-conversation" },
          el("div", { class: "code-thread-meta" }, el("span", { class: "code-thread-badge" }, t.sending ? "Sending" : "PR draft"),
            !t.sending && !t.uncertain && btn("Edit draft", () => codeDraftEditor(t), { class: "code-inline-action" })),
          el("p", { class: "code-thread-body" }, t.body)));
        continue;
      }
      const external = kind === "remote";
      const conversation = { thread: t, external, target: external ? linkedTarget : undefined };
      const resume = codeWriting().has(codeWritingSlot(writingSelection(selected, conversation), t.id));
      (t.resolved ? resolved : open).push(renderCodeConversation(t, external, act, () => {
        if (request.threadSaving) return;
        request.threadComposing = true;
        reply = request.threadReply = conversation;
        extending = false;
        paint(true);
      }, replyingTo(entry) && form, resume ? "Continue reply" : ""));
    }

    function closeDiscussion() {
      if (request.threadSaving) return;
      request.threadSelection = selected = null;
      reply = request.threadReply = null;
      request.threadComposing = false;
      request.threadDismissed = true;
      extending = false;
      box.remove(); box = null; stamp();
      lineButton?.focus({ preventScroll: true });
    }

    const discussion = el("section", { class: "code-inline-thread", "aria-label": "Inline discussion" },
      el("div", { class: "code-thread-meta code-range-heading" }, el("strong", {}, codeLineLabel(selectionFor(selected))),
        !reply && (composing || config.reattach) && btn(extending ? "Cancel range" : "Extend range", () => {
          extending = !extending;
          paint();
          if (extending) line.querySelector(`[data-code-side="${selection.side}"]`)?.focus({ preventScroll: true });
        }, { class: "code-inline-action code-range-button" }),
        btn(icon("close", 15), closeDiscussion, { class: "btn icon plain code-discussion-close", "aria-label": "Close inline discussion" })),
      extending && el("p", { class: "code-draft-hint", role: "status" }, "Choose the other line on the " + selection.side + " side."),
      errorText && el("p", { class: "problem-text", role: "alert" }, errorText),
      config.reattach ? btn("Move draft here", async () => {
        if (await act("reattach", { id: config.reattach, selection })) config.close();
      }, { class: "btn yellow" }) : [
        open.length && el("div", { class: "code-inline-conversations" }, open),
        resolved.length > 0 && el("details", { class: "code-inline-resolved code-outdated-threads", open: resolvedOpen },
          el("summary", {}, "Resolved (" + resolved.length + ")"), el("div", { class: "code-inline-conversations" }, resolved)),
        !activeCodeAgent() && threads.some(([, t]) => !t.resolved && arr(t.messages).some(m => m.question && !m.answer)) &&
          agentConnectionPrompt({ code: true }),
        !reply && (form || btn([icon("other", 14), savedWriting ? "Continue comment" : "Add comment"], () => {
          request.threadComposing = true;
          errorText = "";
          paint(true);
        }, { class: "btn plain code-add-comment", "data-compose-new": "" }))]);
    box = el("div", { class: "code-inline-anchor", "data-side": selected.side }, discussion);
    line.after(box);
    if (focus && composing) {
      input.focus({ preventScroll: true });
      const bounds = pane.getBoundingClientRect();
      const target = form.offsetHeight + 16 <= pane.clientHeight ? form : input;
      const editorBounds = target.getBoundingClientRect();
      if (editorBounds.top < bounds.top || editorBounds.bottom > bounds.bottom) scrollToDiffLine(pane, target, 8);
    }
  }
  function select(side, from, to, extend, compose = false) {
    if (request.threadSaving) return;
    const previous = selected && selectionFor(selected);
    const openThread = reply?.thread.id || "";
    selected = request.threadSelection = { from, side, start: Math.min(from, to), end: Math.max(from, to) };
    if (extend && previous) {
      const before = codeWritingSlot(previous, openThread);
      const next = selectionFor(selected), after = codeWritingSlot(next, openThread);
      if (before !== after && codeWriting().has(before) && !codeWriting().has(after)) {
        const writing = codeWriting().get(before);
        saveCodeWriting(after, next, openThread, writing.body, writing.mode);
        saveCodeWriting(before, previous, openThread, "");
      }
    } else {
      reply = request.threadReply = null;
    }
    request.threadDismissed = false;
    request.threadComposing = !config.reattach && (compose || !threadsAt(selected).length);
    extending = false;
    errorText = "";
    pane.classList.remove("code-choosing-line");
    pane.querySelector(".code-line-help")?.remove();
    paint(request.threadComposing);
  }
  pane.addEventListener("click", event => {
    const button = event.target.closest("[data-code-side]");
    if (!button) return;
    const number = Number(button.dataset.codeLine), side = button.dataset.codeSide;
    if (extending && selected?.side !== side) {
      errorText = "Choose the other line in the same column.";
      paint();
      return;
    }
    const extend = (event.shiftKey || extending) && selected?.side === side;
    select(side, extend ? selected.from : number, number, extend,
      pane.classList.contains("code-choosing-line") || extend && request.threadComposing);
  });
  pane.addEventListener("code-focus-anchor", event => {
    const { side, start, end, compose } = event.detail;
    select(side, start, end, false, compose);
  });
  pane.addEventListener("code-line-help", () => {
    if (!pane.querySelector(".code-line-help")) pane.prepend(el("p", { class: "code-line-help", role: "status" },
      "Choose a line number. Use Extend range to select more lines."));
  });
  pane.addEventListener(codeThreadChange, () => {
    if (request.threadSaving || box?.contains(document.activeElement) && document.activeElement.matches("textarea")) { stamp(); return; }
    paint();
  });
  pane.addEventListener("code-rows", () => paint());
  if (!isRemote && codeJump?.path === file.path && matches(codeJump)) {
    const jump = codeJump; codeJump = null;
    focusCodeAnchor(pane, jump);
  }
  paint();
}
