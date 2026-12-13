"use strict";

function downloadOS({ userAgent, platform, maxTouchPoints, userAgentData }) {
  const identity = `${userAgentData?.platform || ""} ${platform} ${userAgent}`;
  if (userAgentData?.mobile || /\b(?:Android|iPhone|iPad|iPod|iOS|CrOS|Chrome OS)\b/i.test(identity)) return null;
  if (/macOS|Macintosh|Mac OS X|MacIntel/i.test(identity)) return maxTouchPoints > 1 ? null : "macos";
  if (/Windows|\bWin(?:32|64)\b/i.test(identity)) return "windows";
  if (/Linux/i.test(identity)) return "linux";
  return null;
}

async function downloadArchitecture(os, { userAgent, platform, userAgentData }) {
  try {
    const hints = await userAgentData?.getHighEntropyValues?.(["architecture", "bitness"]);
    if (hints?.bitness === "32") return null;
    if (hints?.bitness === "64") {
      if (hints.architecture === "arm") return "arm64";
      if (hints.architecture === "x86") return "x64";
    }
  } catch {
    // The browser may withhold architecture hints.
  }
  // Safari can report Intel on an Apple silicon Mac. Trust only explicit
  // architecture tokens here and leave ambiguous systems at OS level.
  const identity = `${platform} ${userAgent}`;
  if (/\b(?:aarch64|arm64)\b/i.test(identity)) return "arm64";
  if (os === "linux" && /\b(?:x86_64|amd64)\b/i.test(identity) && !userAgentData) return "x64";
  return null;
}

async function highlightDeviceDownload() {
  const os = downloadOS(navigator);
  const card = os && document.querySelector(`[data-download-os="${os}"]`);
  if (!card) return;
  card.toggleAttribute("data-matches-device", true);
  card.parentElement.prepend(card);
  const osName = card.querySelector("h3").textContent;
  document.getElementById("download-hero").textContent = `Download for ${osName}`;
  const badge = card.querySelector(".download-match");
  badge.textContent = "Choose your processor";
  badge.hidden = false;

  const arch = await downloadArchitecture(os, navigator);
  const download = arch && card.querySelector(`[data-download-arch="${arch}"]`);
  if (!download) return;
  badge.textContent = "For this device";
  download.classList.add("primary");
  download.setAttribute("aria-label", `Download for ${osName} · ${download.textContent} · matches this device`);
}

highlightDeviceDownload();

const copyStatus = document.getElementById("copy-status");

for (const button of document.querySelectorAll(".copy")) {
  let reset;
  button.addEventListener("click", async () => {
    const text = button.previousElementSibling;
    try {
      await navigator.clipboard.writeText(text.textContent);
      button.textContent = "Copied";
      copyStatus.textContent = "Copied to clipboard.";
      clearTimeout(reset);
      reset = setTimeout(() => { button.textContent = "Copy"; }, 2500);
    } catch {
      const selection = window.getSelection();
      if (selection) {
        const range = document.createRange();
        range.selectNodeContents(text);
        selection.removeAllRanges();
        selection.addRange(range);
      }
      copyStatus.textContent = "Command selected. Use your keyboard to copy it.";
    }
  });
}

const viewer = document.getElementById("screenshot-viewer");
const viewerTitle = document.getElementById("viewer-title");
const viewerEvidence = viewer.querySelector(".viewer-evidence");
const beforeImage = viewerEvidence.querySelector(".viewer-before img");
const afterImage = viewerEvidence.querySelector(".viewer-after img");
const viewerModes = viewer.querySelector(".viewer-modes");
const versionButtons = viewerModes.querySelectorAll("button");
let opener;
let pressedBackdrop = false;

function showVersion(version) {
  viewerEvidence.dataset.mode = version;
  for (const button of versionButtons) {
    button.setAttribute("aria-pressed", String(button.dataset.version === version));
  }
}

function showEvidence(frame, trigger, version = "both") {
  opener = trigger;
  viewerTitle.textContent = frame.evidence;
  if (frame.before) beforeImage.src = frame.before;
  else beforeImage.removeAttribute("src");
  beforeImage.alt = frame.beforeAlt || "";
  afterImage.src = frame.after;
  afterImage.alt = frame.afterAlt;
  afterImage.previousElementSibling.textContent = frame.before ? "After" : "New screen";
  viewerModes.hidden = !frame.before;
  showVersion(frame.before ? version : "after");
  viewer.showModal();
}

for (const button of document.querySelectorAll("[data-evidence]")) {
  button.addEventListener("click", () => showEvidence(button.dataset, button));
}
for (const button of versionButtons) {
  button.addEventListener("click", () => showVersion(button.dataset.version));
}
viewer.querySelector(".viewer-close").addEventListener("click", () => viewer.close());
viewer.addEventListener("keydown", event => {
  if (viewerModes.hidden || (event.key !== "ArrowLeft" && event.key !== "ArrowRight")) return;
  event.preventDefault();
  showVersion(event.key === "ArrowLeft" ? "before" : "after");
});
viewer.addEventListener("pointerdown", event => {
  pressedBackdrop = event.target === viewer;
});
viewer.addEventListener("click", event => {
  if (pressedBackdrop && event.target === viewer) viewer.close();
  pressedBackdrop = false;
});
viewer.addEventListener("close", () => {
  opener?.focus({ preventScroll: true });
  opener = null;
});

const sampleFlow = document.getElementById("sample-flow");
const flowDialog = document.getElementById("sample-flow-dialog");
const expandedFlow = flowDialog.querySelector("figure");
const withdrawCard = document.getElementById("withdraw-request");
const requestEvidence = withdrawCard.querySelector("[data-evidence]").dataset;
const narrowSample = window.matchMedia("(max-width: 820px)");
const wideSample = window.matchMedia("(min-width: 1060px)");
const sampleJourney = {
  id: "withdraw",
  steps: [
    { id: "pending", title: "Members can withdraw", note: "Pending requests now have a Withdraw button. Approved requests stay locked.", frame: requestEvidence },
    { id: "confirm", title: "Confirm withdrawal", note: "Members can still go back before the request is withdrawn.", new: true, frame: {
      evidence: "Ask for confirmation", after: "assets/request-confirm.webp",
      afterAlt: "A confirmation dialog asks whether to withdraw the request."
    } },
    { id: "history", title: "See Withdrawn", note: "The request stays in the member’s history with its new status.", new: true, frame: {
      evidence: "Return to the request", after: "assets/request-withdrawn.webp",
      afterAlt: "The request now shows its Withdrawn status."
    } }
  ],
  moves: [
    { from: "pending", to: "confirm", label: "Withdraw request", main: true },
    { from: "confirm", to: "history", label: "Confirm", main: true }
  ]
};
let sampleStep, sampleZoom, expandedZoom;

function showSampleCard() {
  if (flowDialog.open) flowDialog.close();
  if (location.hash !== "#" + withdrawCard.id) history.pushState(null, "", "#" + withdrawCard.id);
  withdrawCard.focus({ preventScroll: true });
  withdrawCard.scrollIntoView({ block: "start" });
}

function configureSampleZoom(board, controls, level) {
  if (!controls) return;
  const zoomIn = controls.querySelector('[aria-label="Zoom in"]');
  const zoomOut = controls.querySelector('[aria-label="Zoom out"]');
  board.tabIndex = 0;
  board.dataset.focus = "flow-board";
  board.setAttribute("role", "region");
  board.setAttribute("aria-label", "Flow diagram");
  board.setAttribute("aria-description", "Press plus or minus to zoom.");
  board.addEventListener("keydown", event => {
    if (event.ctrlKey || event.metaKey || event.altKey) return;
    const zoomingIn = event.key === "+" || event.key === "=";
    const control = zoomingIn ? zoomIn : event.key === "-" ? zoomOut : null;
    if (!control) return;
    event.preventDefault();
    control.click();
  });
  function update(zoom) {
    if (zoom === 100 && controls.contains(document.activeElement)) board.focus({ preventScroll: true });
    controls.hidden = zoom === 100;
  }
  update(level);
  return update;
}

function renderSampleFlow(figure, expanded) {
  const vertical = !expanded && narrowSample.matches;
  const defaultZoom = wideSample.matches ? 125 : 100;
  const currentZoom = (expanded ? expandedZoom : sampleZoom) ?? defaultZoom;
  const detailsId = figure === sampleFlow ? "sample-step-details" : "expanded-step-details";
  const titleId = detailsId + "-title";
  const previous = figure.querySelector(".flow-body, .flow-path");
  const active = figure.contains(document.activeElement) && document.activeElement.dataset.focus;
  let updateZoomControls;
  const renderDetails = (_, lay, stepId) => {
    const info = lay.byId.get(stepId)?.info;
    if (!info) return VireFlow.renderStepDetails({ id: detailsId });
    const { step, status } = info;
    return VireFlow.renderStepDetails({
      id: detailsId, titleId, stepId, title: step.title, status, frame: step.frame, text: step.note,
      openScreenshots: (trigger, version) => showEvidence(step.frame, trigger, version),
      links: [["Behavior", withdrawCard.querySelector("h3").textContent, showSampleCard]]
    });
  };
  const { board, layout, step, zoomControls } = VireFlow.createDiagram(sampleJourney, {
    vertical,
    describeStep: (_, step) => ({ step, status: step.new ? "new" : "changed", reviewItems: "1 review item" }),
    selectedStep: sampleStep, detailsId, renderDetails,
    onSelect: (node, event, toggle = true) => {
      sampleStep = toggle && sampleStep === node.id ? null : node.id;
      renderSampleFlow(figure, expanded);
      if (!sampleStep) return;
      if (!event.detail) document.getElementById(titleId)?.focus({ preventScroll: true });
      document.getElementById(detailsId)?.scrollIntoView({ block: "nearest" });
    },
    defaultZoom,
    zoom: currentZoom,
    onZoom: level => {
      if (expanded) expandedZoom = level ?? undefined;
      else sampleZoom = level ?? undefined;
      updateZoomControls?.(level ?? defaultZoom);
    }
  });
  updateZoomControls = configureSampleZoom(board, zoomControls, currentZoom);
  if (!expanded && !vertical) board.style.setProperty("--sample-board-scale", defaultZoom / 100);
  const label = expanded ? "Close" : vertical ? "Open diagram" : "Full screen";
  const action = VireDOM.btn(vertical || expanded ? label : VireDOM.icon("full"), () => {
    if (expanded) {
      flowDialog.close();
      return;
    }
    expandedZoom = undefined;
    flowDialog.showModal();
    renderSampleFlow(expandedFlow, true);
    flowDialog.querySelector(".flow-full-toggle").focus();
  }, { class: "flow-full-toggle", "aria-label": label, title: label, "aria-haspopup": expanded ? null : "dialog", "data-focus": "expand-flow" });
  const previousScroll = [previous?.scrollLeft ?? 0, previous?.scrollTop ?? 0];
  VireDOM.fill(figure.querySelector(".flow-controls"), zoomControls, action);
  previous?.remove();
  figure.querySelector("#" + detailsId)?.remove();
  figure.append(board);
  if (!vertical) {
    figure.append(renderDetails(sampleJourney, layout, step));
    VireFlow.positionFlowLabels(board);
    [board.scrollLeft, board.scrollTop] = previousScroll;
  }
  if (active) figure.querySelector('[data-focus="' + CSS.escape(active) + '"]')?.focus({ preventScroll: true });
}

renderSampleFlow(sampleFlow, false);
flowDialog.addEventListener("close", () => renderSampleFlow(sampleFlow, false));
for (const breakpoint of [narrowSample, wideSample]) {
  breakpoint.addEventListener("change", () => renderSampleFlow(sampleFlow, false));
}
document.fonts.ready.then(() => {
  for (const board of document.querySelectorAll(".flow-body")) VireFlow.positionFlowLabels(board);
});
