// Compact line icons for controls. The pixel illustrations live in assets/.
const paths = {
  medal: "M7 11 2 2h6l4 7 4-7h6l-5 9M12 9a6.5 6.5 0 1 0 0 13a6.5 6.5 0 1 0 0-13ZM12 13v5m-2-3.5 4 2m0-2-4 2",
  bag: "M4 7h16l1 14H3L4 7ZM8 10V6a4 4 0 1 1 8 0v4",
  hanger: "M9 6a3 3 0 1 1 4 3c-1 .4-1 1-1 2L2 17v2h20v-2l-10-6",
  paw: "M6 17c0-2 4-6 6-6s6 4 6 6c0 4-4 2-6 2s-6 2-6-2ZM3 9a1.5 2 0 1 0 .1 0M9 4a1.5 2.25 0 1 0 .1 0M15 4a1.5 2.25 0 1 0 .1 0M21 9a1.5 2 0 1 0 .1 0",
  cat: "M3 13V4l6 3h6l6-3v9c0 5-4 7-9 7s-9-2-9-7ZM8 12v1m8-1v1m-5 2h2",
  hat: "M5 14l2-8q1-2 5-2t5 2l2 8M6 11h12M2 17q0-3 10-3t10 3-10 3-10-3Z",
  gem: "M3 9l4-5h10l4 5-9 12Z M3 9h18M12 4l-4 5 4 12 4-12Z",
  sparkles: "M10 5q1 7 8 8-7 1-8 8-1-7-8-8 7-1 8-8ZM18 2v6m-3-3h6M20 17v4m-2-2h4",
  wand: "m4 21-2-2L15 6l2 2ZM11 10l2 2M5 3v4M3 5h4m12 9v6m-3-3h6M20 2v2m-1-1h2",
  check: "M4 12l5 5L20 6",
  mail: "M4 5h16a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2ZM3 7l9 6 9-6",
  announcement: "M5 8h4l8-5v16l-8-5H5a3 3 0 0 1 0-6ZM9 8v6m-4 0 2 7h4l-2-7m11-6a5 5 0 0 1 0 6",
  trash: "M3 6h18M9 6V3h6v3M5 6l1 15h12l1-15M10 10v7m4-7v7",
  bot: "M12 3v4M10 3h4M6 7h12a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V9a2 2 0 0 1 2-2ZM2 12v3m20-3v3M9 11v2m6-2v2m-5 3h4",
  chat: "M6 18H5a3 3 0 0 1-3-3V6a3 3 0 0 1 3-3h14a3 3 0 0 1 3 3v9a3 3 0 0 1-3 3h-8l-5 4zM7 9h10M7 13h6",
  send: "M21 3 3 10l8 3 3 8zM11 13 21 3",
  gift: "M3 8h18v4H3zM5 12v9h14v-9M12 8v13M12 8C2 8 5 0 9 4c2 2 3 4 3 4ZM12 8c10 0 7-8 3-4-2 2-3 4-3 4Z",
  mine: "M12 2v3m0 14v3M2 12h3m14 0h3M5 5l2 2m10 10 2 2M19 5l-2 2M7 17l-2 2M12 5a7 7 0 1 0 0 14a7 7 0 1 0 0-14M9 11a3 3 0 0 1 2-2",
  globe: "M22 12a10 10 0 1 1-20 0a10 10 0 1 1 20 0Z M2 12h20 M12 2c-5 5-5 15 0 20M12 2c5 5 5 15 0 20",
  undo: "M9 5 4 10l5 5M4 10h11a5 5 0 0 1 0 10h-4",
  redo: "m15 5 5 5-5 5m5-5H9a5 5 0 0 0 0 10h4",
  shuffle: "M3 6h3c5 0 7 12 12 12h3m-3-3 3 3-3 3M3 18h3c1.5 0 2.5-1 3.5-2.5m5-7C15.5 7 16.5 6 18 6h3m-3-3 3 3-3 3",
  download: "M12 3v12m-5-5 5 5 5-5M4 16v4h16v-4",
  lock: "M5 10h14v11H5zM8 10V7a4 4 0 0 1 8 0v3m-4 4v3",
  swap: "M4 8h16l-4-4m4 12H4l4 4",
  plus: "M12 5v14M5 12h14",
  users: "M2 20v-1a5 5 0 0 1 5-5h4a5 5 0 0 1 5 5v1 M13 7a4 4 0 1 1-8 0a4 4 0 1 1 8 0Z M17 4a3.5 3.5 0 0 1 0 6.5 M18 14a5 5 0 0 1 4 5v1",
  user: "M20 21v-2a5 5 0 0 0-5-5H9a5 5 0 0 0-5 5v2 M16 7a4 4 0 1 1-8 0a4 4 0 1 1 8 0Z",
  help: "M22 12a10 10 0 1 1-20 0a10 10 0 1 1 20 0Z M9.2 9a2.9 2.9 0 1 1 5 2c-1.2 1.2-2.2 1.1-2.2 3 M12 17h.01",
  trophy: "M7 3h10v6a5 5 0 0 1-10 0Z M7 5H3v2a5 5 0 0 0 5 5 M17 5h4v2a5 5 0 0 1-5 5 M12 14v4 M8 21h8 M10 18h4l1 3H9Z",
  music: "M9 18V5l12-3v13M9 9l12-3M9 18a3.5 3 0 1 1-7 0 3.5 3 0 1 1 7 0ZM21 15a3.5 3 0 1 1-7 0 3.5 3 0 1 1 7 0Z",
  volume: "M11 4 6 9H2v6h4l5 5Z M15 9a4 4 0 0 1 0 6 M18 5a9 9 0 0 1 0 14",
  mute: "M11 4 6 9H2v6h4l5 5Z M16 9l6 6 M16 15l6-6",
  edit: "m15 5 4 4 M3 21l5-1L21 7a2 2 0 0 0 0-3l-1-1a2 2 0 0 0-3 0L4 16Z",
  right: "m9 5 7 7-7 7", left:"m15 5-7 7 7 7", close:"M6 6l12 12 M6 18 18 6",
  up: "M5 12l7-7 7 7M12 5v15",
  map: "M3 5l6-2 6 3 6-2v15l-6 2-6-3-6 2ZM9 3v15M15 6v15",
  swords:"M3 3h4l13 14-3 3L3 7z M14 19l5-5 M18.5 18.5 22 22 M14.5 6 17 3h4v4l-4 4 M7 13l-4 4 4 4 4-4 M5 14l5 5 M5 19l-3 3",
  refresh:"M20 10a8 8 0 0 0-14-4l-3 3 M3 4v5h5 M4 14a8 8 0 0 0 14 4l3-3 M21 20v-5h-5",
  link:"M10 13a5 5 0 0 0 7 0l4-4a5 5 0 0 0-7-7l-2 2 M14 11a5 5 0 0 0-7 0l-4 4a5 5 0 0 0 7 7l2-2",
  code:"m7 6-6 6 6 6 M17 6l6 6-6 6 M14 3l-4 18",
  shield:"M12 2 3 6v5q0 7 9 11 9-4 9-11V6Z M8 12l3 3 5-6",
  target:"M20 12a8 8 0 1 1-16 0 8 8 0 0 1 16 0 M12 1v6m0 10v6M1 12h6m10 0h6 M12 12h.01",
  copy:"M9 9h12v12H9z M5 15H3V3h12v2",
  grid:"M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h7v7h-7z",
  clock:"M22 12a10 10 0 1 1-20 0a10 10 0 1 1 20 0Z M12 6v6l4 2",
  zoom:"M18 10a8 8 0 1 1-16 0a8 8 0 0 1 16 0Z M16 16l6 6 M6 10h8 M10 6v8",
  fit:"M3 9V4h5m8 0h5v5M3 15v5h5m8 0h5v-5M8 12h8",
  flag:"M5 21V4 Q8 1 12 4T20 4V14 Q16 17 12 14T5 14",
  pointer:"M4 3l17 8-8 2-3 8z M13 13l7 7",
  bolt:"M14 2 4 14h7l-1 8 10-12h-7z",
  list:"M4 6h.1 M4 12h.1 M4 18h.1 M9 6h12 M9 12h12 M9 18h12"
};

export function icon(node, name) {
  const ns = "http://www.w3.org/2000/svg";
  const svg = document.createElementNS(ns, "svg");
  const path = document.createElementNS(ns, "path");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("fill", "none");
  svg.setAttribute("stroke", "currentColor");
  svg.setAttribute("stroke-width", "2");
  svg.setAttribute("stroke-linecap", "round");
  svg.setAttribute("stroke-linejoin", "round");
  svg.setAttribute("aria-hidden", "true");
  path.setAttribute("d", paths[name]);
  svg.append(path);
  node.replaceChildren(svg);
}
for (const node of document.querySelectorAll("[data-icon]")) icon(node, node.dataset.icon);
