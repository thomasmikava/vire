"use strict";

const codeWidth = window.matchMedia("(max-width: 860px)");
const FILE_VIEW_KEY = "vire-file-view";
const reviewID = location.pathname.match(/\/review\/([a-f0-9]{64})\/$/)?.[1];
const FOLDERS_KEY = reviewID && "vire-collapsed-folders:" + reviewID;
const fileOrder = new Intl.Collator(undefined, { numeric: true });
const FILE_STATUS = { A: "Added", D: "Deleted", M: "Modified", R: "Renamed", C: "Copied", T: "Type changed" };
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
const codePage = { query: "", request: null };
const folderStates = new Map();
let codeIndex, codePreference, codeOrigin, itemCodeModal, syntaxBundle;
let fileView = "tree";

try {
  codePreference = localStorage.getItem("vire-code-layout");
  if (localStorage.getItem(FILE_VIEW_KEY) === "list") fileView = "list";
} catch { /* Optional browser storage. */ }
const codeLayout = () => codePreference === "inline" || codePreference === "split" ? codePreference : codeWidth.matches ? "inline" : "split";

async function fetchSource(index, file) {
  const query = new URLSearchParams({ base: index.base, head: index.head });
  if (file !== undefined) query.set("file", file);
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
  const index = codeIndex = { base, head, working, files: null, error: false };
  if (base && head) loadCodeIndex(index);
  else index.error = true;
}

function syncCodeIndex() {
  if (staticReview) return;
  const { mergeBase: base, head } = review.commits || {};
  if (!codeIndex || codeIndex.base !== base || codeIndex.head !== head) prepareCodeIndex(base, head);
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
  const folders = folderState("source:" + card.id);
  const list = el("ul", { class: "source-files mono", onfileviewchange: paint });
  function fileRow(file, label, depth) {
    const { path } = file;
    const style = depth === undefined ? null : { paddingInlineStart: fileIndent(depth, 30) };
    const name = [fileStatusBadge(file.status), el("span", {}, label)];
    const button = clickable.has(path) ? btn([...name, icon("right", 15, 1.8)],
      event => openItemCodeModal(event.currentTarget, card.id, path),
      { class: "source-link", style, title: path, "aria-label": fileStatusLabel(file), "aria-haspopup": "dialog",
        "aria-controls": "item-code-dialog", "data-focus": "code:file:" + path }) : el("span", { class: "source-path", style, title: path }, name);
    return el("li", {}, button);
  }
  function paint() {
    list.dataset.view = fileView;
    fill(list, fileView === "tree" ? fileTreeRows(files, fileRow, folders) : files.map(file => fileRow(file, file.path)));
  }
  paint();
  return { list, menu: fileViewMenu("details:files") };
}

function openCodePage(scope, file = null) {
  if (S.code === scope && (!file || S.codeFile === file)) return;
  if (!S.code) {
    codeOrigin = { item: S.view, top: $("main").scrollTop, page: window.scrollY, focus: document.activeElement?.dataset.focus };
    if (codeIndex?.working) prepareCodeIndex(codeIndex.base, codeIndex.head, true);
  }
  if (S.code !== scope) Object.assign(codePage, { query: "", filesOpen: false });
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
  const origin = codeOrigin?.item === S.view ? codeOrigin : null;
  if (origin) {
    $("main").scrollTop = origin.top;
    window.scrollTo(0, origin.page);
  }
  const trigger = origin?.focus && document.querySelector('[data-focus="' + CSS.escape(origin.focus) + '"]');
  (trigger || $("content")).focus({ preventScroll: true });
}

async function loadCodeFile(view, index, selected, update) {
  const file = selected.path;
  const request = view.request = { index, file };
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
  const selection = codeSelection(card, S.codeFile);
  if (selection.files) S.codeFile = selection.selected?.path || null;
  const select = path => {
    if (S.codeFile === path) return;
    S.codeFile = path;
    render("pushState");
  };
  const heading = el("header", { class: "code-head" }, el("div", { class: "code-heading" },
    el("h1", { id: "code-title", tabindex: "-1", "data-focus": "code-title" }, card ? "Item source files" : "Changed files"),
    (card || codeIndex.working) && el("p", {}, [card?.title, codeIndex.working && "Working tree"].filter(Boolean).join(" · "))),
    codeIndex.working && btn("Refresh files", () => refreshCodeFiles(render), { "data-focus": "code:refresh" }),
    card && btn("All changed files", () => openCodePage("all", S.codeFile), { "data-focus": "code:all" }),
    btn(item ? "Back to item" : "Back to summary", returnFromCodePage));
  return el("section", { class: "code-page-body", "aria-labelledby": "code-title" }, heading,
    renderCodeWorkspace(codePage, card, selection, select, () => { if (S.code) render(); }, "diff:page"));
}

function openItemCodeModal(trigger, card, file) {
  const dialog = $("item-code-dialog");
  const view = itemCodeModal = { card, file, query: "", request: null };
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
  const close = closeDialogButton(dialog, { "data-focus": "diff:modal:close" });
  fill(dialog, el("header", { class: "dialog-header" }, el("div", { class: "code-heading" },
    el("h2", { id: "item-code-title" }, "Item source files"), el("p", {}, card.title)), close),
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
  return { files, selected: files?.find(file => file.path === path) || files?.[0] };
}

function refreshCodeFiles(update) {
  prepareCodeIndex(codeIndex.base, codeIndex.head, codeIndex.working);
  update();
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
    class: "btn icon file-view-trigger", "aria-label": "File view options", title: "File view options",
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

function fileTreeRows(files, fileRow, folders, searching = false) {
  const root = { folders: new Map(), files: [] };
  const collapsedFolders = folders.collapsed;
  for (const file of files.slice().sort((a, b) => fileOrder.compare(a.path, b.path))) {
    let node = root;
    for (const segment of file.path.split("/").slice(0, -1)) {
      if (!node.folders.has(segment)) node.folders.set(segment, { folders: new Map(), files: [] });
      node = node.folders.get(segment);
    }
    node.files.push(file);
  }
  function rows(node, parent, depth) {
    const directories = Array.from(node.folders, ([name, child]) => {
      let path = parent ? parent + "/" + name : name;
      // Combine consecutive directories with only one child to keep long paths readable.
      while (!child.files.length && child.folders.size === 1 && (searching || !collapsedFolders.has(path))) {
        const [segment, next] = child.folders.entries().next().value;
        name += "/" + segment;
        path += "/" + segment;
        child = next;
      }
      const summary = el("summary", { class: "file-folder", title: path,
        style: { paddingInlineStart: fileIndent(depth, 12) }, onclick: () => {
          if (!searching) saveFolderChoice(folders, path, !directory.open, directory);
        } }, icon("right", 12, 1.8), icon("folder", 16, 1.5), el("span", { class: "mono" }, name));
      const directory = el("details", { open: searching || !collapsedFolders.has(path), "data-file-folder": searching ? null : path,
        "data-file-folder-scope": folders.scope },
        summary, el("ul", {}, rows(child, path, depth + 1)));
      return el("li", {}, directory);
    });
    return [...directories, ...node.files.map(file => fileRow(file, file.path.split("/").at(-1), depth))];
  }
  return rows(root, "", 0);
}

function codeFileNavigator(view, files, selected, select, focus) {
  const folders = folderState("review");
  const results = el("ul", {});
  const empty = el("p", { class: "file-search-empty", role: "status" }, "No matching files.");
  const list = el("div", { class: "code-file-list scroll", id: focus + ":files" }, results, empty);
  const toggle = btn(["Files", icon("down", 12, 1.8)], () => {
    setFilesOpen(!view.filesOpen);
    if (view.filesOpen) revealSelectedCodeFile(list);
  }, { class: "btn file-list-toggle", "aria-controls": list.id, "data-focus": focus + ":picker" });
  const search = el("input", { type: "search", value: view.query, placeholder: "Search files", "aria-label": "Search files",
    "data-focus": focus + ":search", oninput: event => {
      view.query = event.target.value;
      filter();
      if (codeWidth.matches && view.query.trim()) setFilesOpen(true);
      list.scrollTop = 0;
    }, onkeydown: event => {
      if (event.key === "Enter" && !event.isComposing && matches.length) {
        event.preventDefault();
        pick(matches[0].path);
      }
    } });
  const menu = fileViewMenu(focus, () => {
    if (codeWidth.matches) setFilesOpen(true);
  });
  const panel = el("section", { class: "code-file-panel", "aria-label": "Files", onfileviewchange: () => {
    filter();
    revealSelectedCodeFile(list);
  } }, el("div", { class: "code-file-toolbar" },
    el("label", { class: "code-file-search" }, icon("search", 16, 1.65), search), menu, toggle), list);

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
    return el("li", {}, btn([
      fileStatusBadge(file.status),
      el("span", { class: "file-path mono" }, label)], () => pick(file.path),
    { class: "diff-file", style, title: file.path, "aria-label": fileStatusLabel(file),
      "aria-current": file === selected ? "true" : null, "data-focus": focus + ":file:" + file.path }));
  }
  let matches;
  function filter() {
    const terms = view.query.toLowerCase().trim().split(/\s+/).filter(Boolean);
    matches = files.filter(file => {
      const path = (file.path + " " + (file.oldPath || "")).toLowerCase();
      return terms.every(term => path.includes(term));
    });
    list.dataset.view = fileView;
    fill(results, fileView === "tree" ? fileTreeRows(matches, fileRow, folders, terms.length > 0) : matches.map(file => fileRow(file, file.path)));
    empty.hidden = matches.length > 0;
  }
  setFilesOpen(Boolean(view.filesOpen));
  filter();
  return panel;
}

function renderCodeWorkspace(view, card, { files, selected }, select, update, focus) {
  if (selected && (view.request?.index !== codeIndex || view.request.file !== selected.path)) loadCodeFile(view, codeIndex, selected, update);
  const retry = run => btn("Try again", run, { "data-focus": focus + ":retry" });
  const message = (text, action) => el("div", { class: "diff-message", role: "status" }, el("p", {}, text), action);
  const request = view.request;
  let contents;
  if (codeIndex.error) contents = message("Vire could not load the changed files.", codeIndex.head && retry(() => refreshCodeFiles(update)));
  else if (!files) contents = message("Loading changed files…");
  else if (!selected) contents = message(card ? "This item has no linked changes in this round." : codeIndex.working ? "The working tree has no changed files." : "This round has no changed files.");
  else if (request.error) contents = message("Vire could not load this file comparison.", retry(() => {
    loadCodeFile(view, codeIndex, selected, update);
    update();
  }));
  else if (!request.diff) contents = message("Loading file comparison…");
  else {
    const image = request.diff.images;
    const alternate = image && request.diff.hunks?.some(hunk => hunk.header) &&
      btn(request.imageText ? "Image preview" : "Text diff", () => { request.imageText = !request.imageText; update(); },
        { "data-focus": "diff:image:toggle" });
    contents = image && !request.imageText ? imageComparison(selected, request, alternate) :
      codeComparison(selected, request, new Set(arr(card?.hunks)), alternate);
  }

  return selected ? el("div", { class: "code-workspace" }, codeFileNavigator(view, files, selected, select, focus), contents) : contents;
}

function readCodePosition(root = $("content")) {
  const pane = root.querySelector(".diff-pane");
  return { path: pane?.dataset.path, diff: pane?.scrollTop,
    files: root.querySelector(".code-file-list")?.scrollTop || 0 };
}

function restoreCodePosition(position, root = $("content")) {
  const list = root.querySelector(".code-file-list");
  if (list) list.scrollTop = position.files;
  const pane = root.querySelector(".diff-pane");
  if (!pane) return;
  if (pane.dataset.path === position.path) pane.scrollTop = position.diff;
  else {
    const first = pane.querySelector(".diff-line[data-linked]");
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

function parseCodePatch(diff, linked) {
  const ranges = { before: new Set(), after: new Set() };
  for (const hunk of arr(diff.hunks)) {
    if (!linked.has(hunk.id) || !hunk.header) continue;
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
    const focus = (mark === "-" && ranges.before.has(old)) || (mark === "+" && ranges.after.has(next));
    block.lines.push({ mark, old, next, focus, text: line.slice(1) });
  }
  return { blocks, metadata };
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
  const { blocks } = parseCodePatch(diff, new Set());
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

function diffCell(line, side) {
  const numbers = side === "before" ? [line?.old] : side === "after" ? [line?.next] : [line?.old, line?.next];
  const useBefore = side === "before" || side === "inline" && line?.mark === "-";
  const tokens = useBefore ? line?.beforeSyntax : line?.afterSyntax;
  const text = tokens?.map(codeToken) ?? line?.text;
  return el("div", { class: "diff-cell" + (line ? " mark-" + ({ "+": "add", "-": "del" }[line.mark] || "context") : " mark-empty") },
    numbers.map(n => el("span", { class: "diff-number", "aria-hidden": "true" }, n == null ? "" : String(n))),
    el("span", { class: "diff-sign" }, line?.mark),
    el("span", { class: "diff-text" }, text, line?.note && el("span", { class: "diff-note" }, line.note)));
}

function diffLine(mode, before, after) {
  return el("div", { class: "diff-line", "data-linked": before?.focus || after?.focus,
    "data-old": before?.old, "data-next": (mode === "split" ? after : before)?.next }, mode === "split"
    ? [diffCell(before, "before"), diffCell(after, "after")] : diffCell(before, "inline"));
}

function diffLines(lines, mode) {
  if (mode === "inline") return lines.map(line => diffLine(mode, line));
  const rows = [];
  let removed = [], added = [];
  function flush() {
    for (let i = 0; i < Math.max(removed.length, added.length); i++) rows.push(diffLine(mode, removed[i], added[i]));
    removed = [];
    added = [];
  }
  for (const line of lines) {
    if (line.mark === "-") removed.push(line);
    else if (line.mark === "+") added.push(line);
    else {
      flush();
      rows.push(diffLine(mode, line, line));
    }
  }
  flush();
  return rows;
}

function scrollToDiffLine(pane, target) {
  pane.scrollTop += target.getBoundingClientRect().top - pane.getBoundingClientRect().top;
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
      gap.edge === "start" ? make("up", above) : gap.edge === "end" ? make("down", below)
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

function comparisonHeading(file, ...controls) {
  return el("div", { class: "diff-head" }, el("div", { class: "diff-file-heading" },
    el("h2", { class: "mono" }, file.path),
    el("p", {}, FILE_STATUS[file.status] || "Changed", file.oldPath && " from " + file.oldPath)), controls);
}

function imageComparison(file, request, alternate) {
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
    const unavailable = () => { pending.textContent = "Preview unavailable"; img.hidden = true; };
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
    comparisonHeading(file, modes.length && el("div", { class: "tabs", role: "group", "aria-label": "Image comparison mode" }, modes), alternate), pane);
}

function codeComparison(file, request, linked, alternate) {
  const { diff, colors } = request;
  const { blocks, metadata } = parseCodePatch(diff, linked);
  const gaps = request.gaps ??= contextGaps(file, diff, blocks);
  if (colors) {
    for (const block of blocks) for (const line of block.lines) {
      line.beforeSyntax = colors.before?.visible.get(line.old);
      line.afterSyntax = colors.after?.visible.get(line.next);
    }
  }
  const pane = el("div", { class: "diff-pane scroll mono", "data-path": file.path, tabindex: "0", "aria-label": "Diff for " + file.path, role: "region" });
  const columns = el("div", { class: "diff-columns", "aria-hidden": "true" }, el("span", {}, "Before"), el("span", {}, "After"));
  const choose = mode => {
    codePreference = mode;
    try { localStorage.setItem("vire-code-layout", mode); } catch { /* Optional browser storage. */ }
    paint(mode);
  };
  const modes = [["inline", "Inline"], ["split", "Side by side"]].map(([mode, label]) =>
    btn(label, () => choose(mode), { class: "seg", "data-focus": "diff:mode:" + mode, "data-mode": mode }));
  const summary = el("div", { class: "diff-summary" }, metadata.map(line => el("div", {},
    /^(?:GIT binary patch|Binary files )/.test(line) ? "Binary file changed" : line)),
    !blocks.length && !metadata.length && (file.oldPath ? "File path changed" : "No text changes"));
  let currentMode;
  function paint(mode) {
    if (mode === currentMode) return;
    const top = pane.getBoundingClientRect().top;
    const section = pane.scrollTop && [...pane.querySelectorAll(".diff-block, .diff-gap")].find(block => block.getBoundingClientRect().bottom > top);
    const first = section && [...section.querySelectorAll(".diff-line")].find(row => row.getBoundingClientRect().bottom > top);
    const anchor = first && (first.dataset.old ? '[data-old="' + first.dataset.old + '"]' : '[data-next="' + first.dataset.next + '"]');
    currentMode = mode;
    pane.dataset.mode = mode;
    columns.hidden = mode !== "split" || !blocks.length;
    for (const button of modes) button.setAttribute("aria-pressed", String(button.dataset.mode === mode));
    fill(pane, (metadata.length || !blocks.length) && summary,
      blocks.map((block, i) => {
        const heading = el("h3", { class: "diff-hunk" }, block.title);
        return [renderContextGap(file, request, gaps[i], mode, pane, heading),
          el("section", { class: "diff-block" }, heading, diffLines(block.lines, mode))];
      }),
      renderContextGap(file, request, gaps.at(-1), mode, pane));
    pane.scrollTop = 0;
    const target = anchor && pane.querySelector(anchor);
    if (target) scrollToDiffLine(pane, target);
  }
  pane.addEventListener("code-layout", () => paint(codeLayout()));
  paint(codeLayout());
  return el("section", { class: "code-comparison", "aria-label": "File comparison" },
    comparisonHeading(file, el("div", { class: "tabs", role: "group", "aria-label": "Diff layout" }, modes), alternate), columns, pane);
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
