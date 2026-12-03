"use strict";

const VireDOM = (() => {
  const SVGNS = "http://www.w3.org/2000/svg";
  const arr = value => value || [];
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
  const STATUS_WORD = { new: "New", changed: "Changed", same: "Same" };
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

  const screenshotExpandIcon = () => el("span", { class: "screenshot-expand" }, icon("full", 15));

  return { arr, el, svg, fill, icon, btn, tag, STATUS_WORD, screenshotExpandIcon };
})();
