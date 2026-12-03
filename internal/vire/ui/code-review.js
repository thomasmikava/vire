"use strict";

const codeWidth = window.matchMedia("(max-width: 860px)");
const FILE_VIEW_KEY = "vire-file-view";
const reviewID = location.pathname.match(/\/review\/([a-f0-9]{64})\/$/)?.[1];
const FOLDERS_KEY = reviewID && "vire-collapsed-folders:" + reviewID;
const fileOrder = new Intl.Collator(undefined, { numeric: true });
const FILE_STATUS = { A: "Added", D: "Deleted", M: "Modified", R: "Renamed", C: "Copied", T: "Type changed" };
const FILE_VIEW_LABEL = { viewed: "Viewed", partial: "Partially viewed", unviewed: "Unviewed", changed: "Changed since viewed" };
const CODE_LANGUAGES = {
  bash: "shellscript", sh: "shellscript", zsh: "shellscript", bashrc: "shellscript", zshrc: "shellscript",
  c: "c", h: "c", cc: "cpp", cpp: "cpp", cxx: "cpp", hh: "cpp", hpp: "cpp", cs: "csharp",
  css: "css", go: "go", html: "html", htm: "html", xml: "xml", svg: "xml", vue: "vue",
  ini: "ini", java: "java", js: "javascript", mjs: "javascript", cjs: "javascript", jsx: "jsx",
  ts: "typescript", mts: "typescript", cts: "typescript", tsx: "tsx", json: "json", jsonc: "jsonc", json5: "json5",
  kt: "kotlin", kts: "kotlin", md: "markdown", markdown: "markdown", mk: "make",
  php: "php", prisma: "prisma", py: "python", pyi: "python", rb: "ruby", rs: "rust", sql: "sql",
  swift: "swift", toml: "toml", yaml: "yaml", yml: "yaml"
};
const codePage = { query: "", request: null, expanded: false };
const folderStates = new Map();
const savingFileViews = new Map();
let codeIndex, codePreference, codeOrigin, itemCodeModal, syntaxBundle, sourceMenu;
let fileView = "tree";
let fileTipAnchor, fileTip, fileTipShowTimer, fileTipHideTimer;

try {
  codePreference = localStorage.getItem("vire-code-layout");
  if (localStorage.getItem(FILE_VIEW_KEY) === "list") fileView = "list";
} catch { /* Optional browser storage. */ }
const codeLayout = () => codePreference === "inline" || codePreference === "split" ? codePreference : codeWidth.matches ? "inline" : "split";

function fileControlTip(label, { shortcut, detail } = {}) {
  if (!("showPopover" in HTMLElement.prototype)) {
    return { title: label + (shortcut ? ` (${shortcut})` : "") + (detail ? ` · ${detail}` : "") };
  }
  return { "data-file-tooltip": label, "data-tooltip-shortcut": shortcut, "data-tooltip-detail": detail };
}

function dismissFileTooltip() {
  clearTimeout(fileTipShowTimer);
  clearTimeout(fileTipHideTimer);
  fileTipAnchor?.removeAttribute("aria-describedby");
  fileTip?.remove();
  fileTip = fileTipAnchor = null;
}

function showFileTooltip(anchor, delay = 0) {
  clearTimeout(fileTipHideTimer);
  if (anchor === fileTipAnchor && fileTip) return;
  dismissFileTooltip();
  if (anchor.getAttribute("aria-expanded") === "true") return;
  fileTipAnchor = anchor;
  const reveal = () => {
    if (!anchor.isConnected || !anchor.getClientRects().length) { dismissFileTooltip(); return; }
    const { fileTooltip, tooltipShortcut, tooltipDetail } = anchor.dataset;
    fileTip = el("span", { id: "file-control-tooltip", class: "file-control-tooltip", role: "tooltip", popover: "manual" },
      el("span", { class: "file-tooltip-label" }, el("span", {}, fileTooltip), tooltipShortcut && el("kbd", {}, tooltipShortcut)),
      tooltipDetail && el("span", { class: "file-tooltip-detail" }, tooltipDetail));
    (anchor.closest("dialog[open]") || document.body).append(fileTip);
    fileTip.showPopover();
    const rect = anchor.getBoundingClientRect();
    const { width, height } = fileTip.getBoundingClientRect();
    const below = rect.bottom + 7;
    const above = rect.top - height - 7;
    const top = below + height > window.innerHeight - 8 && above >= 8 ? above : below;
    fileTip.style.left = Math.max(8, Math.min(rect.left + (rect.width - width) / 2, window.innerWidth - width - 8)) + "px";
    fileTip.style.top = Math.max(8, Math.min(top, window.innerHeight - height - 8)) + "px";
    if (tooltipShortcut || tooltipDetail) anchor.setAttribute("aria-describedby", fileTip.id);
  };
  if (delay) fileTipShowTimer = setTimeout(reveal, delay);
  else reveal();
}

function keepHoveredTooltip() {
  clearTimeout(fileTipHideTimer);
  fileTipHideTimer = setTimeout(() => {
    if (!fileTipAnchor?.matches(":hover, :focus-visible") && !fileTip?.matches(":hover")) dismissFileTooltip();
  }, 160);
}

document.addEventListener("pointerover", event => {
  if (event.pointerType === "touch") return;
  if (fileTip?.contains(event.target)) { clearTimeout(fileTipHideTimer); return; }
  const anchor = event.target.closest("[data-file-tooltip]");
  if (anchor && !anchor.contains(event.relatedTarget)) showFileTooltip(anchor, 200);
});
document.addEventListener("pointerout", event => {
  if (fileTipAnchor?.contains(event.target) || fileTip?.contains(event.target)) keepHoveredTooltip();
});
document.addEventListener("focusin", event => {
  if (event.target.matches("[data-file-tooltip]:focus-visible")) showFileTooltip(event.target);
});
document.addEventListener("focusout", event => { if (event.target === fileTipAnchor) keepHoveredTooltip(); });
document.addEventListener("pointerdown", dismissFileTooltip, true);
document.addEventListener("scroll", dismissFileTooltip, true);
window.addEventListener("resize", dismissFileTooltip);
document.addEventListener("keydown", event => {
  if (event.key !== "Escape" || !fileTip) return;
  const restoresWorkspace = event.target.closest(".code-page-body")?.querySelector(".code-expand[aria-keyshortcuts='Escape']")?.getClientRects().length;
  dismissFileTooltip();
  if (!restoresWorkspace) {
    event.preventDefault();
    event.stopPropagation();
  }
}, true);

async function fetchSource(index, file, card) {
  const query = new URLSearchParams({ base: index.base, head: index.head });
  if (file !== undefined) query.set("file", file);
  if (card) {
    query.set("card", card.id);
    query.set("revision", card.revision);
  }
  const response = await fetch(reviewResource("changes?" + query));
  if (!response.ok) throw new Error(await response.text());
  return response.json();
}

async function fetchDiffContext(index, file, before, after, count) {
  const query = new URLSearchParams({ base: index.base, head: index.head, file, context: "1", before, after, count });
  const response = await fetch(reviewResource("changes?" + query));
  if (!response.ok) throw new Error(await response.text());
  return response.json();
}

function prepareCodeIndex(base, head, working = false) {
  const index = codeIndex = { base, head, working, saved: Boolean(review?.working), files: null, error: false };
  if (base && head) index.ready = loadCodeIndex(index);
  else index.error = true;
}

function syncCodeIndex() {
  if (staticReview) return;
  const { mergeBase: base, head } = review.commits || {};
  if (!codeIndex || codeIndex.base !== base || codeIndex.head !== head || codeIndex.saved !== Boolean(review.working)) {
    prepareCodeIndex(base, head, Boolean(review.working));
  }
}

async function loadCodeIndex(index) {
  index.error = false;
  try { Object.assign(index, await fetchSource(index)); }
  catch { index.error = true; }
  if (codeIndex !== index) return;
  renderReviewUpdate();
}

function changedFilesButton(mobile) {
  const count = codeIndex?.files?.length;
  return btn([icon("api", 18, 1.65), "Changed files", count !== undefined && el("span", { class: "nav-count mono" }, String(count))],
    () => openCodePage("all"), { class: mobile ? "btn changed-files-mobile" : "row changed-files-row",
      "aria-current": S.code === "all" ? "page" : null, "data-focus": mobile ? "code:mobile" : "code:branch" });
}

function fileViewStatus(file) {
  if (!file.fingerprint) return null;
  const full = review.fileViews?.[file.path];
  const part = review.filePartViews?.[file.path];
  if (full === file.fingerprint) return "viewed";
  if (part?.fingerprint === file.fingerprint) return "partial";
  return typeof full === "string" || part?.fingerprint ? "changed" : "unviewed";
}

function fileReviewProgress(files = codeIndex?.files, scopes) {
  if (!files || scopes === null || codeIndex.working && !codeIndex.saved) return null;
  if (scopes) files = files.filter(file => scopes.has(file.path));
  const viewed = files.filter(file => scopedFileViewStatus(file, scopes) === "viewed").length;
  return { viewed, total: files.length, remaining: files.length - viewed };
}

function renderFileReviewProgress(files, scopes) {
  const progress = fileReviewProgress(files, scopes);
  if (!progress?.total) return null;
  const suffix = scopes ? " files’ relevant blocks viewed" : " files viewed";
  const label = `${progress.viewed} of ${progress.total}${suffix}`;
  return el("div", { class: "file-review-progress", "data-complete": progress.remaining === 0 ? "true" : null },
    el("div", { class: "file-review-caption" }, progress.remaining === 0 && icon("approve", 15, 2.2),
      el("span", {}, el("strong", {}, String(progress.viewed)), " of " + progress.total + suffix)),
    el("progress", { class: "file-progress-meter", value: progress.viewed, max: progress.total,
      "aria-label": scopes ? "Relevant blocks viewed across files" : "Files viewed", "aria-valuetext": label }));
}

function nextUnviewedFile(files, from, scopes) {
  const start = files.indexOf(from);
  for (let offset = 1; offset <= files.length; offset++) {
    const file = files[(start + offset) % files.length];
    const state = scopedFileViewStatus(file, scopes);
    if (file !== from && state && state !== "viewed") return file;
  }
  return null;
}

function itemSourceScopes(card) {
  if (!card || staticReview) return undefined;
  if (!codeIndex?.files || card.change === "removed") return null;
  const index = codeIndex;
  const cached = index.itemSourceScopes ??= new Map();
  const key = JSON.stringify([card.id, card.revision, card.hunks, card.sources]);
  if (!cached.has(key)) {
    const state = { ranges: null, error: false };
    cached.set(key, state);
    fetchSource(index, undefined, card).then(ranges => { state.ranges = new Map(Object.entries(ranges)); },
      () => { state.error = true; }).then(() => {
      if (codeIndex === index && S.view === card.id) renderReviewUpdate();
    });
  }
  return cached.get(key);
}

function scopedFileViewStatus(file, scopes) {
  if (scopes === undefined) return fileViewStatus(file);
  const ranges = scopes?.get(file.path);
  if (!ranges?.length || !file.fingerprint) return null;
  const { checked, mixed } = viewedScope(file, ranges);
  return checked ? "viewed" : mixed ? "partial" : "unviewed";
}

const ITEM_SOURCE_VIEW_LABEL = { viewed: "Relevant blocks viewed", partial: "Relevant blocks partly viewed", unviewed: "Relevant blocks unviewed" };

function itemCodeFiles(card) {
  if (card?.change === "removed") return [];
  const sources = new Set(arr(card?.sources));
  if (codeIndex?.files) return codeIndex.files.filter(file => sources.has(file.path)).map(file => file.path);
  return [...sources];
}

function itemCodeButton(card) {
  if (staticReview) return null;
  const count = itemCodeFiles(card).length;
  return count ? btn([icon("api", 16, 1.75), "View code (" + count + (count === 1 ? " file)" : " files)")],
    event => openItemCodeModal(event.currentTarget, card.id),
    { class: "btn view-code", "aria-haspopup": "dialog", "aria-controls": "item-code-dialog", "data-focus": "code:item" }) : null;
}

function sourceFileLinks(card) {
  const clickable = staticReview ? new Set() : new Set(itemCodeFiles(card));
  const changes = new Map(arr(codeIndex?.files).map(file => [file.path, file]));
  const files = [...new Set(card.sources)].map(path => changes.get(path) || { path });
  const scopeInfo = itemSourceScopes(card);
  const folders = folderState("source:" + card.id);
  const list = el("ul", { class: "source-files mono", onfileviewchange: paint });
  function fileRow(file, label, depth) {
    const { path } = file;
    const style = depth === undefined ? null : { paddingInlineStart: fileIndent(depth, 30) };
    const name = [fileStatusBadge(file.status), el("span", {}, label)];
    const state = scopedFileViewStatus(file, scopeInfo?.ranges ?? null);
    const mark = state === "viewed" || state === "partial" ? el("span", { class: "source-link-mark", "data-state": state,
      title: ITEM_SOURCE_VIEW_LABEL[state], "aria-hidden": "true" },
      state === "viewed" && icon("approve", 14, 2.2), state === "viewed" ? "Viewed" : "Partly viewed") : el("span");
    const button = clickable.has(path) ? btn([...name, mark, icon("right", 15, 1.8)],
      event => openItemCodeModal(event.currentTarget, card.id, path),
      { class: "source-link", style, title: path, "aria-label": [fileStatusLabel(file), ITEM_SOURCE_VIEW_LABEL[state]].filter(Boolean).join(", "),
        "aria-haspopup": "dialog", "aria-controls": "item-code-dialog", "data-focus": "code:file:" + path,
        ...sourceContextEvents({ file, card, scopeInfo }) }) :
      el("span", { class: "source-path", style, title: path }, name);
    return el("li", {}, button);
  }
  function paint() {
    list.dataset.view = fileView;
    const folderEvents = !staticReview && codeIndex?.files && (folder => ({
      "data-focus": "code:source-folder:" + card.id + ":" + folder, ...sourceContextEvents({ folder, files, card, scopeInfo })
    }));
    fill(list, fileView === "tree" ? fileTreeRows(files, fileRow, folders, { folderEvents }) : files.map(file => fileRow(file, file.path)));
  }
  paint();
  return { list, menu: fileViewMenu("details:files") };
}

function sourceContextEvents({ file, folder, files, card, scopeInfo }) {
  if (!("showPopover" in HTMLElement.prototype)) return {};
  function open(event) {
    const scopes = card ? scopeInfo?.ranges ?? null : undefined;
    const targets = (file ? [file] : files.filter(source => source.path.startsWith(folder + "/")))
      .filter(source => source.fingerprint && (!card || scopes?.has(source.path)));
    if (!card && !file && !targets.length) return;
    event.preventDefault();
    const anchor = event.currentTarget;
    const index = codeIndex;
    const hasViewed = targets.some(target => ["viewed", "partial"].includes(scopedFileViewStatus(target, scopes)));
    const hasUnviewed = targets.some(target => scopedFileViewStatus(target, scopes) !== "viewed");
    const pending = targets.some(target => savingFileViews.has(target.path));
    const options = [];
    const menuAttrs = { class: "review-action", role: "menuitem", tabindex: "-1" };
    if (file) {
      const url = new URL(location.href);
      url.searchParams.set("files", card ? "item" : "all");
      url.searchParams.set("file", file.path);
      options.push(el("a", { ...menuAttrs, href: url.href, target: "_blank", rel: "noopener", onclick: () => setTimeout(() => close(true), 0) },
        icon("external", 16, 1.8), card ? "Open item diff in new tab" : "Open diff in new tab"));
    }
    if (hasUnviewed) options.push(markOption(true));
    if (hasViewed) options.push(markOption(false));

    function markOption(viewed) {
      const state = viewed ? "viewed" : "unviewed";
      const label = (card ? "Mark relevant blocks as " : folder ? "Mark all files as " : "Mark entire file as ") + state;
      return btn([icon(viewed ? "approve" : "square", 16, 1.8), label], async () => {
        close(true);
        let failed;
        const change = { onError: error => { failed = error; } };
        if (card) {
          change.endpoint = "item-source-view";
          change.scopes = scopes;
          change.body = { base: index.base, head: index.head, card: card.id, revision: card.revision,
            ...(file ? { path: file.path } : { folder }) };
        } else if (folder) {
          change.endpoint = "folder-view";
          change.body = { folder, base: index.base, head: index.head };
        }
        if (await persistFileViews(targets, viewed, change)) {
          if (card) toast("Relevant blocks marked as " + state + ".");
          else if (folder) toast(`${targets.length} ${targets.length === 1 ? "file" : "files"} marked as ${state}.`);
        } else if (failed) toast(failed.message, { problem: true });
      }, { ...menuAttrs, disabled: pending });
    }

    if (sourceMenu) sourceMenu.remove();
    const focusable = options.filter(option => !option.disabled);
    const note = card && !targets.length
      ? scopes ? "No relevant blocks linked." : scopeInfo?.error ? "Couldn’t load relevant blocks." : "Loading relevant blocks…"
      : folder && targets.length + (targets.length === 1 ? " changed file" : " changed files") + (card ? " with relevant blocks" : "");
    const menu = sourceMenu = el("div", { class: "action-menu-options source-context-menu", popover: "auto", role: "menu",
      "aria-label": (file ? "File actions for " + file.path : "Folder actions for " + folder), tabindex: "-1",
      "aria-describedby": note ? "source-context-count" : null,
      onkeydown: event => {
        if (event.key === "Escape" || event.key === "Tab") {
          if (event.key === "Escape") {
            event.preventDefault();
            event.stopPropagation();
          }
          close(true);
        } else if (focusable.length && ["ArrowUp", "ArrowDown", "Home", "End"].includes(event.key)) {
          event.preventDefault();
          const current = focusable.indexOf(document.activeElement);
          const target = event.key === "Home" ? 0 : event.key === "End" ? focusable.length - 1 :
            (current + (event.key === "ArrowDown" ? 1 : -1) + focusable.length) % focusable.length;
          focusable[target].focus({ preventScroll: true });
        }
      }, ontoggle: event => { if (event.newState === "closed") close(false); } },
      note && el("div", { id: "source-context-count", class: "source-context-count", role: "presentation" }, note), options);
    (anchor.closest("dialog[open]") || document.body).append(menu);
    menu.showPopover();
    const { width, height } = menu.getBoundingClientRect();
    const row = anchor.getBoundingClientRect();
    const x = event.type === "contextmenu" ? event.clientX : row.left;
    const y = event.type === "contextmenu" ? event.clientY : row.bottom;
    menu.style.left = Math.max(8, Math.min(x, window.innerWidth - width - 8)) + "px";
    menu.style.top = Math.max(8, Math.min(y, window.innerHeight - height - 8)) + "px";
    (focusable[0] || menu).focus({ preventScroll: true });

    function close(restoreFocus) {
      if (sourceMenu !== menu) return;
      sourceMenu = null;
      menu.remove();
      if (restoreFocus) {
        const key = anchor.dataset.focus;
        const row = anchor.isConnected ? anchor : key ? document.querySelector(`[data-focus="${CSS.escape(key)}"]`) : null;
        row?.focus({ preventScroll: true });
      }
    }
  }
  return { "aria-keyshortcuts": "Shift+F10", oncontextmenu: open, onkeydown: event => {
    if (event.key === "ContextMenu" || (event.shiftKey && event.key === "F10")) open(event);
  } };
}

window.addEventListener("popstate", () => {
  if (sourceMenu?.matches(":popover-open")) sourceMenu.hidePopover();
});

function openCodePage(scope, file = null, { needsReview = false } = {}) {
  if (!needsReview && S.code === scope && (!file || S.codeFile === file)) return;
  if (!S.code) {
    codeOrigin = { item: S.view, changes: S.changes, top: $("main").scrollTop, page: window.scrollY, focus: document.activeElement?.dataset.focus };
    if (codeIndex?.working && !codeIndex.saved) prepareCodeIndex(codeIndex.base, codeIndex.head, true);
  }
  if (S.code !== scope || needsReview) Object.assign(codePage, { query: "", filesOpen: false });
  if (needsReview) codePage.needsReview = true;
  Object.assign(S, { code: scope, codeFile: file, railOpen: false });
  render("pushState");
  $("main").scrollTop = 0;
  window.scrollTo(0, 0);
  $("code-title").focus({ preventScroll: true });
}

function returnFromCodePage() {
  Object.assign(S, { code: null, codeFile: null });
  render("pushState");
  revealSelectedStep();
  restoreCodeOrigin();
}

function restoreCodeOrigin() {
  const origin = codeOrigin?.item === S.view && codeOrigin.changes === S.changes ? codeOrigin : null;
  if (origin) {
    $("main").scrollTop = origin.top;
    window.scrollTo(0, origin.page);
  }
  const trigger = origin?.focus && document.querySelector('[data-focus="' + CSS.escape(origin.focus) + '"]');
  (trigger || $("content")).focus({ preventScroll: true });
}

async function loadCodeFile(view, index, selected, update) {
  const file = selected.path;
  const request = view.request = { index, file, preferredScope: view.preferredScope };
  try { request.diff = await fetchSource(index, file); }
  catch { request.error = true; }
  if (codeIndex !== index || view.request !== request) return;
  const before = codeLanguage(selected.oldPath || file);
  const after = codeLanguage(file);
  request.languages = { before, after };
  if ((before || after) && request.diff?.hunks?.some(hunk => hunk.header)) {
    syntaxBundle ??= import("./syntax.js").catch(() => null);
    const highlighter = await syntaxBundle;
    if (codeIndex !== index || view.request !== request) return;
    if (highlighter) {
      request.highlighter = highlighter;
      request.colors = diffColors(request.diff, highlighter, request.languages);
    }
  }
  if (codeIndex === index && view.request === request) update();
}

function renderCodePage(item) {
  const card = S.code === "item" ? item : null;
  codePage.preferredScope = card ? "relevant" : null;
  const selection = codeSelection(card, S.codeFile);
  if (selection.files) S.codeFile = selection.selected?.path || null;
  const select = path => {
    if (S.codeFile === path) return;
    S.codeFile = path;
    render("pushState");
  };
  const backLabel = item ? "Back to item" : S.changes ? "Back to all changes" : "Back to summary";
  const back = btn(icon("arrow", 18, 1.8), returnFromCodePage, {
    class: "btn icon code-back", "aria-label": backLabel, ...fileControlTip(backLabel), "data-focus": "code:back"
  });
  const workspaceLabel = codePage.expanded ? "Restore review sidebar" : "Expand diff workspace";
  const expand = btn(icon(codePage.expanded ? "exitFull" : "full", 18, 1.8), () => {
    codePage.expanded = !codePage.expanded;
    render();
  }, { class: "btn icon code-expand", "aria-label": workspaceLabel, "aria-controls": "rail",
    "aria-keyshortcuts": codePage.expanded ? "Escape" : null,
    ...fileControlTip(workspaceLabel, codePage.expanded ? { shortcut: "Esc" } : { detail: "Hide the review sidebar" }),
    "data-focus": "code:expand" });
  const heading = el("header", { class: "code-head" },
    el("div", { class: "code-head-title" }, expand, back, el("div", { class: "code-heading" },
      el("h1", { id: "code-title", tabindex: "-1", "data-focus": "code-title" }, card ? "Item source files" : "Changed files"),
      (card || codeIndex.working) && el("p", {}, [card?.title, codeIndex.saved ? "Saved working tree" : codeIndex.working && "Working tree"].filter(Boolean).join(" · ")))),
    el("div", { class: "code-head-actions" }, renderFileReviewProgress(selection.files, selection.scopes),
      codeDiscussionTools(),
      codeIndex.working && btn(codeIndex.saved && codePage.savingSnapshot ? "Saving snapshot…" : codeIndex.saved ? "Refresh snapshot" : "Refresh files",
        () => codeIndex.saved ? refreshWorkingSnapshot() : refreshCodeFiles(render), { "data-focus": "code:refresh", disabled: codePage.savingSnapshot }),
      card && btn("All changed files", () => openCodePage("all", S.codeFile), { "data-focus": "code:all" })));
  return el("section", { class: "code-page-body", "aria-labelledby": "code-title", onkeydown: handleCodeShortcut }, heading,
    renderCodeWorkspace(codePage, card, selection, select, () => { if (S.code) render(); }, "diff:page"));
}

function openItemCodeModal(trigger, card, file) {
  const dialog = $("item-code-dialog");
  const content = el("div", { class: "code-modal-body" });
  const view = itemCodeModal = { card, file, query: "", request: null, content, preferredScope: file ? "relevant" : null };
  dialog.replaceChildren(content);
  renderItemCodeModal();
  dialog.showModal();
  dialog.addEventListener("close", () => {
    if (itemCodeModal !== view) return;
    itemCodeModal = null;
    dialog.replaceChildren();
    restoreDialogFocus(trigger);
  }, { once: true });
}

function renderItemCodeModal() {
  const dialog = $("item-code-dialog");
  if (fileTipAnchor && dialog.contains(fileTipAnchor)) dismissFileTooltip();
  const view = itemCodeModal;
  const card = cardById(view.card);
  if (!card || S.view !== card.id || S.code) {
    if (dialog.open) dialog.close();
    return;
  }
  const selection = codeSelection(card, view.file);
  if (selection.files) view.file = selection.selected?.path;
  const select = path => {
    if (view.file === path) return;
    view.file = path;
    renderItemCodeModal();
  };
  const update = () => { if (dialog.open && itemCodeModal === view) renderItemCodeModal(); };
  const active = dialog.contains(document.activeElement) && document.activeElement.dataset.focus;
  const caret = active === "diff:modal:search" ? [document.activeElement.selectionStart, document.activeElement.selectionEnd] : null;
  const position = readCodePosition(dialog);
  const close = closeDialogButton(dialog, { title: null, ...fileControlTip("Close"), "data-focus": "diff:modal:close" });
  fill(view.content, el("header", { class: "dialog-header code-modal-header" }, el("div", { class: "code-heading" },
    el("h2", { id: "item-code-title" }, "Item source files"), el("p", {}, card.title)), renderFileReviewProgress(selection.files, selection.scopes), codeDiscussionTools(), close),
    renderCodeWorkspace(view, card, selection, select, update, "diff:modal"));
  restoreCodePosition(position, dialog);
  if (active) {
    const target = dialog.querySelector('[data-focus="' + CSS.escape(active) + '"]') || close;
    target.focus({ preventScroll: true });
    if (caret && target.matches('input[type="search"]')) target.setSelectionRange(...caret);
  }
}

function codeSelection(card, path) {
  const sources = card && new Set(card.change === "removed" ? [] : arr(card.sources));
  const files = sources ? codeIndex.files?.filter(file => sources.has(file.path)) : codeIndex.files;
  const ordered = files && (fileView === "tree" ? treeFileOrder(buildFileTree(files)) : files);
  const scopeInfo = itemSourceScopes(card);
  const scopes = card ? scopeInfo?.ranges ?? null : undefined;
  return { files, ordered, scopes, scopeInfo, selected: files?.find(file => file.path === path) ||
    (ordered && nextUnviewedFile(ordered, undefined, scopes)) || ordered?.[0] };
}

function handleCodeShortcut(event) {
  if (event.defaultPrevented || event.repeat || event.isComposing || event.altKey || event.ctrlKey || event.metaKey ||
      event.target.closest("input:not([type='checkbox']), textarea, select, [contenteditable], [role='menu']")) return;
  const key = event.key.length === 1 ? event.key.toUpperCase() : event.key;
  if (!["V", "[", "]", "Escape"].includes(key)) return;
  const action = event.currentTarget.querySelector(`[aria-keyshortcuts="${key}"]`);
  if (!action?.getClientRects().length || action.disabled || action.getAttribute("aria-disabled") === "true") return;
  event.preventDefault();
  action.click();
}

document.getElementById("item-code-dialog").addEventListener("keydown", handleCodeShortcut);

function refreshCodeFiles(update) {
  prepareCodeIndex(codeIndex.base, codeIndex.head, codeIndex.working);
  update();
}

async function refreshWorkingSnapshot(adopt = false) {
  if (codePage.savingSnapshot) return;
  codePage.savingSnapshot = true;
  codePage.snapshotError = null;
  renderReviewUpdate();
  try {
    await post("snapshot", { adopt });
    await refresh();
    toast("Working snapshot saved.");
  } catch (error) {
    if (adopt) codePage.snapshotError = error.message;
    else toast(error.message, { problem: true });
  } finally {
    codePage.savingSnapshot = false;
    renderReviewUpdate();
  }
}

function fileViewMenu(focus, change) {
  const menuID = focus + ":view-options";
  const initiallyOpen = document.getElementById(menuID)?.hidden === false;
  const choices = [["list", "List view"], ["tree", "Tree view"]].map(([mode, label]) =>
    btn([label, icon("approve", 15, 2)], () => {
      fileView = mode;
      try { localStorage.setItem(FILE_VIEW_KEY, mode); } catch { /* The choice still applies to this page. */ }
      setOpen(false, true);
      change?.();
      updateFileViews();
    }, { class: "file-view-option", role: "menuitemradio", tabindex: "-1", "aria-checked": String(mode === fileView),
      "data-view": mode, "data-focus": focus + ":view:" + mode }));
  const menu = el("div", { class: "action-menu-options file-view-options", id: menuID, role: "menu", "aria-label": "File view", hidden: !initiallyOpen }, choices);
  const trigger = btn(icon("more", 18, 2.8), () => setOpen(menu.hidden, !menu.hidden), {
    class: "btn icon file-view-trigger", "aria-label": "File view options", ...fileControlTip("File view options"),
    "aria-haspopup": "menu", "aria-expanded": String(initiallyOpen), "aria-controls": menu.id, "data-focus": focus + ":view"
  });
  const control = el("div", { class: "action-menu file-view-menu", "data-open": initiallyOpen, onfocusout: event => {
    if (!control.contains(event.relatedTarget)) setOpen(false);
  }, ondismiss: () => setOpen(false), onkeydown: event => {
    if (event.key === "Escape" && !menu.hidden) {
      event.preventDefault();
      event.stopPropagation();
      setOpen(false, true);
    } else if (menu.hidden && (event.key === "ArrowDown" || event.key === "ArrowUp")) {
      event.preventDefault();
      setOpen(true);
    } else if (!menu.hidden && ["ArrowDown", "ArrowUp", "Home", "End"].includes(event.key)) {
      event.preventDefault();
      const current = choices.indexOf(document.activeElement);
      const step = event.key === "ArrowDown" ? 1 : -1;
      const target = event.key === "Home" ? 0 : event.key === "End" ? choices.length - 1 : (current + step + choices.length) % choices.length;
      choices[target].focus();
    }
  } }, trigger, menu);
  function setOpen(open, restore = false) {
    trigger.setAttribute("aria-expanded", String(open));
    control.toggleAttribute("data-open", open);
    menu.hidden = !open;
    if (open) {
      for (const choice of choices) choice.setAttribute("aria-checked", String(choice.dataset.view === fileView));
      choices.find(choice => choice.dataset.view === fileView).focus();
    } else if (restore) trigger.focus({ preventScroll: true });
  }
  return control;
}

const fileIndent = (depth, base) => base + Math.min(depth, 7) * 12 + "px";

function fileStatusBadge(status) {
  return el("span", { class: status ? "file-status " + status : "file-status", title: FILE_STATUS[status], "aria-hidden": "true" }, status);
}

function fileStatusLabel(file) {
  return file.status ? (FILE_STATUS[file.status] || "Changed") + " " + file.path : file.path;
}

function fileViewIndicator(state, label = FILE_VIEW_LABEL[state]) {
  return state && el("span", { class: "file-view-indicator", "data-state": state, title: label, "aria-hidden": "true" },
    state === "viewed" ? icon("approve", 15, 2.2) : state === "changed" ? icon("clock", 14, 1.8) : null);
}

function fileMatchesSearch(file, terms) {
  const path = (file.path + " " + (file.oldPath || "")).toLowerCase();
  return terms.every(term => path.includes(term));
}

const fileSearchTerms = query => query.toLowerCase().trim().split(/\s+/).filter(Boolean);

function savedFolders(value) {
  try {
    const folders = JSON.parse(value);
    return new Set(Array.isArray(folders) ? folders.filter(path => typeof path === "string" && path) : []);
  } catch { return new Set(); }
}

function folderState(scope) {
  if (folderStates.has(scope)) return folderStates.get(scope);
  const key = FOLDERS_KEY && (scope === "review" ? FOLDERS_KEY : FOLDERS_KEY + ":" + scope);
  const state = { scope, key, collapsed: new Set() };
  if (key) {
    try { state.collapsed = savedFolders(localStorage.getItem(key)); } catch { /* Optional browser storage. */ }
  }
  folderStates.set(scope, state);
  return state;
}

function saveFolderChoice(folders, path, expanded, origin) {
  const { scope, key, collapsed: collapsedFolders } = folders;
  if (expanded) collapsedFolders.delete(path);
  else collapsedFolders.add(path);
  if (key) {
    try {
      if (collapsedFolders.size) localStorage.setItem(key, JSON.stringify([...collapsedFolders]));
      else localStorage.removeItem(key);
    } catch { /* The choices still apply to this page. */ }
  }
  for (const folder of document.querySelectorAll("details[data-file-folder]")) {
    if (folder !== origin && folder.dataset.fileFolderScope === scope && folder.dataset.fileFolder === path) folder.open = expanded;
  }
}

function buildFileTree(files) {
  const root = { folders: new Map(), files: [] };
  for (const file of files.slice().sort((a, b) => fileOrder.compare(a.path, b.path))) {
    let node = root;
    for (const segment of file.path.split("/").slice(0, -1)) {
      if (!node.folders.has(segment)) node.folders.set(segment, { folders: new Map(), files: [] });
      node = node.folders.get(segment);
    }
    node.files.push(file);
  }
  return root;
}

function treeFileOrder(node) {
  return [...Array.from(node.folders.values()).flatMap(treeFileOrder), ...node.files];
}

function fileTreeRows(files, fileRow, folders, { searching = false, folderEvents, fullTree } = {}) {
  const collapsedFolders = folders.collapsed;
  function rows(node, parent, depth, fullNode) {
    const directories = Array.from(node.folders, ([name, child]) => {
      let path = parent ? parent + "/" + name : name;
      let fullChild = fullNode.folders.get(name);
      // Combine consecutive directories with only one child to keep long paths readable.
      while (!fullChild.files.length && fullChild.folders.size === 1 && child.folders.size === 1 && (searching || !collapsedFolders.has(path))) {
        const [segment, next] = child.folders.entries().next().value;
        name += "/" + segment;
        path += "/" + segment;
        child = next;
        fullChild = fullChild.folders.get(segment);
      }
      const summary = el("summary", { class: "file-folder", title: path, ...folderEvents?.(path),
        style: { paddingInlineStart: fileIndent(depth, 12) }, onclick: () => {
          if (!searching) saveFolderChoice(folders, path, !directory.open, directory);
        } }, icon("right", 12, 1.8), icon("folder", 16, 1.5), el("span", { class: "mono" }, name));
      const directory = el("details", { open: searching || !collapsedFolders.has(path), "data-file-folder": searching ? null : path,
        "data-file-folder-scope": folders.scope },
        summary, el("ul", {}, rows(child, path, depth + 1, fullChild)));
      return el("li", {}, directory);
    });
    return [...directories, ...node.files.map(file => fileRow(file, file.path.split("/").at(-1), depth))];
  }
  const tree = buildFileTree(files);
  return rows(tree, "", 0, fullTree || tree);
}

function codeFileNavigator(view, files, selected, select, update, focus, card, scopes, scopeInfo) {
  const folders = folderState("review");
  const progress = fileReviewProgress(files, scopes);
  const fullTree = fileView === "tree" && buildFileTree(files);
  const folderEvents = folder => ({ "data-focus": focus + ":folder:" + folder, ...sourceContextEvents({ folder, files, card, scopeInfo }) });
  const results = el("ul", {});
  const empty = el("p", { class: "file-search-empty", role: "status" }, "No matching files.");
  const list = el("div", { class: "code-file-list scroll" }, results, empty);
  const pickerID = focus + ":files";
  const toggle = btn([icon("folder", 16, 1.6), "Files", el("span", { class: "file-picker-count" }, String(files.length)), icon("down", 14, 1.8, { class: "file-picker-arrow" })], () => {
    setFilesOpen(!view.filesOpen);
    if (view.filesOpen) revealSelectedCodeFile(list);
  }, { class: "btn file-list-toggle", "aria-label": "Files", "aria-controls": pickerID, "data-focus": focus + ":picker" });
  const search = el("input", { type: "search", value: view.query, placeholder: "Search files", "aria-label": "Search files",
    "data-focus": focus + ":search", oninput: event => {
      view.query = event.target.value;
      filter();
      if (codeWidth.matches && view.query.trim()) setFilesOpen(true);
      list.scrollTop = 0;
    }, onkeydown: event => {
      if (event.key === "Enter" && !event.isComposing && matches.length) {
        event.preventDefault();
        results.querySelector(".diff-file")?.click();
        document.querySelector(`[data-focus="${focus}:diff-title"]`)?.focus({ preventScroll: true });
      }
    } });
  const menu = fileViewMenu(focus, () => {
    if (codeWidth.matches) setFilesOpen(true);
  });
  const filters = progress && [false, true].map(needsReview => btn(needsReview ? "Needs review" : "All files", () => {
    view.needsReview = needsReview;
    view.filesOpen = true;
    list.scrollTop = 0;
    update();
  }, { class: "seg", "aria-pressed": String(Boolean(view.needsReview) === needsReview), "data-focus": focus + (needsReview ? ":pending" : ":all") }));
  const liveNotice = codeIndex.working && !codeIndex.saved && el("div", { class: "file-snapshot-notice" },
    el("div", {}, el("p", {}, "Save a snapshot to track viewed files."),
      codePage.snapshotError && el("p", { role: "alert" }, codePage.snapshotError)),
    btn(codePage.savingSnapshot ? "Saving…" : "Save snapshot", () => refreshWorkingSnapshot(true),
      { class: "btn strong", "data-focus": focus + ":save-snapshot", disabled: codePage.savingSnapshot }));
  const panel = el("section", { class: "code-file-panel", "aria-label": "Files", onfileviewchange: update }, liveNotice, toggle,
    el("div", { class: "code-file-picker", id: pickerID }, el("div", { class: "code-file-toolbar" },
      el("label", { class: "code-file-search" }, icon("search", 16, 1.65), search), menu),
      filters && el("div", { class: "file-review-filters", role: "group", "aria-label": "Filter files by review status" }, filters), list));

  function setFilesOpen(open) {
    view.filesOpen = open;
    panel.toggleAttribute("data-files-open", open);
    toggle.setAttribute("aria-expanded", String(open));
  }
  function pick(path) {
    if (codeWidth.matches) {
      if (list.contains(document.activeElement)) toggle.focus({ preventScroll: true });
      setFilesOpen(false);
    }
    select(path);
  }
  function fileRow(file, label, depth) {
    const style = depth === undefined ? null : { paddingInlineStart: fileIndent(depth, 25) };
    const state = scopedFileViewStatus(file, scopes);
    const stateLabel = (card ? ITEM_SOURCE_VIEW_LABEL : FILE_VIEW_LABEL)[state];
    return el("li", {}, btn([
      fileStatusBadge(file.status),
      el("span", { class: "file-path mono" }, label), fileViewIndicator(state, stateLabel)], () => pick(file.path),
    { class: "diff-file", style, title: file.path, "aria-label": [fileStatusLabel(file), stateLabel].filter(Boolean).join(", "),
      ...sourceContextEvents({ file, card, scopeInfo }),
      "aria-current": file === selected ? "true" : null, "data-focus": focus + ":file:" + file.path }));
  }
  let matches;
  function filter() {
    const terms = fileSearchTerms(view.query);
    const queueOnly = progress && view.needsReview;
    matches = files.filter(file => {
      const state = scopedFileViewStatus(file, scopes);
      return (!queueOnly || state && state !== "viewed") && fileMatchesSearch(file, terms);
    });
    list.dataset.view = fileView;
    fill(results, fileView === "tree" ? fileTreeRows(matches, fileRow, folders, { searching: terms.length > 0 || queueOnly, folderEvents, fullTree }) :
      matches.map(file => fileRow(file, file.path)));
    empty.textContent = queueOnly && progress.remaining === 0 ? card ? "All relevant blocks viewed." : "All files viewed."
      : queueOnly ? "No unviewed files match." : "No matching files.";
    empty.hidden = matches.length > 0;
  }
  setFilesOpen(Boolean(view.filesOpen));
  filter();
  return panel;
}

function renderCodeWorkspace(view, card, { files, ordered, selected, scopes, scopeInfo }, select, update, focus) {
  if (selected && (view.request?.index !== codeIndex || view.request.file !== selected.path)) loadCodeFile(view, codeIndex, selected, update);
  const retry = run => btn("Try again", run, { "data-focus": focus + ":retry" });
  const message = (text, action, problem = false) => el("div", { class: "diff-message" + (problem ? " problem-text" : ""), role: "status" }, el("p", {}, text), action);
  const request = view.request;
  const error = selected && view.fileViewError?.path === selected.path ? view.fileViewError.message : null;
  function navigate(target) {
    if (!fileMatchesSearch(target, fileSearchTerms(view.query))) view.query = "";
    if (codeWidth.matches) view.filesOpen = false;
    select(target.path);
    document.querySelector(`[data-focus="${focus}:diff-title"]`)?.focus({ preventScroll: true });
  }
  const needsReview = selected?.fingerprint && view.needsReview && scopes !== null;
  const queue = needsReview ? ordered.filter(file => {
    const state = scopedFileViewStatus(file, scopes);
    return file === selected || state && state !== "viewed";
  }) : ordered;
  const index = queue ? queue.indexOf(selected) : -1;
  const markAndNext = !card && needsReview && fileViewStatus(selected) !== "viewed" && nextUnviewedFile(ordered, selected);
  const navigation = files?.length > 1 && el("div", { class: "diff-file-navigation", role: "group", "aria-label": "Navigate changed files" },
    fileNavigationButton("left", "Previous file", "[", queue?.[index - 1], navigate),
    fileNavigationButton("right", "Next file", "]", queue?.[index + 1], navigate));
  const header = (ranges, ...layout) => {
    const actions = selected.fingerprint && el("div", { class: "diff-review-actions" },
      fileViewedControl(view, selected, request, update, focus, ranges),
      !card && needsReview && !ranges && btn(["Mark & next", icon("arrow", 15, 1.8)], () => saveFileViewed(view, selected, request, true, update, null, () => {
        const target = nextUnviewedFile(ordered, selected);
        if (target) navigate(target);
      }), { class: "btn diff-next-file", "data-focus": focus + ":mark-next", title: markAndNext?.path,
        disabled: !request.diff || !markAndNext, "aria-hidden": markAndNext ? null : "true",
        "aria-label": "Mark as viewed and go to next unviewed file",
        "aria-disabled": savingFileViews.has(selected.path) ? "true" : null }));
    // Keep the last layout controls visible while the next file comparison loads.
    if (request.diff) view.layoutPreview = layout.filter(Boolean).map(control => control.cloneNode(true));
    return comparisonHeading(selected, focus, request.diff ? layout : view.layoutPreview, navigation, actions, error, !request.diff);
  };
  let contents;
  if (codeIndex.error) contents = message("Vire could not load the changed files.", codeIndex.head && retry(() => refreshCodeFiles(update)), true);
  else if (!files) contents = message("Loading changed files…");
  else if (!selected) contents = message(card ? "This item has no linked changes in this round." : codeIndex.working ? "The working tree has no changed files." : "This round has no changed files.");
  else if (!request.diff) {
    const loading = request.error ? message("Vire could not load this file comparison.", retry(() => {
      loadCodeFile(view, codeIndex, selected, update);
      update();
    }), true) : message("Loading file comparison…");
    contents = el("section", { class: "code-comparison", "aria-label": "File comparison" }, header(), loading);
  } else {
    const image = request.diff.images;
    if (image && request.imageText === undefined && request.preferredScope === "relevant" &&
        request.diff.hunks?.some(hunk => hunk.header && arr(card?.hunks).includes(hunk.id))) request.imageText = true;
    const alternate = image && request.diff.hunks?.some(hunk => hunk.header) &&
      btn(request.imageText ? "Image preview" : "Text diff", () => { request.imageText = !request.imageText; update(); },
        { "data-focus": "diff:image:toggle" });
    contents = image && !request.imageText ? imageComparison(selected, request, alternate, header) :
      codeComparison(selected, request, card, alternate, header, update);
  }

  return selected ? el("div", { class: "code-workspace" },
    codeFileNavigator(view, files, selected, select, update, focus, card, scopes, scopeInfo), contents) : contents;
}

function fileNavigationButton(symbol, label, shortcut, file, navigate) {
  return btn(icon(symbol, 16, 1.8), () => navigate(file), { class: "btn icon diff-file-nav",
    "aria-label": label, ...fileControlTip(label, { shortcut, detail: file?.path }),
    "aria-keyshortcuts": shortcut, disabled: !file });
}

function viewedScope(file, ranges) {
  const status = fileViewStatus(file);
  if (status === "viewed") return { checked: true, mixed: false };
  if (!ranges || status !== "partial") return { checked: false, mixed: status === "partial" };
  const marked = arr(review.filePartViews[file.path].ranges);
  const checked = ranges.every(range => marked.some(part => part.side === range.side && part.start <= range.start && part.end >= range.end));
  const mixed = !checked && ranges.some(range => marked.some(part => part.side === range.side && part.start <= range.end && part.end >= range.start));
  return { checked, mixed };
}

function fileViewedControl(view, file, request, update, focus, ranges) {
  const pending = savingFileViews.get(file.path);
  const state = pending && JSON.stringify(pending.ranges) === JSON.stringify(ranges || null)
    ? { checked: pending.viewed, mixed: false } : viewedScope(file, ranges);
  const { checked, mixed } = state;
  const input = el("input", { type: "checkbox", checked, disabled: !request.diff, "aria-keyshortcuts": "V", "aria-disabled": pending === undefined ? null : "true",
    "data-focus": focus + ":viewed", onchange: event => {
      if (pending) {
        event.target.checked = checked;
        event.target.indeterminate = mixed;
      } else saveFileViewed(view, file, request, event.target.checked, update, ranges);
    } });
  input.indeterminate = mixed;
  return el("label", { class: "diff-viewed", title: ranges ? "Toggle Viewed for displayed changes (V)" : "Toggle Viewed for the full diff (V)",
    "data-checked": checked, "data-mixed": mixed, "aria-busy": pending ? "true" : null },
    input, el("span", { class: "diff-check", "aria-hidden": "true" }, icon("approve", 14, 2.4)), el("span", {}, "Viewed"));
}

async function saveFileViewed(view, file, request, viewed, update, ranges, advance) {
  view.fileViewError = null;
  const body = { path: file.path, fingerprint: file.fingerprint, ...(ranges && { ranges }) };
  const saved = await persistFileViews([file], viewed, { body, update, onError: error => {
    view.fileViewError = { path: file.path, message: error.message };
  } });
  const active = view === codePage ? S.code && S.codeFile === file.path : itemCodeModal === view && view.file === file.path;
  if (saved && active && codeIndex === request.index) advance?.();
}

async function persistFileViews(files, viewed, { endpoint = "file-view", body = { path: files[0].path, fingerprint: files[0].fingerprint },
  update = renderReviewUpdate, onError, scopes } = {}) {
  if (files.some(file => savingFileViews.has(file.path))) return false;
  const index = codeIndex;
  for (const file of files) savingFileViews.set(file.path, { viewed, ranges: scopes?.get(file.path) || body.ranges || null });
  update();
  try {
    await post(endpoint, { ...body, viewed });
    try { await refresh(); } catch {
      // Partial coverage needs the server's merged state on the next poll.
      if (!body.ranges && !scopes) {
        const marks = Object.assign(Object.create(null), review.fileViews);
        const parts = Object.assign(Object.create(null), review.filePartViews);
        for (const file of files) {
          if (viewed) marks[file.path] = file.fingerprint;
          else delete marks[file.path];
          delete parts[file.path];
        }
        review.fileViews = marks;
        review.filePartViews = parts;
      }
    }
    return true;
  } catch (error) {
    if (error.status === 409) {
      await refresh().catch(() => {});
      if (codeIndex === index) refreshCodeFiles(update);
    }
    onError?.(error);
    return false;
  } finally {
    for (const file of files) savingFileViews.delete(file.path);
    renderReviewUpdate();
  }
}

function readCodePosition(root = $("content")) {
  const pane = root.querySelector(".diff-pane");
  return { path: pane?.dataset.path, diff: pane?.scrollTop, lookup: pane?.dataset.lookup, scope: pane?.dataset.scope,
    files: root.querySelector(".code-file-list")?.scrollTop || 0 };
}

function restoreCodePosition(position, root = $("content")) {
  const list = root.querySelector(".code-file-list");
  if (list) list.scrollTop = position.files;
  const pane = root.querySelector(".diff-pane");
  if (!pane) return;
  if (pane.dataset.path === position.path && pane.dataset.lookup === position.lookup && pane.dataset.scope === position.scope) pane.scrollTop = position.diff;
  else {
    const first = pane.dataset.scope === "full" && pane.querySelector(".diff-line[data-linked]");
    if (first) scrollToDiffLine(pane, first);
    revealSelectedCodeFile(list);
  }
}

function revealSelectedCodeFile(list) {
  const active = list?.querySelector('[aria-current="true"]');
  if (!active?.getClientRects().length || active.closest("details:not([open])") || !list.clientHeight) return;
  const bounds = list.getBoundingClientRect();
  const row = active.getBoundingClientRect();
  if (row.top < bounds.top) list.scrollTop += row.top - bounds.top;
  else if (row.bottom > bounds.bottom) list.scrollTop += row.bottom - bounds.bottom;
}

function diffRange(header) {
  const match = /^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@/.exec(header);
  return match && { before: Number(match[1]), beforeCount: Number(match[2] ?? 1), after: Number(match[3]), afterCount: Number(match[4] ?? 1) };
}

function parseCodePatch(diff, linked, exact) {
  const ranges = { before: new Set(), after: new Set() };
  for (const hunk of arr(diff.hunks)) {
    if (!linked?.has(hunk.id) || !hunk.header) continue;
    const range = diffRange(hunk.header);
    if (!range) continue;
    for (const [side, lines] of Object.entries(ranges)) {
      for (let n = range[side]; n < range[side] + range[side + "Count"]; n++) lines.add(n);
    }
  }
  const blocks = [], metadata = [];
  let block, before, after;
  for (const line of diff.patch.replace(/\r?\n$/, "").split(/\r?\n/)) {
    if (line.startsWith("diff --git ")) { block = null; continue; }
    const range = diffRange(line);
    if (range) {
      block = { title: line, range, lines: [] };
      blocks.push(block);
      ({ before, after } = range);
      continue;
    }
    if (!block) {
      if (/^(?:old mode |new mode |GIT binary patch|Binary files )/.test(line)) metadata.push(line);
      continue;
    }
    const mark = line[0] || " ";
    if (mark === "\\") {
      const previous = block.lines.at(-1);
      if (previous) previous.note = line.slice(2);
      continue;
    }
    const old = mark === "+" ? null : before++;
    const next = mark === "-" ? null : after++;
    const side = mark === "-" ? "before" : mark === "+" ? "after" : null;
    const number = side === "before" ? old : next;
    const relevant = side && ranges[side].has(number);
    const exactMatch = side && exact?.some(range => range.side === side && number >= range.start && number <= range.end);
    block.lines.push({ mark, old, next, relevant, exact: exactMatch, text: line.slice(1) });
  }
  return { blocks, metadata };
}

function focusedCodeParts(blocks) {
  const result = [];
  for (const { lines, range } of blocks) {
    const sections = [];
    for (let i = 0; i < lines.length; i++) {
      if (!lines[i].focus) continue;
      const firstChange = i;
      while (i + 1 < lines.length && lines[i + 1].focus) i++;
      let start = firstChange;
      let end = i + 1;
      // Include nearby unchanged lines without pulling in a neighboring change.
      while (start > 0 && firstChange - start < 3 && lines[start - 1].mark === " ") start--;
      while (end - i <= 3 && lines[end]?.mark === " ") end++;
      const previous = sections.at(-1);
      if (previous && start <= previous.end) previous.end = end;
      else sections.push({ start, end });
    }
    let before = range.before + Number(range.beforeCount === 0);
    let after = range.after + Number(range.afterCount === 0);
    let cursor = 0;
    function addPart(end, visible) {
      const excerpt = lines.slice(cursor, end);
      const beforeCount = excerpt.filter(line => line.old !== null).length;
      const afterCount = excerpt.filter(line => line.next !== null).length;
      const part = { range: { before: before - Number(beforeCount === 0), beforeCount,
        after: after - Number(afterCount === 0), afterCount } };
      before += beforeCount;
      after += afterCount;
      cursor = end;
      result.push(part);
      if (!visible) return;
      const changed = excerpt.filter(line => line.focus);
      const added = changed.filter(line => line.mark === "+");
      const numbers = added.length ? added.map(line => line.next) : changed.map(line => line.old);
      const first = numbers[0], last = numbers.at(-1);
      const title = first === last ? "Line " + first : "Lines " + first + "–" + last;
      part.title = added.length ? title : "Before · " + title;
      part.lines = excerpt;
    }
    // Keep hidden change runs as boundaries for expandable context.
    function addHiddenParts(until) {
      while (cursor < until) {
        const unchanged = lines[cursor].mark === " ";
        let end = cursor + 1;
        while (end < until && (lines[end].mark === " ") === unchanged) end++;
        if (unchanged) {
          before += end - cursor;
          after += end - cursor;
          cursor = end;
        } else addPart(end, false);
      }
    }
    for (const { start, end } of sections) {
      addHiddenParts(start);
      addPart(end, true);
    }
    addHiddenParts(lines.length);
  }
  return result;
}

function codeLanguage(path) {
  const name = path.split("/").at(-1).toLowerCase();
  if (name === "dockerfile" || name.startsWith("dockerfile.")) return "docker";
  if (name === "makefile" || name === "gnumakefile") return "make";
  if (name === ".env" || name.startsWith(".env.")) return "dotenv";
  const extension = name.split(".").at(-1);
  return Object.hasOwn(CODE_LANGUAGES, extension) ? CODE_LANGUAGES[extension] : null;
}

function syntaxLines(code, language, highlighter) {
  // Keep large generated hunks and minified code responsive.
  if (!code || code.length > 131072 || code.split("\n").some(line => line.length > 4096)) return null;
  try {
    return highlighter.tokenize(code.replace(/\r\n/g, "\n"), language);
  } catch {
    return null;
  }
}

const matchesSyntaxLine = (tokens, text) => tokens?.map(token => token.content).join("") === text;
const codeSides = [["before", "old"], ["after", "next"]];

function colorLines(lines, side, number, language, highlighter, full) {
  const useFull = full && lines.every(line => matchesSyntaxLine(full[line[number] - 1], line.text));
  const hunk = useFull ? null : syntaxLines(lines.map(line => line.text).join("\n"), language, highlighter);
  for (const [i, line] of lines.entries()) {
    const tokens = useFull ? full[line[number] - 1] : hunk?.[i];
    if (useFull || matchesSyntaxLine(tokens, line.text)) line[side + "Syntax"] = tokens;
  }
}

function diffColors(diff, highlighter, languages) {
  const { blocks } = parseCodePatch(diff);
  const colors = {};
  for (const [side, number] of codeSides) {
    const language = languages[side];
    if (!language) continue;
    const full = syntaxLines(diff[side], language, highlighter);
    const visible = new Map();
    for (const block of blocks) {
      const lines = block.lines.filter(line => line[number] !== null);
      colorLines(lines, side, number, language, highlighter, full);
      for (const line of lines) visible.set(line[number], line[side + "Syntax"]);
    }
    colors[side] = { full, visible };
  }
  return colors;
}

function codeToken({ content, htmlStyle }) {
  if (!htmlStyle || !content.trim()) return content;
  const token = el("span", { class: "syntax-token" }, content);
  for (const [name, value] of Object.entries(htmlStyle)) token.style.setProperty(name, value);
  return token;
}

function diffCell(line, side, discuss) {
  const numbers = side === "before" ? [[side, line?.old]] : side === "after" ?
    [[side, line?.next]] : [["before", line?.old], ["after", line?.next]];
  const useBefore = side === "before" || side === "inline" && line?.mark === "-";
  const tokens = useBefore ? line?.beforeSyntax : line?.afterSyntax;
  const text = line?.parts ?? tokens?.map(codeToken) ?? line?.text;
  return el("div", { class: "diff-cell" + (line ? " mark-" + ({ "+": "add", "-": "del" }[line.mark] || "context") : " mark-empty"),
    "data-viewed": line?.viewed, "data-new-pr-line": line?.newPRLine },
    line?.viewed && el("span", { class: "diff-line-viewed", title: "Viewed" }, icon("approve", 13, 2.4),
      el("span", { class: "visually-hidden" }, useBefore ? "Viewed before line " + line.old : "Viewed after line " + line.next)),
    numbers.map(([which, n]) => {
      const label = "Comment on " + which + " line " + n;
      return n != null && discuss ? el("button", { class: "diff-number code-line-button",
        type: "button", "data-code-side": which, "data-code-line": n, "data-code-label": label,
        "aria-label": label, title: label }, String(n), icon("other", 10, 2.2, { class: "code-gutter-plus" })) :
        el("span", { class: "diff-number", "aria-hidden": "true" }, n == null ? "" : String(n));
    }),
    el("span", { class: "diff-sign" }, line?.mark),
    el("span", { class: "diff-text" }, text, line?.note && el("span", { class: "diff-note" }, line.note)));
}

function diffLine(mode, before, after, discuss) {
  return el("div", { class: "diff-line", "data-linked": before?.focus || after?.focus,
    "data-old": before?.old, "data-next": (mode === "split" ? after : before)?.next }, mode === "split"
    ? [diffCell(before, "before", discuss), diffCell(after, "after", discuss)] : diffCell(before, "inline", discuss));
}

function diffLines(lines, mode, discuss = false) {
  if (mode === "inline") return lines.map(line => diffLine(mode, line, null, discuss));
  const rows = [];
  let removed = [], added = [];
  function flush() {
    for (let i = 0; i < Math.max(removed.length, added.length); i++) rows.push(diffLine(mode, removed[i], added[i], discuss));
    removed = [];
    added = [];
  }
  for (const line of lines) {
    if (line.mark === "-") removed.push(line);
    else if (line.mark === "+") added.push(line);
    else {
      flush();
      rows.push(diffLine(mode, line, line, discuss));
    }
  }
  flush();
  return rows;
}

function scrollToDiffLine(pane, target, inset = 0) {
  pane.scrollTop += target.getBoundingClientRect().top - pane.getBoundingClientRect().top - inset;
}

function contextGaps(file, diff, blocks) {
  if (!blocks.length || !["M", "R", "C"].includes(file.status)) return [];
  const gaps = [];
  let before = 1, after = 1;
  function gap(count, edge) {
    return count === null || count > 0 ? { before, after, count, edge, leading: [], trailing: [] } : null;
  }
  for (const [index, block] of blocks.entries()) {
    const range = block.range;
    const startBefore = range.before + (range.beforeCount === 0 ? 1 : 0);
    const startAfter = range.after + (range.afterCount === 0 ? 1 : 0);
    const count = startBefore - before;
    gaps.push(count === startAfter - after ? gap(count, index ? "middle" : "start") : null);
    before = startBefore + range.beforeCount;
    after = startAfter + range.afterCount;
  }
  const countLines = text => typeof text === "string" ? text.split("\n").length - Number(text.endsWith("\n")) : null;
  const beforeTotal = countLines(diff.before);
  const afterTotal = countLines(diff.after);
  const tail = afterTotal !== null ? afterTotal - after + 1 : beforeTotal !== null ? beforeTotal - before + 1 : null;
  gaps.push(gap(tail, "end"));
  return gaps;
}

function renderContextGap(file, request, gap, mode, pane, nextHeading) {
  if (!gap) return null;
  const section = el("div", { class: "diff-gap" });
  const remaining = () => gap.count === null ? null : gap.count - gap.leading.length - gap.trailing.length;
  function paint(restore) {
    const left = remaining();
    // Expanded rows next to the hunk already show the transition in line numbers.
    if (nextHeading) nextHeading.hidden = left === 0 || gap.trailing.length > 0;
    const count = Math.min(50, left ?? 50);
    const unit = count === 1 ? " line" : " lines";
    const make = (direction, label) => btn([icon("down", 12, 1.8), label], event => expand(direction, event.currentTarget), {
      class: "diff-expand", "data-direction": direction, "aria-disabled": gap.loading ? "true" : null
    });
    const above = "Show " + count + unit + " above";
    const below = "Show " + count + unit + " below";
    const controls = left === 0 ? null : el("div", { class: "diff-gap-controls" },
      gap.directions ? gap.directions.map(direction => make(direction, direction === "up" ? above : below))
        : gap.edge === "start" ? make("up", above) : gap.edge === "end" ? make("down", below)
        : left <= 50 ? make("down", "Show " + count + " unchanged" + unit) : [make("down", below), make("up", above)],
      gap.error && el("span", { class: "diff-gap-error", role: "status" }, "Couldn’t load context. Try again."));
    section.setAttribute("aria-busy", String(Boolean(gap.loading)));
    fill(section, diffLines(gap.leading, mode), controls, diffLines(gap.trailing, mode));
    if (restore) (section.querySelector('[data-direction="' + restore + '"]') || pane).focus({ preventScroll: true });
  }
  async function expand(direction, trigger) {
    if (gap.loading || remaining() === 0) return;
    const count = Math.min(50, remaining() ?? 50);
    const offset = direction === "up" ? gap.count - gap.trailing.length - count : gap.leading.length;
    gap.loading = true;
    gap.error = false;
    section.setAttribute("aria-busy", "true");
    for (const button of section.querySelectorAll(".diff-expand")) button.setAttribute("aria-disabled", "true");
    try {
      const { lines, more } = await fetchDiffContext(request.index, file.path, gap.before + offset, gap.after + offset, count);
      if (gap.count !== null && lines.length !== count) throw new Error("Diff context changed");
      const context = lines.map((text, i) => ({ mark: " ", text, old: gap.before + offset + i, next: gap.after + offset + i }));
      if (request.highlighter) for (const [side, number] of codeSides) {
        const language = request.languages[side];
        if (language) colorLines(context, side, number, language, request.highlighter, request.colors?.[side]?.full);
      }
      if (direction === "up") gap.trailing.unshift(...context);
      else gap.leading.push(...context);
      if (gap.count === null && !more) gap.count = gap.leading.length;
    } catch {
      gap.error = true;
    } finally {
      gap.loading = false;
      gap.paint(document.activeElement === trigger ? direction : null);
    }
  }
  gap.paint = paint;
  paint();
  return section;
}

function comparisonHeading(file, focus, layout, navigation, actions, error, waiting) {
  const changed = fileViewStatus(file) === "changed";
  const status = (FILE_STATUS[file.status] || "Changed") + (file.oldPath ? " from " + file.oldPath : "");
  return el("div", { class: "diff-head" }, el("div", { class: "diff-file-heading" },
    el("h2", { class: "mono", tabindex: "-1", title: file.path, "data-focus": focus + ":diff-title" }, file.path),
    el("p", { title: status + (changed ? " · " + FILE_VIEW_LABEL.changed : "") }, status,
      changed && el("span", { class: "diff-changed-since" }, icon("clock", 12, 1.8), FILE_VIEW_LABEL.changed))),
    el("div", { class: "diff-layout-tools", inert: waiting }, layout),
    el("div", { class: "diff-file-actions" }, navigation, actions),
    error && el("p", { class: "file-view-error", role: "alert" }, error));
}

function imageComparison(file, request, alternate, header) {
  const { index, diff } = request;
  const positions = request.imagePositions ??= { swipe: 50, onion: 50 };
  const sides = [["before", "Before"], ["after", "After"]].filter(([key]) => diff.images[key]);
  const captions = el("div", { class: "image-diff-captions" });
  const layers = el("div", { class: "image-diff-layers" });
  const stage = el("div", { class: "image-diff-stage" }, layers, el("span", { class: "image-diff-divider", "aria-hidden": "true" }));
  const range = el("input", { type: "range", min: 0, max: 100, "data-focus": "diff:image:range",
    oninput: () => setPosition(Number(range.value)) });
  const label = el("span");
  const slider = el("label", { class: "image-diff-slider", hidden: true }, label, range);
  const pane = el("div", { class: "diff-pane image-diff", "data-path": file.path, "data-single": sides.length === 1,
    tabindex: "0", "aria-label": "Image comparison for " + file.path, role: "region" }, captions, stage, slider);
  const modes = sides.length === 2 ? [["pair", "Side by side"], ["swipe", "Swipe"], ["onion", "Onion skin"]].map(([mode, name]) =>
    btn(name, () => { request.imageMode = mode; paint(); },
      { class: "seg", "data-mode": mode, "data-focus": "diff:image:" + mode })) : [];
  const loaded = [];
  function setPosition(value) {
    const mode = pane.dataset.mode;
    positions[mode] = value;
    range.value = value;
    stage.style.setProperty("--image-position", value + "%");
    stage.style.setProperty("--image-opacity", value / 100);
  }
  function paint() {
    const ready = loaded.length === 2;
    const mode = ready ? request.imageMode || "pair" : "pair";
    pane.dataset.mode = mode;
    pane.toggleAttribute("data-overlay", mode !== "pair");
    for (const button of modes) {
      button.disabled = !ready && button.dataset.mode !== "pair";
      button.setAttribute("aria-pressed", String(button.dataset.mode === mode));
    }
    slider.hidden = mode === "pair";
    if (mode !== "pair") {
      label.textContent = mode === "swipe" ? "Divider" : "After opacity";
      setPosition(positions[mode]);
    }
  }
  for (const [side, name] of sides) {
    const dimensions = el("span", { class: "image-diff-dimensions" });
    captions.append(el("div", { class: "image-diff-caption", "data-side": side }, el("strong", {}, name), dimensions));
    const query = new URLSearchParams({ base: index.base, head: index.head, file: file.path, image: side });
    const pending = el("span", { class: "image-diff-message", role: "status" }, "Loading preview…");
    const img = el("img", { alt: name + " version of " + (side === "before" && file.oldPath || file.path),
      draggable: "false", hidden: true });
    const preview = el("div", { class: "image-diff-side", "data-side": side }, pending, img);
    layers.append(preview);
    const unavailable = () => {
      pending.textContent = "Preview unavailable";
      pending.classList.add("problem-text");
      img.hidden = true;
    };
    img.addEventListener("error", unavailable);
    img.addEventListener("load", () => {
      if (!img.naturalWidth || !img.naturalHeight) { unavailable(); return; }
      pending.remove();
      img.hidden = false;
      dimensions.textContent = img.naturalWidth + " × " + img.naturalHeight;
      loaded.push(img);
      if (loaded.length === 2) {
        const width = Math.max(...loaded.map(image => image.naturalWidth));
        const height = Math.max(...loaded.map(image => image.naturalHeight));
        stage.style.setProperty("--image-width", width + "px");
        stage.style.setProperty("--image-ratio", width / height);
        for (const image of loaded) image.style.setProperty("--image-scale", image.naturalWidth / width);
        paint();
      }
    });
    img.src = reviewResource("changes?" + query);
  }
  const drag = event => {
    const bounds = stage.getBoundingClientRect();
    setPosition(Math.round(clamp((event.clientX - bounds.left) / bounds.width) * 100));
  };
  stage.addEventListener("pointerdown", event => {
    if (pane.dataset.mode !== "swipe" || event.button !== 0 || !event.isPrimary) return;
    stage.setPointerCapture(event.pointerId);
    drag(event);
  });
  stage.addEventListener("pointermove", event => {
    if (pane.dataset.mode === "swipe" && stage.hasPointerCapture(event.pointerId)) drag(event);
  });
  paint();
  return el("section", { class: "code-comparison", "aria-label": "File comparison" },
    header(null, modes.length && el("div", { class: "tabs", role: "group", "aria-label": "Image comparison mode" }, modes), alternate), pane);
}

function displayedChangeRanges(excerpts) {
  const ranges = [];
  // Match the server's range order so scoped and direct marks share pending state.
  for (const [side, number] of codeSides.toReversed()) {
    let last;
    for (const block of excerpts) for (const line of block.lines) {
      if (!line.focus || line.mark !== (side === "before" ? "-" : "+")) continue;
      const current = line[number];
      if (last && last.end + 1 === current) last.end = current;
      else {
        last = { side, start: current, end: current };
        ranges.push(last);
      }
    }
  }
  return ranges;
}

function markViewedDiffLines(blocks, full, ranges) {
  for (const [side, number] of codeSides) {
    const marked = ranges.filter(range => range.side === side);
    const change = side === "before" ? "-" : "+";
    let index = 0;
    for (const block of blocks) for (const line of block.lines) {
      if (line.mark !== change) continue;
      const current = line[number];
      while (marked[index]?.end < current) index++;
      line.viewed = full || Boolean(marked[index] && marked[index].start <= current);
    }
  }
}

function diffReviewProgress(blocks) {
  let total = 0, viewed = 0;
  for (const block of blocks) for (const line of block.lines) {
    if (line.mark !== "+" && line.mark !== "-") continue;
    total++;
    if (line.viewed) viewed++;
  }
  return { total, viewed };
}

function jumpToUnviewedChange(pane, status) {
  const unviewed = ".diff-cell:is(.mark-add, .mark-del):not([data-viewed])";
  const starts = [...pane.querySelectorAll(".diff-line")].filter(row =>
    row.querySelector(unviewed) && !row.previousElementSibling?.querySelector(unviewed));
  if (!starts.length) return;
  const current = pane.querySelector(".diff-line[data-jump-target]");
  const index = starts.indexOf(current);
  const top = pane.getBoundingClientRect().top;
  const target = index >= 0 ? starts[(index + 1) % starts.length]
    : starts.find(row => row.getBoundingClientRect().top >= top - 1) || starts[0];
  current?.removeAttribute("data-jump-target");
  target.setAttribute("data-jump-target", "");
  const sides = [target.dataset.old && target.querySelector(unviewed + ".mark-del") && "before line " + target.dataset.old,
    target.dataset.next && target.querySelector(unviewed + ".mark-add") && "after line " + target.dataset.next].filter(Boolean);
  status.textContent = "Unviewed change at " + sides.join(" and ");
  scrollToDiffLine(pane, target, Math.min(100, pane.clientHeight / 4));
}

function confirmExactLines(trigger, run) {
  const dialog = el("dialog", { class: "line-lookup-dialog", "aria-labelledby": "line-lookup-title",
    "aria-describedby": "line-lookup-description" });
  const cancel = btn("Cancel", () => dialog.close(), { autofocus: true });
  const confirm = btn("Find exact lines", () => {
    dialog.close();
    run();
  }, { class: "btn yellow" });
  fill(dialog, el("header", { class: "dialog-header" }, el("h2", { id: "line-lookup-title" }, "Find exact lines?"),
    closeDialogButton(dialog, { autofocus: false })),
    el("p", { id: "line-lookup-description" }, "Your AI agent will read this item and the file’s diff to find the changed lines that matter."),
    el("div", { class: "review-dialog-actions" }, cancel, confirm));
  dialog.addEventListener("close", () => {
    dialog.remove();
    if (document.activeElement === document.body) restoreDialogFocus(trigger);
  }, { once: true });
  dismissOnBackdrop(dialog);
  document.body.append(dialog);
  dialog.showModal();
}

function codeComparison(file, request, card, alternate, header, update) {
  const { diff, colors } = request;
  const lookup = card && arr(review.lineLookups).findLast(entry => entry.card === card.id && entry.revision === card.revision &&
    entry.path === file.path && entry.fingerprint === file.fingerprint &&
    (entry.result || entry.commits.mergeBase === request.index.base && entry.commits.head === request.index.head));
  const exact = lookup?.result?.ranges;
  const { blocks, metadata } = parseCodePatch(diff, card && new Set(arr(card.hunks)), exact);
  const itemScope = Boolean(card && blocks.length);
  const hasRelevant = itemScope && blocks.some(block => block.lines.some(line => line.relevant));
  const hasExact = itemScope && exact?.length > 0 && blocks.some(block => block.lines.some(line => line.exact));
  const scopes = [
    ["full", "Full diff", true],
    ["relevant", "Relevant blocks", hasRelevant, "This item has no linked blocks in this file."],
    ["exact", "Exact lines", hasExact, lookup?.result ? "No exact lines found." : "Exact lines are unavailable for this diff."]
  ];
  const firstView = !request.scopeInitialized;
  request.scopeInitialized = true;
  if (firstView && hasRelevant && request.preferredScope === "relevant") request.scope = "relevant";
  if (hasExact && request.exactLookup !== lookup.id) {
    request.exactLookup = lookup.id;
    if (!firstView || request.scope !== "relevant") request.scope = "exact";
  }
  const defaultScope = hasExact ? "exact" : hasRelevant ? "relevant" : "full";
  const selectedScope = scopes.some(([name, , available]) => available && name === request.scope) ? request.scope : defaultScope;
  const focused = selectedScope !== "full";
  const highlight = focused ? selectedScope : defaultScope;
  let hiddenLines = 0;
  for (const block of blocks) for (const line of block.lines) {
    line.focus = line[highlight];
    if (focused && !line.focus && (line.mark === "+" || line.mark === "-")) hiddenLines++;
  }
  const hiddenDetails = focused && metadata.length > 0;
  const hasHiddenChanges = hiddenLines > 0 || hiddenDetails;
  const parts = focused ? focusedCodeParts(blocks) : blocks;
  const excerpts = focused ? parts.filter(part => part.lines) : blocks;
  const viewedRanges = focused ? displayedChangeRanges(excerpts) : null;
  let visibleGaps;
  if (focused) {
    const contexts = request.focusedContexts ??= new Map();
    const key = selectedScope === "exact" ? lookup.id : JSON.stringify(card.hunks || []);
    if (!contexts.has(key)) {
      contexts.set(key, contextGaps(file, diff, parts).map((gap, i) => {
        const directions = [parts[i - 1]?.lines && "down", parts[i]?.lines && "up"].filter(Boolean);
        return gap && directions.length ? { ...gap, directions } : null;
      }));
    }
    visibleGaps = contexts.get(key);
  } else {
    visibleGaps = request.gaps ??= contextGaps(file, diff, blocks);
  }
  const fileState = fileViewStatus(file);
  const part = fileState === "partial" ? review.filePartViews[file.path] : null;
  if (fileState === "viewed" || part) markViewedDiffLines(blocks, fileState === "viewed", arr(part?.ranges));
  const { total, viewed } = diffReviewProgress(excerpts);
  const viewedLabel = file.fingerprint && total > 0 && el("span", { class: "diff-viewed-key" },
    icon("approve", 13, 2.4), viewed + " of " + total + (total === 1 ? " changed line viewed" : " changed lines viewed"));
  if (colors) {
    for (const block of blocks) for (const line of block.lines) {
      line.beforeSyntax = colors.before?.visible.get(line.old);
      line.afterSyntax = colors.after?.visible.get(line.next);
    }
  }
  const pane = el("div", { class: "diff-pane scroll mono", "data-path": file.path, "data-lookup": hasExact && lookup.id,
    "data-review-marks": Boolean(viewedLabel),
    tabindex: "0", "aria-label": "Diff for " + file.path, role: "region" });
  const columns = el("div", { class: "diff-columns", "aria-hidden": "true" }, el("span", {}, "Before"), el("span", {}, "After"));
  const choose = mode => {
    codePreference = mode;
    try { localStorage.setItem("vire-code-layout", mode); } catch { /* Optional browser storage. */ }
    paint(mode);
  };
  const modes = [["inline", "Inline"], ["split", "Side by side"]].map(([mode, label]) =>
    btn(label, () => choose(mode), { class: "seg", "data-focus": "diff:mode:" + mode, "data-mode": mode }));
  const waiting = lookup && !lookup.result;
  const canRequest = itemScope && card.change !== "pending" && card.change !== "removed" && file.fingerprint && !lookup && !request.findingLines;
  async function findLines() {
    request.findingLines = true;
    request.lineError = null;
    update();
    try {
      await post("find-lines", { card: card.id, revision: card.revision, path: file.path, fingerprint: file.fingerprint });
      await refresh();
    } catch (error) {
      request.lineError = error.message;
    } finally {
      request.findingLines = false;
      update();
    }
  }
  const scopeSwitch = itemScope && el("div", { class: "tabs diff-scope-tabs", role: "group", "aria-label": "Diff scope" },
    scopes.map(([name, label, available, hint]) => {
      const opensConfirmation = name === "exact" && canRequest;
      const busy = name === "exact" && Boolean(waiting || request.findingLines);
      return btn(label, event => {
        if (opensConfirmation) confirmExactLines(event.currentTarget, findLines);
        else if (available && name !== selectedScope) {
          request.scope = name;
          update();
        }
      }, { class: "seg", "data-focus": "diff:scope:" + name, "aria-pressed": String(name === selectedScope),
        "data-filtered": name === selectedScope && hasHiddenChanges,
        "aria-haspopup": opensConfirmation ? "dialog" : null, "aria-disabled": busy ? "true" : null,
        disabled: !available && !opensConfirmation && !busy,
        title: opensConfirmation ? "Ask your AI agent to find exact lines" : busy ? "Exact lines requested" : !available && hint });
    }));
  const hiddenLabel = hiddenLines > 0 ? hiddenLines + (hiddenLines === 1 ? " changed line hidden" : " changed lines hidden")
    : hiddenDetails ? "File details hidden" : null;
  const jumpStatus = el("span", { class: "visually-hidden", role: "status" });
  const nextChange = viewedLabel && viewed < total && btn(["Next unviewed change", icon("down", 13, 2.2)],
    () => jumpToUnviewedChange(pane, jumpStatus), { class: "btn diff-next-change", "data-focus": "diff:next-unviewed" });
  const addLineComment = file.fingerprint && blocks.length ? codeCommentEntry(pane) : null;
  const scope = (itemScope || viewedLabel || addLineComment) && el("div", { class: "diff-scope" },
    itemScope && el("div", { class: "diff-scope-info" }, scopeSwitch, el("span", { class: "diff-scope-hidden", role: "status" }, hiddenLabel)),
    viewedLabel && el("div", { class: "diff-scope-info" }, viewedLabel, nextChange, nextChange && jumpStatus),
    addLineComment);
  const linePrompt = waiting && agentConnectionPrompt({ lines: true });
  const lineStatus = request.lineError || lookup?.result?.reason ||
    (waiting && !linePrompt && (agentState.answering === lookup.id ? "Finding exact lines…" : "Waiting for the agent to find exact lines."));
  const assistance = (linePrompt || lineStatus) && el("aside", { class: "diff-line-assist" }, linePrompt,
    lineStatus && el("p", { role: request.lineError ? "alert" : "status", class: request.lineError ? "problem-text" : null }, lineStatus));
  const summary = el("div", { class: "diff-summary" }, metadata.map(line => el("div", {},
    /^(?:GIT binary patch|Binary files )/.test(line) ? "Binary file changed" : line)),
    !blocks.length && !metadata.length && (file.oldPath ? "File path changed" : "No text changes"),
    (fileState === "viewed" || part?.metadata) && el("span", { class: "diff-viewed-key" }, icon("approve", 13, 2.4), "Viewed"));
  let currentMode;
  function paint(mode) {
    if (mode === currentMode) return;
    const top = pane.getBoundingClientRect().top;
    const section = pane.scrollTop && [...pane.querySelectorAll(".diff-block, .diff-gap")].find(block => block.getBoundingClientRect().bottom > top);
    const first = section && [...section.querySelectorAll(".diff-line")].find(row => row.getBoundingClientRect().bottom > top);
    const anchor = first && (first.dataset.old ? '[data-old="' + first.dataset.old + '"]' : '[data-next="' + first.dataset.next + '"]');
    currentMode = mode;
    pane.dataset.mode = mode;
    pane.dataset.scope = selectedScope;
    columns.hidden = mode !== "split" || !blocks.length;
    for (const button of modes) button.setAttribute("aria-pressed", String(button.dataset.mode === mode));
    fill(pane, !focused && (metadata.length || !blocks.length) && summary,
      parts.map((block, i) => {
        const heading = block.lines && el("h3", { class: "diff-hunk" }, block.title);
        return [renderContextGap(file, request, visibleGaps[i], mode, pane, !focused && heading),
          heading && el("section", { class: "diff-block" }, heading, diffLines(block.lines, mode, Boolean(file.fingerprint)))];
      }),
      renderContextGap(file, request, visibleGaps.at(-1), mode, pane));
    pane.scrollTop = 0;
    const target = anchor && pane.querySelector(anchor);
    if (target) scrollToDiffLine(pane, target);
    pane.dispatchEvent(new Event("code-rows"));
  }
  pane.addEventListener("code-layout", () => paint(codeLayout()));
  paint(codeLayout());
  if (file.fingerprint) wireCodeThreads(pane, file, request);
  return el("section", { class: "code-comparison", "aria-label": "File comparison" },
    header(viewedRanges, el("div", { class: "tabs", role: "group", "aria-label": "Diff layout" }, modes), alternate), scope, assistance, columns, pane);
}

codeWidth.addEventListener("change", () => document.querySelectorAll(".diff-pane").forEach(pane => pane.dispatchEvent(new Event("code-layout"))));
function updateFileViews() {
  document.querySelectorAll(".code-file-panel, .source-files").forEach(panel => panel.dispatchEvent(new Event("fileviewchange")));
}
window.addEventListener("storage", event => {
  if (event.key === FILE_VIEW_KEY) fileView = event.newValue === "list" ? "list" : "tree";
  else {
    const state = event.key && [...folderStates.values()].find(folders => folders.key === event.key);
    if (!state) return;
    state.collapsed = savedFolders(event.newValue);
  }
  updateFileViews();
});
