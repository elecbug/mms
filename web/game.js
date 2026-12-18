import {$, el, picture, sound, toast} from "./ui.js";
import {icon} from "./icons.js";

const board = $("board");
const tools = [...document.querySelectorAll("[data-tool]")];
let game, me, playerId, received, send;
let revealed, marks;
let tool = "reveal";
let focusIndex = 0;
let zoomed = false;
let notice = "";

export function resetBoard(sender) {
  send = sender;
  game = null;
  notice = "";
  $("waiting").hidden = $("arena").hidden = $("disconnect").hidden = true;
  $("invite").hidden = true;
  board.replaceChildren();
  zoom(false);
}

function text(id, value) {
  if ($(id).textContent !== String(value)) $(id).textContent = value;
}
function action(type, extra = {}) {
  if (game) send({type, round: game.round, ...extra});
}
function toggleReady() {
  if (game && me) action("ready", {ready: !me.ready});
}
$("ready").onclick = $("rematch").onclick = toggleReady;

function setTool(name) {
  tool = name;
  for (const btn of tools) btn.setAttribute("aria-pressed", String(btn.dataset.tool === name));
}
for (const btn of tools) btn.onclick = () => setTool(btn.dataset.tool);

function zoom(value) {
  zoomed = value;
  board.classList.toggle("zoomed", value);
  $("zoom").setAttribute("aria-pressed", String(value));
  $("zoom").title = value ? "보드 축소" : "보드 확대";
  $("zoom").setAttribute("aria-label", $("zoom").title);
  icon($("zoom").firstElementChild, value ? "shrink" : "zoom");
}
$("zoom").onclick = () => {
  zoom(!zoomed);
  const view = $("viewport");
  view.scrollLeft = (view.scrollWidth - view.clientWidth) / 2;
  view.scrollTop = (view.scrollHeight - view.clientHeight) / 2;
};

function activate(i, mode) {
  if (game?.phase !== "playing") return;
  const cell = revealed.get(i);
  const mark = marks.get(i);
  const pos = {x: i % game.width, y: Math.floor(i / game.width)};
  if (mode === "cycle" || mode === "flag" || mode === "question") {
    if (cell) return;
    const state = mode === "cycle" ? ({flag: "question", question: ""})[mark] ?? "flag" : mark === mode ? "" : mode;
    action("mark", {...pos, state});
    sound("flag");
    return;
  }
  if (cell?.value > 0) {
    action("chord", pos);
  } else if (mode === "chord") {
    toast("주변을 열려면 숫자가 있는 칸을 선택하세요.");
  } else if (!cell) {
    if (mark === "flag") return toast("먼저 깃발을 지워 주세요.");
    action("reveal", pos);
  }
}

function focusCell(i, focus = false) {
  if (board.children[focusIndex]) board.children[focusIndex].tabIndex = -1;
  focusIndex = i;
  board.children[i].tabIndex = 0;
  if (focus) board.children[i].focus();
}

board.addEventListener("click", event => {
  const cell = event.target.closest(".cell");
  if (!cell || event.detail > 1) return;
  const i = Number(cell.dataset.i);
  focusCell(i);
  activate(i, tool);
});
board.addEventListener("contextmenu", event => {
  event.preventDefault();
  const cell = event.target.closest(".cell");
  if (cell) activate(Number(cell.dataset.i), "cycle");
});
board.addEventListener("keydown", event => {
  const i = Number(event.target.dataset.i);
  if (!Number.isInteger(i)) return;
  const w = game.width;
  const next = {
    ArrowLeft: i % w ? i - 1 : i,
    ArrowRight: i % w < w - 1 ? i + 1 : i,
    ArrowUp: i >= w ? i - w : i,
    ArrowDown: i + w < board.children.length ? i + w : i,
    Home: i - i % w, End: i - i % w + w - 1
  }[event.key];
  if (next !== undefined) {
    event.preventDefault();
    focusCell(next, true);
  } else if (event.key.toLowerCase() === "f" && !event.ctrlKey && !event.metaKey) {
    event.preventDefault();
    if (!event.repeat) activate(i, "cycle");
  }
});
document.addEventListener("keydown", event => {
  if (game?.phase !== "playing" || document.querySelector("dialog[open]") || event.ctrlKey || event.metaKey) return;
  if (/^[1-4]$/.test(event.key)) setTool(tools[Number(event.key)-1].dataset.tool);
});

function buildBoard() {
  const {width, height} = game;
  setTool("reveal");
  zoom(false);
  board.style.setProperty("--cols", width);
  board.style.setProperty("--rows", height);
  focusIndex = Math.max(0, (Math.floor(height / 2) - 1) * width + Math.floor(width / 2) - 1);
  const cells = [];
  for (let i = 0; i < width * height; i++) {
    const button = el("button");
    button.dataset.i = i;
    button.tabIndex = i === focusIndex ? 0 : -1;
    cells.push(button);
  }
  board.replaceChildren(...cells);
}

// Keep the same button nodes throughout a round. This preserves keyboard focus
// and scroll position even if the opponent is making several moves per second.
function paintBoard() {
  const index = cell => cell.y * game.width + cell.x;
  revealed = new Map(game.revealed.map(c => [index(c), c]));
  marks = new Map(game.marks.map(m => [index(m), m.state]));
  for (let i = 0; i < board.children.length; i++) {
    const cell = board.children[i], c = revealed.get(i), mark = marks.get(i);
    const key = c ? c.value + ":" + c.openedBy : mark || "closed";
    if (cell.dataset.view === key) continue;
    cell.dataset.view = key;
    cell.className = "cell";
    cell.replaceChildren();
    let label = "닫힘";
    if (c) {
      cell.classList.add("open", c.openedBy || "unclaimed");
      if (c.value === -1) {
        label = "지뢰";
        cell.classList.add("mine");
        cell.append(picture("mine"));
      } else if (c.value > 0) {
        label = c.value + " · 주변 지뢰 수";
        cell.classList.add("n" + c.value);
        cell.textContent = c.value;
      } else label = "빈 칸";
    } else if (mark === "flag") {
      cell.classList.add("flag");
      cell.append(picture("flag"));
      label = "깃발";
    } else if (mark === "question") {
      cell.classList.add("question");
      cell.textContent = "?";
      label = "? 물음표";
    }
    cell.setAttribute("aria-label", `${label}, ${Math.floor(i / game.width)+1}행 ${i % game.width+1}열`);
  }
  const ended = game.phase === "ended";
  board.classList.toggle("ended", ended);
  $("tools").hidden = ended;
  text("flags", game.mineCount - game.marks.filter(m => m.state === "flag").length);
  text("opened", game.revealedSafe + " / " + game.safeTotal);
}

function avatar(id) { return picture(id === "p1" ? "blue" : "gold"); }
function nameLabel(p) {
  const label = el("span", p.name, "player-name");
  label.title = p.name;
  if (p.guest) label.title += " (게스트)";
  return label;
}
function renderWaiting() {
  const quick = game.mode === "quick", alone = game.players.length < 2;
  const status = alone ? (quick ? "상대를 찾고 있어요" : "친구를 기다리고 있어요") : "대전 준비";
  text("waiting-title", status);
  text("waiting-text", !quick && alone ? "친구에게 방 코드나 초대 링크를 보내세요." : "두 사람 모두 준비를 마치면 시작해요.");
  $("share").hidden = quick;
  for (const id of ["p1","p2"]) {
    const slot = $(id === "p1" ? "host" : "opponent");
    const p = game.players.find(item => item.id === id);
    slot.className = "rival " + id + (p ? "" : " absent");
    const state = !p ? "입장 대기" : !p.connected ? "연결 끊김" : p.ready ? "준비 완료" : "준비 중";
    slot.replaceChildren(p ? avatar(id) : el("span", "?", "unknown"),
      p ? nameLabel(p) : el("span","상대방"), el("small", (p?.guest ? "게스트 · " : "") + state, p?.ready ? "win" : ""));
    if (p?.id === playerId) slot.append(el("b","나","me"));
  }
  text("waiting-info", `${game.width} × ${game.height}  ·  지뢰 ${game.mineCount}개`);
  text("ready", me.ready ? "준비 취소" : "준비 완료");
}
function renderScore() {
  const scores = $("players");
  const items = game.players.map(p => {
    const box = el("div", undefined, "score " + p.id);
    const label = el("div");
    label.append(nameLabel(p));
    if (p.id === playerId) label.append(el("b","나","me"));
    const stat = p.connected ? `${p.openedSafe}칸 · ${p.combo} 콤보` : "연결 끊김";
    label.append(el("small", stat));
    box.append(avatar(p.id), label, el("strong", game.mode === "practice" ? game.revealedSafe + " / " + game.safeTotal : p.score.toFixed(1)));
    return box;
  });
  if (items.length === 2) items.splice(1, 0, el("b", "VS", "vs"));
  scores.replaceChildren(...items);
}
function renderResult() {
  const practice = game.mode === "practice";
  const won = game.result.winnerId === playerId;
  const draw = game.result.reason === "draw" || game.result.reason === "abandoned";
  text("result-title", won ? (practice ? "연습 성공!" : "승리!") : draw ? "무승부" : practice ? "다시 도전!" : "패배");
  $("result-title").className = draw ? "draw" : won ? "win" : "loss";
  text("result-message", game.result.message);
  $("result-art").src = "/assets/" + (won ? "trophy" : "mine") + ".svg";
  text("rematch", practice ? "다시 연습" : me.ready ? "준비 취소" : "다시 대전");
  const opponent = game.players.find(p => p.id !== playerId);
  const unavailable = !practice && !opponent?.connected;
  $("rematch").disabled = unavailable;
  text("rematch-message", practice ? "" : unavailable ? "상대가 나갔어요." :
    me.ready ? "상대의 준비를 기다리고 있어요." : opponent.ready ? "상대가 다시 대전을 원해요." : "두 사람 모두 선택하면 시작해요.");
}

export function render(state, id) {
  const previous = game;
  game = state;
  playerId = id;
  received = performance.now();
  me = game.players.find(p => p.id === playerId);
  const waiting = game.phase === "waiting", ended = game.phase === "ended", practice = game.mode === "practice";
  text("room-title", {create: "친구 대전", practice: "혼자 연습", quick: "빠른 대전"}[game.mode]);
  $("invite").hidden = game.mode !== "create";
  text("invite-code", game.roomId);
  $("waiting").hidden = !waiting;
  $("arena").hidden = waiting;
  if (waiting) renderWaiting();
  else {
    const fresh = previous?.round !== game.round || !board.children.length;
    if (fresh) buildBoard();
    renderScore();
    paintBoard();
    $("pool-panel").hidden = practice || ended;
    $("practice-panel").hidden = !practice || ended;
    $("result").hidden = !ended;
    $("arena").classList.toggle("end", ended);
    $("arena").classList.toggle("solo", practice);
    $("resign").hidden = ended;
    $("events").replaceChildren(...game.events.slice().reverse().map(ev => el("li", ev.message, ev.playerId || ev.type)));
    if (ended) {
      renderResult();
      if (previous?.phase === "playing") sound(game.result.winnerId === playerId ? "win" : "loss");
    } else if (fresh) sound("start");
    else if (game.revealedSafe > previous.revealedSafe) sound("click");
  }
  updateTime();
}

export function setConnection(message, online) {
  text("connection", message);
  $("connection").classList.toggle("online", online);
  $("arena").inert = $("waiting").inert = !online;
  notice = online ? "" : message;
  updateTime();
}
function updateTime() {
  if ($("room").hidden) return;
  const delta = performance.now() - received;
  const playing = game?.phase === "playing";
  const peer = game?.players.find(p => p.id !== playerId && !p.connected);
  const grace = Math.max(0, Math.ceil(((peer?.graceMsLeft ?? 0) - delta)/1000));
  const status = notice || (peer && playing ? "상대방 재접속 대기 · " + grace + "초" : "");
  $("disconnect").hidden = !status;
  text("disconnect", status);
  if (!game || game.phase === "waiting") return;
  const elapsed = Math.floor((game.elapsedMs + (playing ? delta : 0))/1000);
  text("clock", [Math.floor(elapsed/60),elapsed%60].map(n => String(n).padStart(2,"0")).join(":"));
  if (!playing || !game.idleMs) return;
  const left = Math.max(0, game.idleMsLeft - delta);
  const amount = game.scorePool + game.scoreRate * Math.min(game.idleMsLeft,delta)/1000;
  const factor = 1 + Math.min(5,me.combo) * .1;
  text("pool", (amount*factor).toFixed(1));
  text("multiplier", "×" + factor.toFixed(1));
  $("idle").value = left/game.idleMs;
  text("idle-left", (left/1000).toFixed(1) + "초");
}
setInterval(updateTime,100);
