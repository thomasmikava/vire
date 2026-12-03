"use strict";

const VireFlow = (() => {
  const { arr, el, svg, fill, icon, btn, tag, STATUS_WORD, screenshotExpandIcon } = VireDOM;

  // Layout of the flow canvas, in CSS pixels.
  const NODE_W = 160, PILL_W = 92, GAP = 96, MAIN_H = 124, SIDE_H = 110, ROW_GAP = 48, FLOW_PADDING = 28;
  const PORT_OFFSETS = [0, -20, 20, -38, 38];
  const TURN_COST = 48;
  const FLOW_ZOOM_MIN = 80, FLOW_ZOOM_MAX = 200, FLOW_ZOOM_STEP = 10;
  const FLOW_LABEL_GAP = 7;
  const flowLabelLayouts = new WeakMap();
  const narrowFlow = window.matchMedia("(max-width: 620px)");

  function layout(j, describeStep, compact) {
    const info = new Map(arr(j.steps).map(step => [step.id, describeStep(j, step)]));
    const next = new Map(), prev = new Map();
    for (const m of arr(j.moves)) if (m.main) { next.set(m.from, m.to); prev.set(m.to, m.from); }
    const first = arr(j.steps).find(s => next.has(s.id) && !prev.has(s.id)) || j.steps[0];
    const chain = [];
    for (let id = first.id; id && !chain.includes(id); id = next.get(id)) chain.push(id);

    // Two or more unchanged steps in a row fold into one pill so the changes stand out.
    const foldable = id => {
      const i = info.get(id);
      return i.status === "same" && !arr(i.effects).length && !arr(i.step.cards).length && !i.step.journey &&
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

  function flowNodeTitle(j, node) {
    return node.pill ? node.members.map(id => stepTitle(j, id)).join(", ") : node.info.step.title;
  }

  function flowNodeButton(j, lay, node, step, { detailsId, onSelect }, style) {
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
      "aria-controls": (style || step === node.id) && detailsId,
      "data-focus": "node:" + encodeURIComponent(j.id) + ":" + node.id,
      onclick: event => onSelect(node, event)
    }, content);
  }

  function renderFlowPath(j, lay, step, options) {
    const main = lay.nodes.filter(node => node.row === 0);
    const shown = new Set(main.map(node => node.id));
    const incoming = new Map(lay.edges.filter(edge => edge.main).map(edge => [edge.b, edge]));
    const motion = edge => el("div", { class: "flow-motion" }, icon("arrow", 15), edge.label);
    const renderNode = (node, edge) => el("li", {},
      edge && motion(edge),
      flowNodeButton(j, lay, node, step, options),
      step === node.id && options.renderDetails?.(j, lay, step),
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
          el("strong", {}, flowNodeTitle(j, target)))], event => options.onSelect(target, event, false),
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

  function renderFlowZoom(id, board, {
    defaultZoom = 100, zoom = defaultZoom, onZoom, onZoomEnd, onInteractionEnd
  }) {
    let level = zoom;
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
      onZoom?.(restoring ? null : level);
      canvas.style.zoom = level / 100;
      positionFlowLabels(board);
      const after = canvas.getBoundingClientRect();
      const nextBounds = board.getBoundingClientRect();
      board.scrollLeft += after.left + after.width * x - (clientX ?? nextBounds.left + board.clientWidth / 2);
      board.scrollTop += after.top + after.height * y - (clientY ?? nextBounds.top + board.clientHeight / 2);
      updateControls();
      if (!pointer) onZoomEnd?.();
    }

    function finishZoomGesture() {
      clearTimeout(zoomEndTimer);
      delete board.dataset.zooming;
      if (!board.isConnected) return;
      onZoomEnd?.();
      onInteractionEnd?.();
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

  function renderFlowBoard(j, lay, step, options) {
    const board = el("div", { class: "flow-body scroll", "data-flow": j.id }, renderCanvas(j, lay, step, options));
    board.style.setProperty("--flow-canvas-height", lay.height + "px");
    let drag = null;
    let dragged = false;
    const finish = event => {
      if (event.pointerId !== drag?.id) return;
      drag = null;
      delete board.dataset.pointerActive;
      board.classList.remove("panning");
      if (options.onInteractionEnd) requestAnimationFrame(options.onInteractionEnd);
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

  function renderCanvas(j, lay, selectedStep, options) {
    const canvas = el("div", { class: "canvas", style: { width: lay.width + "px", height: lay.height + "px" } });
    const on = e => selectedStep && (e.a === selectedStep || e.b === selectedStep);
    const lines = svg("svg", { class: "edges", width: lay.width, height: lay.height, viewBox: "0 0 " + lay.width + " " + lay.height, "aria-hidden": "true" });
    for (const e of [...lay.edges.filter(x => !on(x)), ...lay.edges.filter(on)]) {
      const { d, head } = route(e.pts);
      const color = on(e) ? "var(--text)" : e.main ? "var(--edge-main, #c0bfb8)" : "var(--edge-secondary, #757780)";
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
      labels.push({ node, anchor: e.lab, color: on(e) ? "var(--text)" : "var(--edge-secondary, #757780)" });
    }
    flowLabelLayouts.set(canvas, { lay, labels, leaders });
    for (const node of lay.nodes) {
      canvas.append(flowNodeButton(j, lay, node, selectedStep, options,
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

  function createDiagram(journey, options) {
    const { vertical, describeStep, selectedStep } = options;
    const lay = layout(journey, describeStep, vertical);
    const step = lay.byId.has(selectedStep) ? selectedStep : null;
    const board = vertical ? renderFlowPath(journey, lay, step, options) : renderFlowBoard(journey, lay, step, options);
    return {
      board,
      step,
      layout: lay,
      zoomControls: vertical ? null : renderFlowZoom(journey.id, board, options)
    };
  }

  function renderStepDetails({ id, titleId, stepId, title, status, text, missingScreenshot, frame, captureContext, openScreenshots, links = [], onReview }) {
    if (!title) return el("div", { id, hidden: true });
    const description = text || {
      new: "This state is new in this branch.",
      changed: "This state looks different now.",
      same: "This state looks the same as before."
    }[status];
    const preview = (side, label) => btn([
      el("span", {}, label),
      el("span", { class: "thumb-image" }, el("img", { src: frame[side], alt: "", loading: "lazy" }), screenshotExpandIcon())
    ], event => openScreenshots(event.currentTarget, side), {
      class: "thumb" + (side === "after" ? " after" : ""),
      "aria-label": "Open " + side + " screenshot", "aria-haspopup": "dialog",
      "data-focus": "step-preview:" + stepId + ":" + side
    });
    return el("section", { class: "inspector open", id, "aria-labelledby": titleId }, el("div", { class: "insp" },
      frame && el("div", { class: "insp-preview" }, el("div", { class: "thumbs" },
        frame.before && preview("before", "Before"),
        frame.after && preview("after", status === "new" && !frame.before ? "New screen" : "After")),
      frame.before && frame.after && btn("Compare screenshots", event => openScreenshots(event.currentTarget),
        { class: "btn plain compare-screenshots", "aria-haspopup": "dialog", "data-focus": "step-preview:" + stepId + ":compare" })),
      el("div", { class: "insp-body" },
        el("div", { class: "insp-title" }, tag(status), el("h4", { id: titleId, tabindex: "-1" }, title)),
        captureContext && el("p", { class: "capture-context" }, captureContext),
        el("p", { class: "insp-text" }, description + (missingScreenshot ? " Vire has no screenshot of it." : "")),
        links.length && el("div", { class: "links" }, links.map(([kind, label, run, shotRef, decision]) => el(run ? "button" : "div",
          { class: decision ? "link finding-link" : "link", type: run ? "button" : null, onclick: run,
            "aria-haspopup": shotRef && "dialog", "data-focus": shotRef && "step-shot:" + stepId + ":" + shotRef },
          el("span", { class: "kind" }, kind), el("span", { class: "text" }, label, decision && el("span", { class: "finding-decision" }, decision)),
          run && icon(shotRef ? "full" : "right", 14, 2, { stroke: "var(--muted)" }))))),
      onReview && btn(["Review this step", icon("arrow", 15)], onReview, { class: "btn strong" })));
  }

  return { createDiagram, positionFlowLabels, stepTitle, renderStepDetails, narrowFlow, FLOW_ZOOM_MIN, FLOW_ZOOM_MAX };
})();
