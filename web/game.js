import {$, el, picture, sound, toast} from "./ui.js";
import {paintBoard, resetGrid} from "./board.js";

let game, me, playerId, received, send;
let notice = "";
const rules = {normal:"일반", hardcore:"하드코어"};
const eliminated = {mine:"지뢰", resign:"기권", disconnect:"연결 종료"};
const outcomes = {win:"승리", loss:"패배", draw:"무승부", abandoned:"중단"};

export function resetBoard(sender) {
  send = sender;
  game = null;
  notice = "";
  $("waiting").hidden = $("arena").hidden = $("disconnect").hidden = true;
  $("invite").hidden = true;
  resetGrid();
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

function avatar(id) {
  const img = picture(id === "p2" ? "gold" : "blue");
  img.className = "avatar";
  return img;
}
function nameLabel(p) {
  const label = el("span", p.name, "player-name");
  label.title = p.name + (p.guest ? " (게스트)" : "");
  return label;
}

function renderWaiting() {
  const quick = game.mode === "quick", full = game.players.length === game.capacity;
  text("waiting-title", full ? "대전 준비" : quick ? "상대를 찾고 있어요" : "친구를 기다리고 있어요");
  text("waiting-text", full ? "모두 준비를 마치면 시작해요." : quick ? "같은 모드, 인원, 보드를 선택한 상대를 찾아요." : "친구에게 방 코드나 초대 링크를 보내세요.");
  $("share").hidden = quick;
  const seats = $("seats");
  seats.dataset.count = game.capacity;
  seats.replaceChildren();
  for (let n = 1; n <= game.capacity; n++) {
    const id = "p"+n;
    const p = game.players.find(item => item.id === id);
    const slot = el("div",undefined,"rival " + id + (p ? "" : " absent"));
    const state = !p ? "입장 대기" : !p.connected ? "연결 끊김" : p.ready ? "준비 완료" : "준비 중";
    slot.append(p ? avatar(id) : el("span", "?", "unknown"),
      p ? nameLabel(p) : el("span","플레이어 " + n), el("small", (p?.guest ? "게스트 · " : "") + state, p?.ready ? "win" : ""));
    if (p?.id === playerId) slot.append(el("b","나","me"));
    seats.append(slot);
    if (n === 1 && game.capacity === 2) seats.append(el("span","VS","vs"));
  }
  text("waiting-info", `${quick ? "빠른 대전" : "친구 대전"} · ${game.players.length}/${game.capacity}명 · ${game.width}×${game.height} · 지뢰 ${game.mineCount}개`);
  text("ready", me.ready ? "준비 취소" : "준비 완료");
}

function renderScore() {
  const scores = $("players");
  scores.dataset.count = game.capacity;
  const items = game.players.map(p => {
    const box = el("div", undefined, "score " + p.id);
    box.classList.toggle("out", !!p.eliminated);
    const label = el("div");
    label.append(nameLabel(p));
    if (p.id === playerId) label.append(el("b","나","me"));
    const stat = p.outcome ? outcomes[p.outcome] : p.eliminated ? eliminated[p.eliminated]+" · 탈락" :
      p.connected ? `${p.openedSafe}칸 · ${p.combo} 콤보` : "연결 끊김";
    label.append(el("small", stat, p.outcome || (p.eliminated ? "loss" : "")));
    box.append(avatar(p.id), label, el("strong", p.score.toFixed(1) + (game.mode === "practice" ? "점" : "")));
    return box;
  });
  if (game.capacity === 2) items.splice(1, 0, el("b", "VS", "vs"));
  scores.replaceChildren(...items);
}

function renderResult() {
  const practice = game.mode === "practice";
  const won = me.outcome === "win";
  text("result-title", practice ? won ? "연습 성공!" : "다시 도전!" : outcomes[me.outcome]);
  $("result-title").className = me.outcome;
  const winner = game.players.find(p=>p.outcome === "win");
  const leaders = game.players.filter(p => p.outcome === "draw").map(p => p.name);
  const message = leaders.length ? leaders.join(", ")+" 님이 공동 1위예요." :
    !practice && winner && !won ? winner.name+" 님이 승리했어요." : game.result.message;
  text("result-message", message);
  $("result-art").src = "/assets/" + (won ? "trophy" : "mine") + ".svg";
  text("rematch", practice ? "다시 연습" : me.ready ? "준비 취소" : "다시 대전");
  const absent = game.players.some(p => !p.connected);
  const count = game.players.filter(p => p.ready).length;
  $("rematch").disabled = absent;
  text("rematch-message", practice ? "" : absent ? "자리를 비운 플레이어가 있어요." :
    count ? `다시 대전 준비 · ${count}/${game.capacity}명` : "모두 선택하면 시작해요.");
}

export function render(state, id) {
  const previous = game;
  game = state;
  playerId = id;
  received = performance.now();
  me = game.players.find(p => p.id === playerId);
  const waiting = game.phase === "waiting", ended = game.phase === "ended", practice = game.mode === "practice";
  const spectating = !ended && !!me.eliminated;
  text("room-title", rules[game.gameMode] + (practice ? " 연습" : ` ${game.capacity}인전`));
  $("room").dataset.rules = game.gameMode;
  $("invite").hidden = game.mode !== "create";
  text("invite-code", game.roomId);
  $("waiting").hidden = !waiting;
  $("arena").hidden = waiting;
  if (waiting) {
    renderWaiting();
    resetGrid();
  } else {
    const fresh = previous?.round !== game.round;
    renderScore();
    $("pool-panel").hidden = practice || ended || spectating;
    $("idle-label").hidden = $("idle").hidden = !game.idleMs;
    $("bonus-info").hidden = !!game.idleMs;
    $("practice-panel").hidden = !practice || ended;
    text("practice-info", (game.gameMode === "normal" ? "지뢰를 밟아도 계속 연습할 수 있어요." : "지뢰를 밟으면 연습이 끝나요.") + " 전적에 반영되지 않아요.");
    $("spectator").hidden = !spectating;
    if (spectating) text("spectator-info", "이번 대전에서 탈락했어요. 남은 경기와 결과를 볼 수 있어요.");
    $("result").hidden = !ended;
    $("arena").classList.toggle("end", ended);
    $("arena").classList.toggle("solo", practice);
    $("arena").classList.toggle("multi", game.capacity > 2);
    $("resign").hidden = ended || spectating;
    $("events").replaceChildren(...game.events.slice().reverse().map(ev => el("li", ev.message, ev.type === "hit" ? "loss" : ev.playerId || ev.type)));
    paintBoard(game,!ended && !spectating,action);
    const latest = game.events.at(-1);
    if (ended) {
      renderResult();
      if (previous?.phase === "playing") sound(me.outcome === "win" ? "win" : "loss");
    } else if (fresh) sound("start");
    else if (latest?.type === "hit" && latest.atUnixMs !== previous.events.at(-1)?.atUnixMs) {
      toast(latest.message);
      sound("loss");
    } else if (game.revealedSafe > previous.revealedSafe) sound("click");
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
  const absent = playing ? game.players.filter(p => p.id !== playerId && !p.connected && !p.eliminated) : [];
  const reconnecting = absent.map(p => p.name+" "+Math.max(0, Math.ceil(((p.graceMsLeft ?? 0)-delta)/1000))+"초");
  const status = notice || (absent.length ? "재접속 대기 · " + reconnecting.join(" · ") : "");
  $("disconnect").hidden = !status;
  text("disconnect", status);
  if (!game || game.phase === "waiting") return;
  const elapsed = Math.floor((game.elapsedMs + (playing ? delta : 0))/1000);
  text("clock", [Math.floor(elapsed/60),elapsed%60].map(n => String(n).padStart(2,"0")).join(":"));
  if (!playing || !game.scoreRate || me.eliminated) return;
  const amount = game.scorePool + game.scoreRate * (game.idleMs ? Math.min(game.idleMsLeft,delta) : delta)/1000;
  const factor = 1 + Math.min(5,me.combo) * .1;
  text("pool", (amount*factor).toFixed(1));
  text("multiplier", "×" + factor.toFixed(1));
  if (game.idleMs) {
    const left = Math.max(0, game.idleMsLeft - delta);
    $("idle").value = left/game.idleMs;
    text("idle-left", (left/1000).toFixed(1) + "초");
  }
}
setInterval(updateTime,100);
