import {language, t} from "./i18n.js";
import {$, el, picture, setting, show, toast} from "./ui.js";
import {sound} from "./sound.js";
import {icon} from "./icons.js";
import {avatar, playerAvatar} from "./avatar.js";

const board = $("board"), view = $("viewport");
const stun = $("stun");
const navigation = $("board-nav");
const arrows = [...navigation.querySelectorAll("[data-pan]")];
const map = $("minimap"), ctx = map.getContext("2d");
const mapDialog = $("map-dialog"), mapContent = $("map-content");
const tools = [...document.querySelectorAll("[data-tool]")];
const swipeMode = $("swipe-mode"), guide = $("swipe-guide"), tip = $("swipe-tip");
const wheel = $("swipe-wheel"), choices = [...guide.children, ...wheel.children];
let swipe = setting("swipe") === "true";
const opened = new Map(), marks = new Map(), buttons = new Map();
let game, send, active, virtual, large, overview, focusIndex = 0;
let columns, scale, pinch;
let tool = "reveal", lastTap, frame, pan, lastView;
let stunUntil = 0, stunTimer;
const index = c => c.y * game.width + c.x;

// Steps live in board coordinates, independent of the mounted buttons. They
// never delay the authoritative tile, input, keyboard focus or minimap update.
const steps = el("div",undefined,"board-steps");
steps.setAttribute("aria-hidden","true");
const reducedMotion = matchMedia("(prefers-reduced-motion: reduce)");
reducedMotion.addEventListener("change", () => steps.replaceChildren());
steps.onanimationend = event => {
  if (event.animationName === "step-fade") event.target.remove();
};

function showSteps(state, viewer) {
  if (reducedMotion.matches || document.hidden || state.seq <= game.seq) return;
  for (const player of state.players) {
    const previous = game.players.find(p => p.id === player.id);
    const hit = (player.mineHits || 0) > (previous?.mineHits || 0);
    const move = player.lastOpen;
    if (!hit && !(move?.seq > game.seq && move.seq <= state.seq)) continue;
    // One cat per player, even on fast taps or a batch of moves. Never
    // infer a mine's position from the game-ending mine map or public log.
    steps.querySelector(`[data-seat="${player.id}"]`)?.remove();
    let i;
    if (hit) {
      if (player.id !== viewer) continue;
      const mine = state.revealed.find(c => c.value === -1 && c.openedBy === viewer && !opened.has(index(c)));
      if (!mine) continue;
      i = index(mine);
    } else i = move.index;

    const step = el("div",undefined,"board-step");
    step.dataset.seat = player.id;
    step.dataset.i = i;
    step.style.setProperty("--x",i % state.width);
    step.style.setProperty("--y",Math.floor(i / state.width));
    step.style.setProperty("--accent",colors[player.id]);
    // Bounce into the field when there is no room above the first row.
    if (i < state.width) step.style.setProperty("--lift", "1");
    step.classList.toggle("press",!opened.has(i));
    step.classList.toggle("injured",hit);
    // Static artwork keeps the landing independent of the idle animation.
    const sprite = player.bot ? playerAvatar(player) : avatar(player.avatar,player.id);
    sprite.classList.remove("live");
    sprite.style.removeProperty("animation-delay");
    step.append(sprite, el("span"));
    steps.append(step);
  }
}

// Only the affected viewer receives a countdown. Do not depend on a new
// match event to restore input, or restart the effect on a score update.
function clearStun() {
  if (!stunUntil) return;
  clearTimeout(stunTimer);
  stunUntil = 0;
  stun.hidden = true;
  $("board-area").classList.remove("impact");
  board.removeAttribute("aria-disabled");
  navigation.inert = false;
  swipeMode.disabled = false;
  for (const button of tools) button.disabled = false;
}

function tickStun() {
  const remaining = stunUntil - performance.now();
  if (remaining <= 0) return clearStun();
  $("stun-time").textContent = (Math.ceil(remaining / 100) / 10).toFixed(1) + t("초");
  $("stun-bar").value = remaining;
  stunTimer = setTimeout(tickStun, Math.min(remaining, 50));
}

function syncStun(ms, fresh) {
  if (fresh) clearStun();
  if (!ms) return clearStun();
  const until = performance.now() + ms;
  if (stunUntil) {
    stunUntil = Math.min(stunUntil, until);
    return;
  }
  stunUntil = until;
  stopPan();
  lastTap = null;
  board.setAttribute("aria-disabled","true");
  navigation.inert = true;
  swipeMode.disabled = true;
  for (const button of tools) button.disabled = true;
  stun.hidden = false;
  tickStun();
  if (!fresh) {
    $("board-area").classList.add("impact");
    sound("mine");
  }
}

// Include a partially clipped row or column in the remaining distance.
// Measure the real grid so a zoomed small board gets the same controls.
const directions = {
  left:  [-1, 0, "왼쪽으로 이동 · 남은 열 {n}"],
  right: [ 1, 0, "오른쪽으로 이동 · 남은 열 {n}"],
  up:    [ 0,-1, "위로 이동 · 남은 행 {n}"],
  down:  [ 0, 1, "아래로 이동 · 남은 행 {n}"]
};
for (const button of arrows) button.onclick = () => {
  const [dx,dy] = directions[button.dataset.pan];
  lastTap = null;
  view.scrollBy({
    left:dx * view.clientWidth * .7, top:dy * view.clientHeight * .7,
    behavior:matchMedia("(prefers-reduced-motion: reduce)").matches ? "instant" : "smooth"
  });
};

// Smooth scrolling can finish one CSS pixel short of the rounded scroll size.
const edgeTolerance = 1;
function fitNavigation() {
  // Count the space occupied by the controls as available height when
  // deciding whether the board would fit without them.
  const hidden = view.scrollWidth <= view.clientWidth + edgeTolerance &&
    view.scrollHeight <= view.clientHeight + navigation.offsetHeight + edgeTolerance;
  if (navigation.hidden !== hidden) navigation.hidden = hidden;
}

function drawNavigation() {
  const w = view.scrollWidth, h = view.scrollHeight;
  const x = w - view.clientWidth, y = h - view.clientHeight;
  const distances = {left:view.scrollLeft, right:x-view.scrollLeft, up:view.scrollTop, down:y-view.scrollTop};
  for (const button of arrows) {
    const dir = button.dataset.pan;
    const [dx,,label] = directions[dir];
    const n = Math.ceil(Math.max(0,distances[dir] - edgeTolerance) * (dx ? game.width/w : game.height/h));
    view.classList.toggle("more-" + dir,n > 0);
    if (navigation.hidden) continue;
    const hidden = (dx ? x : y) <= edgeTolerance;
    if (button.hidden !== hidden) button.hidden = hidden;
    const title = t(label,{n});
    if (button.title !== title) {
      button.disabled = n === 0;
      button.querySelector("span").textContent = n;
      button.title = title;
      button.setAttribute("aria-label",title);
    }
  }
  const hint = t(swipe && active ? "길게 밀어 이동" : x && y ? "드래그로 이동" : x ? "좌우로 드래그" : "위아래로 드래그");
  if ($("pan-hint").textContent !== hint) $("pan-hint").textContent = hint;
}

function setTool(name) {
  tool = name;
  lastTap = null;
  for (const btn of tools) btn.setAttribute("aria-pressed", String(btn.dataset.tool === name));
  for (const item of guide.children) item.classList.toggle("current", item.dataset.swipe === name);
}
for (const btn of tools) btn.onclick = () => setTool(btn.dataset.tool);

function syncControls() {
  stopPan();
  setTool("reveal");
  swipeMode.setAttribute("aria-checked",String(swipe));
  board.classList.toggle("swipe",swipe);
  $("tools").hidden = swipe;
  guide.hidden = !swipe;
}
swipeMode.onclick = () => {
  swipe = !swipe;
  setting("swipe",String(swipe));
  syncControls();
  drawNavigation();
  if (swipe) toast(t("칸을 밀거나 길게 누르면 원형 메뉴가 열려요."));
};

function activate(i, mode) {
  if (!active || stunUntil) return;
  const cell = opened.get(i), mark = marks.get(i);
  const pos = {x: i % game.width, y: Math.floor(i / game.width)};
  if (cell?.value === -1) return;
  if (mode === "cycle" || mode === "flag" || mode === "question") {
    if (cell) return;
    const state = mode === "cycle" ? ({flag: "question", question: ""})[mark] ?? "flag" : mark === mode ? "" : mode;
    send("mark", {...pos, state});
    sound(state || "clear");
    return;
  }
  if (cell && (cell.value > 0 || mode === "chord")) {
    send("chord", pos);
  } else if (mode === "chord") {
    toast(t("이미 열린 빈칸이나 숫자를 선택하세요."));
  } else if (!cell) {
    if (mark === "flag") return toast(t("먼저 깃발을 지워 주세요."));
    send("reveal", pos);
  }
}

function focusCell(i, focus = false) {
  const old = buttons.get(focusIndex);
  if (old) old.tabIndex = -1;
  focusIndex = i;
  const button = buttons.get(i) || mount(i);
  button.tabIndex = 0;
  if (focus) button.focus();
}

function tap(i, event, mode = tool) {
  focusCell(i);
  const blank = opened.get(i)?.value === 0;
  // Count taps on the same blank ourselves. A touch browser can report
  // two single clicks or keep counting from a previous tap on this tile.
  // Honor the OS double-click interval and keyboard activation as well.
  if (mode === "reveal" && blank) {
    if ((event.type === "click" && event.detail === 0) || (lastTap?.i === i && (event.detail === 2 || event.timeStamp - lastTap.time < 380))) {
      lastTap = null;
      return activate(i, "chord");
    }
    lastTap = {i, time: event.timeStamp};
    return;
  }
  lastTap = null;
  if (event.detail <= 1) activate(i, mode);
}
board.addEventListener("click", event => {
  if (pinch || stunUntil) return;
  if (overview && event.detail) {
    // In the overview a tile is too small to target safely. Zoom first.
    if (event.detail === 1) setZoom(1,boardPoint(event));
    return;
  }
  // Swipe pointers commit on release. Only keyboard/assistive clicks
  // should reach this path in swipe mode.
  if (swipe && event.detail) return;
  const cell = event.target.closest(".cell");
  if (cell) tap(Number(cell.dataset.i), event);
});
stun.addEventListener("contextmenu", event => event.preventDefault());
board.addEventListener("contextmenu", event => {
  event.preventDefault();
  if (pinch || overview) return;
  if (swipe && (pan || event.pointerType === "touch" || event.sourceCapabilities?.firesTouchEvents)) return;
  lastTap = null;
  const cell = event.target.closest(".cell");
  if (cell) activate(Number(cell.dataset.i), "cycle");
});
board.addEventListener("keydown", event => {
  if (stunUntil) return;
  const i = Number(event.target.dataset.i);
  if (!Number.isInteger(i)) return;
  const w = game.width;
  const next = {
    ArrowLeft: i % w ? i - 1 : i,
    ArrowRight: i % w < w - 1 ? i + 1 : i,
    ArrowUp: i >= w ? i - w : i,
    ArrowDown: i + w < w * game.height ? i + w : i,
    Home: event.ctrlKey ? 0 : i - i % w,
    End: event.ctrlKey ? w * game.height - 1 : i - i % w + w - 1
  }[event.key];
  if (next !== undefined) {
    event.preventDefault();
    focusCell(next, true);
  } else if (event.key.toLowerCase() === "f" && !event.ctrlKey && !event.metaKey) {
    event.preventDefault();
    if (!event.repeat) activate(i, "cycle");
  }
});

// Distances in CSS pixels stay consistent across zoom levels. Once a
// gesture leaves the tap zone it can never come back as an accidental open.
const tapRadius = 12, panRadius = 76, holdMs = 300, previewMs = 160;
const actions = {choose:"밀어서 선택",flag:"깃발",question:"물음표",cancel:"취소",chord:"주변 열기",pan:"드래그로 이동"};
let wheelTimer;
function preview(action) {
  if (action === pan.action) return;
  clearTimeout(pan.timer);
  lastTap = null;
  if (wheel.hidden) showWheel();
  pan.action = action;
  for (const item of choices) item.classList.toggle("selected", item.dataset.swipe === action);
  tip.dataset.action = action;
  tip.textContent = t(marks.get(pan.i) === action ? "표시 지우기" : actions[action]);
  tip.hidden = false;
}

function validPress({cell,initial}) {
  return active && !stunUntil && cell.isConnected && cell.dataset.view === initial &&
    !board.closest("[inert]") && !document.querySelector("dialog[open]");
}

function showWheel() {
  wheel.hidden = false;
  pan.shownAt = performance.now();
  // Move only the visual aid at the edges. Swipes always start at the
  // original contact point, even if the wheel had to move inward.
  const r = wheel.offsetWidth / 2;
  const x = Math.max(r+8,Math.min(innerWidth-r-8,pan.x));
  const y = Math.max(r+8,Math.min(innerHeight-r-8,pan.y));
  pan.radius = r;
  wheel.classList.toggle("offset",x !== pan.x || y !== pan.y);
  wheel.style.left = tip.style.left = x+"px";
  wheel.style.top = y+"px";
  tip.style.top = (y > r+48 ? y-r-44 : y+r+8)+"px";
}

// In button mode, only mouse dragging needs custom panning. Touch and
// trackpad gestures retain native scrolling.
view.addEventListener("pointerdown", e => {
  if (!e.isPrimary || e.button !== 0 || stunUntil || pinch || !board.contains(e.target)) return;
  const cell = !overview && swipe && active && e.target.closest(".cell");
  const scrollable = view.scrollWidth > view.clientWidth || view.scrollHeight > view.clientHeight;
  if (!cell && (e.pointerType !== "mouse" || !scrollable)) return;
  pan = {id:e.pointerId, touch:e.pointerType === "touch", x:e.clientX, y:e.clientY,
    left:view.scrollLeft, top:view.scrollTop, cell, scrollable};
  if (!cell) return;
  e.preventDefault();
  // Capture on the viewport, which survives virtualized cells being recycled.
  view.setPointerCapture(e.pointerId);
  pan.i = Number(cell.dataset.i);
  pan.initial = cell.dataset.view;
  cell.classList.add("swipe-origin");
  pan.action = "reveal";
  pan.timer = setTimeout(() => {
    if (!validPress(pan)) return stopPan();
    pan.held = true;
    preview("choose");
  },holdMs);
});

function movePointer(e) {
  const dx = e.clientX - pan.x, dy = e.clientY - pan.y;
  if (!pan.dragging) {
    const distance = Math.hypot(dx,dy);
    // A phone can deliver the first movement already near the outer rim.
    // Show the wheel before classifying the drag, without cancelling a tap.
    if (pan.cell && pan.touch && wheel.hidden && distance >= 2) showWheel();
    const panAt = pan.touch && pan.radius ? Math.max(panRadius,pan.radius + 10) : panRadius;
    if (pan.cell && (pan.held || !pan.scrollable || distance < panAt)) {
      if (distance < (pan.held ? pan.radius * .26 : tapRadius)) {
        if (pan.action !== "reveal") preview("choose");
        return;
      }
      if (Math.abs(dx) > Math.abs(dy)) return preview(dx < 0 ? "cancel" : "chord");
      return preview(dy < 0 ? "flag" : "question");
    }
    if (distance < 6) return;
    pan.dragging = true;
    lastTap = null;
    if (pan.cell && pan.touch) preview("pan");
    clearPreview(true);
    view.setPointerCapture(e.pointerId);
    view.classList.add("panning");
  }
  view.scrollTo(pan.left - dx, pan.top - dy);
}
window.addEventListener("pointermove", e => {
  if (pan?.id === e.pointerId && (pan.touch || e.buttons & 1)) movePointer(e);
});

function hideWheel() {
  clearTimeout(wheelTimer);
  for (const item of wheel.children) item.classList.remove("selected");
  tip.hidden = wheel.hidden = true;
}
function clearPreview(finish = false) {
  if (pan?.cell) {
    clearTimeout(pan.timer);
    pan.cell.classList.remove("swipe-origin");
    for (const item of guide.children) item.classList.remove("selected");
    // A fast flick can start and finish between two paints. Keep only its
    // visual feedback alive, never the input or the move itself.
    if (finish && pan.touch && pan.action !== "reveal" && pan.action !== "choose") {
      const remaining = pan.shownAt + previewMs - performance.now();
      if (remaining > 0) {
        clearTimeout(wheelTimer);
        wheelTimer = setTimeout(hideWheel,remaining);
        return;
      }
    }
  }
  hideWheel();
}
function stopPan(e,finish = false) {
  if (e && e.pointerId !== pan?.id) return;
  clearPreview(finish);
  pan = null;
  view.classList.remove("panning");
}
window.addEventListener("pointerup", e => {
  if (pan?.id !== e.pointerId) return;
  if (pan.cell) movePointer(e);
  const press = pan;
  const {cell,i,action,dragging} = press;
  stopPan(e,true);
  if (!cell || dragging || action === "cancel" || action === "choose" || !validPress(press)) return;
  // Number keys still select a keyboard tool, but a pointer tap in
  // swipe mode always means open, just as the on-screen key shows.
  if (action === "reveal") tap(i,e,"reveal");
  else {
    focusCell(i);
    activate(i,action);
  }
});
window.addEventListener("pointerdown", e => {
  if (pan && e.pointerId !== pan.id) stopPan();
  else if (!pan && !wheel.hidden) hideWheel();
},true);
view.addEventListener("lostpointercapture", e => { if (e.target === view) stopPan(e); });
window.addEventListener("pointercancel", stopPan);
window.addEventListener("blur", () => { pinch = null; stopPan(); });
window.addEventListener("resize", () => { if (pan?.cell || !wheel.hidden) stopPan(); });
document.addEventListener("keydown", event => {
  if (event.key === "Escape") stopPan();
  if (!active || stunUntil || event.target.matches("input, textarea") || document.querySelector("dialog[open]") || event.ctrlKey || event.metaKey) return;
  if (/^[1-4]$/.test(event.key)) setTool(tools[Number(event.key)-1].dataset.tool);
});

function paintCell(cell, i) {
  const c = opened.get(i), mark = marks.get(i);
  const key = language + ":" + (c ? c.value + ":" + c.openedBy : mark || "closed");
  if (cell.dataset.view === key) return;
  cell.dataset.view = key;
  cell.className = "cell";
  cell.replaceChildren();
  let label = t("닫힘");
  if (c) {
    cell.classList.add("open", c.openedBy || "unclaimed");
    if (c.value === -1) {
      label = c.openedBy ? t("확인한 지뢰, 열 수 없음") : t("지뢰");
      cell.classList.add("mine");
      cell.append(picture("mine"));
    } else if (c.value > 0) {
      label = t("주변 지뢰 수 {count}", {count:c.value});
      cell.classList.add("n" + c.value);
      cell.textContent = c.value;
    } else {
      label = t("빈칸");
      cell.classList.add("zero");
    }
  } else if (mark === "flag") {
    cell.classList.add("flag");
    cell.append(picture("flag"));
    label = t("깃발");
  } else if (mark === "question") {
    cell.classList.add("question");
    cell.textContent = "?";
    label = t("? 물음표");
  }
  cell.setAttribute("aria-label", t("{label}, {row}행 {col}열", {label,row:Math.floor(i/game.width)+1,col:i%game.width+1}));
}

function mount(i) {
  const button = el("button");
  button.dataset.i = i;
  button.tabIndex = i === focusIndex ? 0 : -1;
  button.style.setProperty("--x", i % game.width);
  button.style.setProperty("--y", Math.floor(i / game.width));
  buttons.set(i, button);
  paintCell(button, i);
  board.append(button);
  return button;
}

// Keep the same board location in view when a phone rotates. Reusing the
// normalized center avoids accumulating scroll rounding on every resize.
function positionWindow(center) {
  const {clientWidth,clientHeight,scrollWidth,scrollHeight} = view;
  const resized = !lastView || lastView.clientWidth !== clientWidth || lastView.clientHeight !== clientHeight ||
    lastView.scrollWidth !== scrollWidth || lastView.scrollHeight !== scrollHeight;
  if (!center && resized) center = lastView;
  if (center) {
    // Zoom may make the navigation row appear or disappear above the grid.
    // Measure the new viewport before pinning the tile under the gesture.
    const rect = center.pointer && view.getBoundingClientRect();
    const x = rect ? center.pointer.clientX - rect.left - view.clientLeft : clientWidth/2;
    const y = rect ? center.pointer.clientY - rect.top - view.clientTop : clientHeight/2;
    view.scrollLeft = scrollWidth*center.x - x;
    view.scrollTop = scrollHeight*center.y - y;
  }
  const {scrollLeft,scrollTop} = view;
  if (center || resized || scrollLeft !== lastView.scrollLeft || scrollTop !== lastView.scrollTop) {
    if (center?.pointer) center = null;
    lastView = {clientWidth,clientHeight,scrollWidth,scrollHeight,scrollLeft,scrollTop,
      x:center?.x ?? (scrollLeft + clientWidth/2)/scrollWidth,
      y:center?.y ?? (scrollTop + clientHeight/2)/scrollHeight};
  }
}

// Keep only the viewport, a two-cell buffer and the keyboard target mounted
// on giant boards. Coordinates always refer to the authoritative full grid.
function renderWindow(center) {
  if (!game || board.closest("[hidden]")) return;
  fitNavigation();
  positionWindow(center);
  drawNavigation();
  if (virtual) {
    const w = game.width, unit = board.getBoundingClientRect().width / w;
    if (!unit) return;
    // Reuse the private map when zoomed far out instead of mounting up
    // to 10,000 tiny buttons. Keep the keyboard cursor available.
    const small = unit < 14 && scale < 1;
    if (small !== overview) {
      overview = small;
      board.classList.toggle("overview",small);
      if (small) board.prepend(terrain);
      else terrain.remove();
    }
    const x0 = Math.max(0, Math.floor(view.scrollLeft / unit) - 2);
    const y0 = Math.max(0, Math.floor(view.scrollTop / unit) - 2);
    const x1 = Math.min(w, Math.ceil((view.scrollLeft + view.clientWidth) / unit) + 2);
    const y1 = Math.min(game.height, Math.ceil((view.scrollTop + view.clientHeight) / unit) + 2);
    for (const [i, button] of buttons) {
      const x = i % w, y = Math.floor(i / w);
      // A detached touch target stops delivering move and end events.
      if (i === focusIndex || pinch?.targets?.includes(button)) continue;
      if (overview || x < x0 || x >= x1 || y < y0 || y >= y1) {
        button.remove();
        buttons.delete(i);
      }
    }
    if (overview && !buttons.has(focusIndex)) mount(focusIndex);
    for (let y = y0; !overview && y < y1; y++) {
      for (let x = x0; x < x1; x++) {
        const i = y*w+x;
        if (!buttons.has(i)) mount(i);
      }
    }
  }
  if (large) drawMap();
}
function scheduleWindow() {
  if (frame || !game) return;
  frame = requestAnimationFrame(() => { frame = null; renderWindow(); });
}
view.addEventListener("scroll", scheduleWindow, {passive:true});
const resize = new ResizeObserver(scheduleWindow);
resize.observe(view);
resize.observe(board);

const colors = {p1:"#9bcbff",p2:"#ffbf6b",p3:"#74ebbf",p4:"#d8a5ff",start:"#d8ddf5",auto:"#8be1cd"};
// This image is derived solely from the local player's public view.
const terrain = document.createElement("canvas");
terrain.setAttribute("aria-hidden","true");
const ink = terrain.getContext("2d");
function updateMap() {
  const {width:w, height:h} = game;
  if (!game.delta) {
    terrain.width = w;
    terrain.height = h;
    map.width = w * 5;
    map.height = h * 5;
    ink.fillStyle = "#424a82";
    ink.fillRect(0,0,w,h);
  }
  for (const m of game.marks) {
    ink.fillStyle = m.state === "flag" ? "#ff788d" : m.state === "question" ? "#ffda59" : "#424a82";
    ink.fillRect(m.x,m.y,1,1);
  }
  for (const c of game.revealed) {
    ink.fillStyle = c.value === -1 ? "#e45973" : colors[c.openedBy];
    ink.fillRect(c.x,c.y,1,1);
  }
}
function drawMap() {
  const w = map.width, h = map.height;
  const fw = view.scrollWidth, fh = view.scrollHeight;
  if (!fw || !fh) return;
  ctx.imageSmoothingEnabled = false;
  ctx.drawImage(terrain,0,0,w,h);
  ctx.lineWidth = Math.max(2,w/56);
  ctx.strokeStyle = "#ffe568";
  const edge = ctx.lineWidth / 2;
  ctx.strokeRect(view.scrollLeft/fw*w + edge,view.scrollTop/fh*h + edge,
    view.clientWidth/fw*w - edge*2,view.clientHeight/fh*h - edge*2);
}
function moveTo(x = .5, y = .5) {
  renderWindow({x,y});
}
function mapMove(event) {
  const box = map.getBoundingClientRect();
  moveTo((event.clientX-box.left)/box.width,(event.clientY-box.top)/box.height);
}
$("map").onpointerdown = e => {
  if (e.button !== 0) return;
  e.currentTarget.setPointerCapture(e.pointerId);
  mapMove(e);
};
$("map").onpointermove = e => {
  if (e.currentTarget.hasPointerCapture(e.pointerId)) mapMove(e);
};
$("map").onclick = e => { if (!e.detail) moveTo(); };
$("recenter").onclick = () => moveTo();

// Enlarge the same live map so the dialog follows board updates without
// another canvas, subscription or copy of the player's private markers.
$("map-jump").onclick = () => {
  if (!large || stunUntil) return;
  stopPan();
  lastTap = null;
  show("map-dialog");
  if (mapDialog.open) $("map-return").before(mapContent);
};
mapDialog.onclose = () => {
  if (!mapDialog.open) $("map-panel").append(mapContent);
};

function boardPoint({clientX,clientY}) {
  const rect = board.getBoundingClientRect();
  return {x:(clientX-rect.left)/rect.width, y:(clientY-rect.top)/rect.height};
}

function zoomLabel() {
  const button = $("zoom"), percent = Math.round(scale*100) + "%";
  const label = scale === 1 ? t("보드 확대") : t("기본 배율로 복귀");
  button.title = label + " · " + t("Ctrl + 휠 또는 두 손가락으로 확대·축소");
  button.setAttribute("aria-label",label + " · " + percent);
  button.setAttribute("aria-pressed",String(scale !== 1));
  $("zoom-level").textContent = percent;
  const glyph = scale === 1 ? "zoom" : "fit";
  const image = button.firstElementChild;
  if (image.dataset.icon !== glyph) {
    image.dataset.icon = glyph;
    icon(image,glyph);
  }
}

// 100% is the fitted size, recalculated by CSS on rotation.
function setZoom(value, center) {
  stopPan();
  lastTap = null;
  // A height-limited field can be narrower than the viewport. Use its
  // actual starting width when limiting how small the tiles can get.
  const baseWidth = !large && scale ? board.getBoundingClientRect().width / scale : view.clientWidth;
  const min = columns < game.width ? columns / game.width :
    Math.min(1, Math.max(.5, 14 * columns / baseWidth));
  const next = Math.abs(value-1) < .0001 ? 1 : Math.min(4, Math.max(min, value));
  if (scale !== next) {
    scale = next;
    board.style.setProperty("--zoom", scale);
    zoomLabel();
  }
  renderWindow(center);
}
window.addEventListener("mms-language", () => { if (game) zoomLabel(); });
$("zoom").onclick = () => {
  if (game && !stunUntil) setZoom(scale === 1 ? 2 : 1);
};

// Browser trackpad pinches are also reported as Ctrl+wheel. Only take
// ownership over the play surface. Plain wheel movement still scrolls.
view.addEventListener("wheel", e => {
  if (!game || !e.ctrlKey || !e.deltaY) return;
  e.preventDefault();
  if (stunUntil || pinch) return;
  const unit = e.deltaMode === 1 ? 16 : e.deltaMode === 2 ? view.clientHeight : 1;
  const delta = Math.max(-.5,Math.min(.5,e.deltaY * unit * .003));
  setZoom(scale * Math.exp(-delta),{...boardPoint(e),pointer:e});
},{passive:false});

// Safari trackpads use gesture events instead of Ctrl+wheel.
view.addEventListener("gesturestart", e => {
  if (!game) return;
  e.preventDefault();
  if (!pinch) pinch = {origin:boardPoint(e),start:scale};
});
view.addEventListener("gesturechange", e => {
  if (!pinch || pinch.targets || stunUntil) return;
  e.preventDefault();
  setZoom(pinch.start * e.scale,{...pinch.origin,pointer:e});
});
window.addEventListener("gestureend", () => { if (!pinch?.targets) pinch = null; });

function fingers(touches) {
  const [a,b] = touches;
  return {clientX:(a.clientX+b.clientX)/2, clientY:(a.clientY+b.clientY)/2,
    distance:Math.max(1,Math.hypot(a.clientX-b.clientX,a.clientY-b.clientY))};
}
view.addEventListener("touchstart", e => {
  if (!game || e.touches.length !== 2) return;
  const targets = Array.from(e.touches,t=>t.target);
  if (!targets.every(target=>view.contains(target))) return;
  if (e.cancelable) e.preventDefault();
  stopPan();
  lastTap = null;
  const point = fingers(e.touches);
  pinch = {origin:boardPoint(point),start:scale,distance:point.distance,targets};
},{passive:false});
view.addEventListener("touchmove", e => {
  if (!pinch?.targets) return;
  if (e.cancelable) e.preventDefault();
  if (e.touches.length !== 2 || stunUntil) return;
  const pointer = fingers(e.touches);
  setZoom(pinch.start * pointer.distance / pinch.distance,{...pinch.origin,pointer});
},{passive:false});
// One finger lifting must not turn the other one into a tap or a swipe.
function endPinch(e) {
  if (!pinch?.targets) return;
  if (e.cancelable) e.preventDefault();
  if (!e.touches.length) {
    pinch = null;
    scheduleWindow();
  }
}
view.addEventListener("touchend",endPinch,{passive:false});
view.addEventListener("touchcancel",endPinch);

export function resetGrid() {
  mapDialog.close();
  clearStun();
  stopPan();
  pinch = null;
  game = null;
  if (large) map.width = terrain.width = 0;
  active = large = false;
  navigation.hidden = true;
  buttons.clear();
  steps.replaceChildren();
  board.replaceChildren();
  opened.clear();
  marks.clear();
  lastTap = null;
  lastView = null;
}

export function paintBoard(state, canPlay, action, viewer) {
  const fresh = !game || game.round !== state.round || game.roomId !== state.roomId;
  if (fresh || game.phase !== state.phase || state.stunMsLeft) mapDialog.close();
  if (active && !canPlay) stopPan();
  if (game !== state) syncStun(canPlay && state.stunMsLeft, fresh);
  if (!fresh && game !== state) showSteps(state,viewer);
  const incremental = state.delta && state !== game;
  game = state;
  send = action;
  active = canPlay;
  const {width, height} = game;
  if (!game.delta) {
    opened.clear();
    marks.clear();
  }
  for (const c of game.revealed) opened.set(index(c), c);
  for (const m of game.marks) {
    if (m.state) marks.set(index(m), m.state);
    else marks.delete(index(m));
  }
  board.setAttribute("aria-label", t("지뢰찾기 보드 {width}열 {height}행", {width,height}));
  if (fresh) {
    buttons.clear();
    steps.replaceChildren();
    board.replaceChildren(steps);
    large = Math.max(width,height) > 16;
    virtual = width * height >= 1024 || Math.max(width,height) > 30;
    board.classList.remove("overview");
    overview = false;
    board.style.setProperty("--cols", width);
    board.style.setProperty("--rows", height);
    focusIndex = Math.floor(height/2)*width + Math.floor(width/2);
    syncControls();
    // Giant and Mega start at Expert's 16-column scale.
    columns = game.level === "giant" || game.level === "mega" ? 16 : width;
    board.style.setProperty("--visible-cols", columns);
    board.classList.toggle("fit", !large);
    pinch = scale = null;
    $("map-panel").hidden = $("map-jump").hidden = !large;
    $("map").style.setProperty("--map-ratio",width/height);
    $("map-size").textContent = `${width} × ${height}`;
    if (!virtual) for (let i = 0; i < width * height; i++) mount(i);
  } else if (incremental) {
    // The cursor sends just the cells that changed for this viewer.
    for (const change of [...game.revealed, ...game.marks]) {
      const i = index(change), button = buttons.get(i);
      if (button) paintCell(button, i);
    }
  } else {
    for (const [i, button] of buttons) paintCell(button, i);
  }
  if (large) updateMap();
  board.classList.toggle("ended", !active);
  $("tile-controls").hidden = !active;
  const flags = [...marks.values()].filter(m => m === "flag").length;
  const known = opened.size - game.revealedSafe;
  $("flags").textContent = Math.max(0, game.mineCount - known - flags);
  $("opened").textContent = game.revealedSafe + " / " + game.safeTotal;
  if (fresh) setZoom(1,{x:.5,y:.5});
  else renderWindow();
}
