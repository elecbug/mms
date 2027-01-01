import {playerAvatar} from "./avatar.js";
import {rewards as perkCatalog} from "./cat-catalog.js";
import {perkCondition, perkName} from "./perk-conditions.js";
import {botLevelNames, language, levels, matchCoins, t} from "./i18n.js";
import {config} from "./account.js";
import {icon} from "./icons.js";
import {$, api, confirmAction, el, imageURL, show, toast} from "./ui.js";
import {matchMusic, sound} from "./sound.js";
import {paintBoard, resetGrid} from "./board.js";
import {renderChat, resetChat, renderCatReactions, resetCatReactions} from "./chat.js";

let game, me, playerId, received, send;
let waitingRoom, returning, pendingButton, boardFocus;
let countdownDigit = 0;
let notice = "", connection = "";
const rules = {normal:"일반", hardcore:"하드코어"};
const eliminated = {mine:"지뢰", resign:"기권", disconnect:"연결 종료"};
const outcomes = {win:"승리", loss:"패배", draw:"무승부", abandoned:"중단"};

export function resetBoard(sender) {
  matchMusic(false);
  boardFocus = null;
  finishRoomAction();
  cancelAIPrompt();
  $("room-settings-dialog").close();
  waitingRoom = null;
  returning = false;
  send = sender;
  game = me = playerId = rewards = null;
  notice = "";
  $("waiting").hidden = $("arena").hidden = $("disconnect").hidden = true;
  $("invite").hidden = true;
  $("result-coins").hidden = true;
  for (const id of ["invite-code","seats","players","events","result-message","result-streak","result-coins-label","disconnect"]) {
    $(id).replaceChildren();
  }
  resetChat();
  resetGrid();
}

function text(id, value) {
  if ($(id).textContent !== String(value)) $(id).textContent = value;
}
function action(type, extra = {}) {
  return game && send({type, roomId:game.roomId, phase:game.phase, round:game.round, ...extra});
}

// Only the server can confirm a ready change. A chat or another seat's
// ready update can arrive first, so keep the original request pending.
function requestRoomAction(button, type, extra) {
  if (pendingButton || !action(type, extra)) return;
  pendingButton = button;
  button.disabled = true;
  button.setAttribute("aria-busy","true");
}
export function finishRoomAction() {
  if (!pendingButton) return;
  pendingButton.disabled = false;
  pendingButton.removeAttribute("aria-busy");
  pendingButton = null;
}
$("ready").onclick = $("rematch").onclick = event => {
  if (me) requestRoomAction(event.currentTarget, "ready", {ready: !me.ready, settingsVersion:game.settingsVersion || 0});
};
$("return-waiting").onclick = event => {
  returning = true;
  if (waitingRoom) render(waitingRoom,playerId);
  else requestRoomAction(event.currentTarget, "returnWaiting");
};

$("room-settings").onclick = () => {
  $("room-game-mode").value = game.gameMode;
  $("room-capacity").value = String(game.capacity);
  for (const option of $("room-capacity").options) option.disabled = Number(option.value) < game.players.length;
  const board = $("room-level");
  board.replaceChildren();
  for (const [key,name] of Object.entries(levels)) {
    const size = t("{width}×{height} · 지뢰 {mines}",config.levels[key]);
    board.add(new Option(t(name) + " · " + size,key));
  }
  board.value = game.level;
  show("room-settings-dialog");
};
$("room-settings-form").onsubmit = event => {
  event.preventDefault();
  $("room-settings-dialog").close();
  const gameMode = $("room-game-mode").value, capacity = Number($("room-capacity").value), level = $("room-level").value;
  if (gameMode !== game.gameMode || capacity !== game.capacity || level !== game.level) {
    action("settings", {settings:{gameMode,capacity,level}, settingsVersion:game.settingsVersion || 0, roster:game.roster});
  }
};

let aiPrompt;
function cancelAIPrompt() {
  if (!aiPrompt) return;
  aiPrompt = null;
  $("ai-options").hidden = true;
  $("confirm").close("cancel");
}

// Zero is a vote for automatic difficulty. Null means nobody has voted.
function proposedLevel(room) {
  const vote = room.players.find(p => p.botReady);
  return vote ? vote.botLevel || 0 : null;
}

function chooseLevel(proposal) {
  const slider = $("ai-level"), auto = $("ai-auto"), ticks = $("ai-ticks");
  const difficulties = config.botLevels;
  slider.max = difficulties.length;
  slider.value = proposal || 2;
  slider.disabled = auto.disabled = proposal !== null;
  $("ai-locked").hidden = proposal === null;
  ticks.replaceChildren(...difficulties.map((_,i) => el("span",i+1)));

  // Zero stays outside the slider so every stop is a playable level.
  let choice = proposal ?? 0;
  function describe(n) {
    choice = n;
    const name = botLevelNames[n];
    const label = !n ? t("자동 · 참가자 평균 점수") :
      name ? t("{n}단계 · {name}",{n,name:t(name)}) : t("AI {n}단계",{n});
    auto.setAttribute("aria-pressed", String(!n));
    slider.setAttribute("aria-valuetext", label);
    slider.style.setProperty("--fill", (n > 1 ? (n-1)/(difficulties.length-1)*100 : 0) + "%");
    text("ai-choice",label);
    for (const [i,tick] of [...ticks.children].entries()) tick.classList.toggle("selected",i+1 === n);
    const level = difficulties[n-1];
    if (!level) {
      $("ai-help").textContent = t("사람끼리 대전한 평균 점수에 따라 1~5단계 중에서 골라요. 모두 기록이 없으면 2단계로 시작해요.");
      return;
    }
    const help = level.mistake === 0 && game.gameMode === "normal" ?
      "기본 간격 {seconds}초 · 실수 확률 {chance}% · 추측으로 열 때는 지뢰를 밟을 수 있어요." :
      "기본 간격 {seconds}초 · 실수 확률 {chance}% · 어려운 수는 더 오래 생각해요.";
    $("ai-help").textContent = t(help,{seconds:level.paceMs/1000,chance:level.mistake});
  }
  slider.oninput = () => describe(slider.valueAsNumber);
  // On WebKit a tap on the current stop fires neither input nor click.
  slider.onpointerup = event => {
    if (!choice && !slider.disabled && event.isPrimary && event.button === 0) describe(slider.valueAsNumber);
  };
  auto.onclick = () => describe(choice ? 0 : slider.valueAsNumber);
  describe(choice);
  $("ai-options").hidden = false;
  return () => proposal ?? choice;
}

function aiStatsNotice() {
  return t(me.guest ? "게스트는 전적이 저장되지 않아요." : "내 전적의 ‘AI 대전’에만 기록돼요. 코인 보상은 AI 단계에 따라 달라져요.");
}

$("start-ai").onclick = async () => {
  if (game?.phase !== "waiting" || $("start-ai").inert || aiPrompt) return;
  const prompt = aiPrompt = game;
  const botCount = game.capacity - game.players.length;
  const title = botCount === 1 ? t("빈자리에 AI 1명을 추가할까요?") : t("빈자리에 AI {n}명을 추가할까요?", {n:botCount});
  const selectedLevel = chooseLevel(proposedLevel(game));
  const details = [aiStatsNotice()];
  if (game.players.length > 1) details.unshift(t("현재 참가자 모두가 동의하면 시작해요."));
  const accepted = await confirmAction(title, details.join(" "), t(game.players.length > 1 ? "동의하기" : "시작하기"));
  if (aiPrompt !== prompt) return;
  aiPrompt = null;
  $("ai-options").hidden = true;
  if (accepted) action("startAI", {botCount, botLevel:selectedLevel(), roster:prompt.roster});
};

function nameLabel(p) {
  const label = el("span", p.name, "player-name");
  if (p.bot && p.botLevel) label.append(el("span","Lv."+p.botLevel,"bot-level"));
  label.title = p.bot ? p.name + " · " + t("AI {n}단계",{n:p.botLevel}) : p.name + (p.guest ? t(" (게스트)") : "");
  return label;
}

function renderWaiting() {
  const quick = game.mode === "quick", full = game.players.length === game.capacity;
  const counting = game.countdownMsLeft > 0;
  $("countdown").hidden = !counting;
  $("waiting-prompt").hidden = counting;
  $("room-settings").hidden = counting || playerId !== game.hostId;
  $("share").hidden = quick || counting;
  $("switch-any").hidden = !quick || full;
  const offline = game.players.some(p => !p.connected);
  const votes = game.players.filter(p => p.botReady).length;
  $("start-ai").hidden = full;
  $("start-ai").disabled = offline || !!me.botReady;
  text("ai-label", t(me.botReady ? "AI 동의 완료" : "AI와 시작"));
  // Keep the proposal and the next action visible above the seats on phones.
  const voting = !full && !offline && votes > 0;
  $("waiting-prompt").classList.toggle("ai-vote",voting);
  let title = full ? t("대전 준비") : quick ? t("상대를 찾고 있어요") : t("친구를 기다리고 있어요");
  let hint = full ? t("모두 준비를 마치면 3초 뒤에 시작해요.") : quick ? t("같은 모드, 인원, 보드를 선택한 상대를 찾아요.") : t("친구에게 방 코드나 초대 링크를 보내세요.");
  if (!full && offline) hint = t("연결이 끊긴 플레이어를 기다린 후 AI를 추가할 수 있어요.");
  if (voting) {
    const count = t("동의 {votes}/{total}명", {votes, total:game.players.length});
    const level = proposedLevel(game);
    const difficulty = level ? t("AI {n}단계",{n:level}) : t("AI 자동");
    title = difficulty + " · " + count;
    hint = t(me.botReady ? "‘준비 취소’를 누르면 동의를 철회해요." : "동의하려면 ‘AI와 시작’을 눌러 주세요.");
  }
  text("waiting-title", title);
  text("waiting-text", hint);
  const seats = $("seats");
  seats.dataset.count = game.capacity;
  seats.replaceChildren();
  // Players keep their seat IDs even when the host reduces capacity.
  const ids = game.players.map(p => p.id);
  for (let n = 1; ids.length < game.capacity; n++) {
    if (!ids.includes("p"+n)) ids.push("p"+n);
  }
  for (const [index,id] of ids.sort().entries()) {
    const p = game.players.find(item => item.id === id);
    const slot = el("div",undefined,"rival " + id + (p ? "" : " absent"));
    slot.classList.toggle("bot-ready", !!p?.botReady && !counting);
    const state = !p ? t("입장 대기") : !p.connected ? t("연결 끊김") : counting ? t("준비 완료") :
      p.botReady ? t("AI 동의 완료") : p.ready ? t("준비 완료") : t("준비 중");
    slot.append(p ? playerAvatar(p) : el("span", "?", "unknown"),
      p ? nameLabel(p) : el("span",t("플레이어 ") + (index+1)), el("small", (p?.guest ? t("게스트 · ") : "") + state, p?.ready || counting ? "win" : ""));
    if (p?.id === playerId) slot.append(el("b",t("나"),"me"));
    if (id === game.hostId) slot.append(el("b",t("방장"),"host"));
    seats.append(slot);
    if (index === 0 && game.capacity === 2) seats.append(el("span","VS","vs"));
  }
  text("waiting-party", t("{mode} · {count}/{capacity}명", {mode:t(quick ? "공개 대전" : "비공개 대전"),count:game.players.length,capacity:game.capacity}));
  text("waiting-board", t("{width}×{height} · 지뢰 {mines}", {width:game.width,height:game.height,mines:game.mineCount}));
  $("ready").className = counting ? "secondary" : "primary";
  text("ready", me.ready ? t("준비 취소") : t("준비 완료"));
}

function renderScore() {
  const scores = $("players");
  scores.dataset.count = game.capacity;
  const items = game.players.map(p => {
    const box = el("div", undefined, "score " + p.id);
    box.classList.toggle("bot", !!p.bot);
    if (p.bot) box.dataset.level = p.botLevel;
    box.classList.toggle("out", !!p.eliminated);
    const label = el("div");
    label.append(nameLabel(p));
    if (p.id === playerId) label.append(el("b",t("나"),"me"));
    const stat = p.outcome ? t(outcomes[p.outcome]) : p.eliminated ? t(eliminated[p.eliminated])+t(" · 탈락") :
      p.connected ? t(p.openedSafe === 1 ? "1칸 · {combo} 콤보" : "{openedSafe}칸 · {combo} 콤보", p) : t("연결 끊김");
    const detail = el("small", stat, p.outcome || (p.eliminated ? "loss" : ""));
    if (!p.outcome && !p.eliminated && p.connected && game.capacity > 1) {
      // Narrow cards use the board's tile icon and a combo multiplier.
      // Keep the complete localized description for assistive technology.
      const compact = el("span", undefined, "score-counts");
      compact.setAttribute("aria-hidden","true");
      const grid = el("i");
      icon(grid,"grid");
      compact.append(grid, String(p.openedSafe), el("span","×" + p.combo));
      detail.title = stat;
      detail.append(compact);
    }
    label.append(detail);
    box.append(playerAvatar(p), label, el("strong", game.mode === "practice" ? t("{score}점",{score:p.score.toFixed(1)}) : p.score.toFixed(1)));
    return box;
  });
  if (game.capacity === 2) items.splice(1, 0, el("b", "VS", "vs"));
  scores.replaceChildren(...items);
}


function resultMessage() {
  const {reason, loserId, message} = game.result;
  if (language === "ko") return message;
  const name = game.players.find(p => p.id === loserId)?.name;
  const results = {
    clear:"All safe tiles cleared!", score:"All safe tiles are open.", draw:"The top scores are tied.",
    mine:"{name} hit a mine.", resign:"{name} resigned.", disconnect:"{name} ran out of time to reconnect.",
    abandoned:"All remaining players disconnected.", bots:"Only AI players remain."
  };
  return t(results[reason] || "Match over.", {name});
}

// The server sends the same underlying moves to both languages. Do not
// translate player names or parse numbers from a formatted announcement.
function eventMessage(event) {
  if (language === "ko") return event.message;
  const name = game.players.find(p => p.id === event.playerId)?.name || "Player";
  const {type, tiles, points} = event;
  if (type === "end") return resultMessage();
  if (type === "start") return tiles ? t("Opened {tiles} tiles at the center.", event) : "The center opened.";
  if (type === "hit") return points ? t("Mine hit! −{amount} pts", {amount:-points}) : "Mine hit!";
  if (type === "reveal" || type === "chord") {
    if (!tiles) return t("{name} opened a safe tile.", {name});
    return t(tiles === 1 ? "{name} · 1 tile +{score}" : "{name} · {tiles} tiles +{score}", {name,tiles,score:(points || 0).toFixed(1)});
  }
  const messages = {
    auto:"A safe tile opened automatically.", join:"{name} joined.", leave:"{name} left.",
    reconnect:"{name} reconnected.", disconnect:"{name} disconnected.",
    ready:"{name} is ready.", unready:"{name} cancelled ready.",
    mine:"{name} hit a mine.", resign:"{name} resigned."
  };
  return t(messages[type] || "Match updated.", {name});
}

window.addEventListener("mms-language", () => {
  text("connection", t(connection));
  if (game) render(game, playerId);
});

let rewards;
async function readRewards() {
  rewards = null;
  if (me.guest || game.mode === "practice" || game.result.reason === "abandoned") return;
  const human = !game.players.some(p => p.bot);
  const quick = human && game.mode === "quick";
  const won = me.outcome === "win";
  if (!human && !game.coinsEarned && !won) return;
  const {roomId, round} = game;
  try {
    const profile = await api("profile");
    if (game?.roomId !== roomId || game.round !== round || game.phase !== "ended") return;
    const endedAt = game.events.find(e => e.type === "end")?.atUnixMs;
    rewards = {
      quick, current:profile.quickStreak, best:profile.bestQuickStreak,
      unlocked:perkCatalog.filter(r => endedAt && profile.achievements?.[r.id]?.earnedAt === endedAt),
      perkConditions:profile.perkConditions
    };
    renderRewards();
  } catch { /* The result remains available if the profile cannot be loaded. */ }
}

function renderRewards() {
  const messages = [];
  if (game.players.some(p => p.bot)) messages.push(aiStatsNotice());
  if (rewards?.quick) {
    messages.push(t("공개 대전 · 현재 {current}연승 · 최고 {best}연승",rewards));
  }
  const summary = $("result-streak");
  summary.replaceChildren(messages.join("\n"));
  for (const reward of rewards?.unlocked || []) {
    summary.append(el("strong",t("업적 달성! {item}",{item:perkName(reward)})),
      el("span",perkCondition(reward,rewards),"unlock-condition"));
  }
  if (rewards?.unlocked.length) summary.append(el("span",t("로비의 업적에서 보상을 받으세요.")));
  summary.hidden = !summary.textContent;
}

function renderResult() {
  renderRewards();
  const practice = game.mode === "practice";
  const won = me.outcome === "win";
  text("result-title", practice ? won ? t("연습 성공!") : t("다시 도전!") : t(outcomes[me.outcome]));
  $("result-title").className = me.outcome;
  const winner = game.players.find(p=>p.outcome === "win");
  const leaders = game.players.filter(p => p.outcome === "draw").map(p => p.name);
  const message = leaders.length ? t("{names} 님이 공동 1위예요.", {names:leaders.join(", ")}) :
    !practice && winner && !won ? t("{name} 님이 승리했어요.",winner) : resultMessage();
  text("result-message", message);
  $("result-coins").hidden = !(game.coinsEarned > 0);
  text("result-coins-label",game.coinsEarned > 0 ? matchCoins(me.outcome,game.coinsEarned) : "");
  $("result-art").src = imageURL(won ? "trophy" : "mine");
  $("rematch").hidden = !practice;
  $("return-waiting").hidden = practice;
}

export function render(state, id) {
  const previous = game;
  // One player can reopen the room while others are reading their results.
  // Keep the final board on screen, but chat in the live waiting room.
  if (state !== previous) {
    if (state.phase === "waiting" && state.returnedBy && state.returnedBy !== id && !returning && previous?.phase === "ended" &&
        previous.roomId === state.roomId && previous.round === state.round) {
      waitingRoom = state;
      state = previous;
    } else {
      waitingRoom = null;
      if (state.phase !== "ended") returning = false;
    }
  }
  game = state;
  playerId = id;
  if (previous !== state) received = performance.now();
  const wasReady = me?.ready;
  me = game.players.find(p => p.id === playerId);
  if (pendingButton && (wasReady !== me.ready || previous.roomId !== game.roomId ||
      previous.phase !== game.phase || previous.round !== game.round || previous.roster !== game.roster ||
      previous.settingsVersion !== game.settingsVersion)) finishRoomAction();
  const waiting = game.phase === "waiting", ended = game.phase === "ended", practice = game.mode === "practice";
  if ($("room-settings-dialog").open && (!waiting || game.countdownMsLeft || game.hostId !== id ||
      previous?.roomId !== game.roomId || previous.roster !== game.roster)) {
    $("room-settings-dialog").close();
    if (waiting && !game.countdownMsLeft) toast(t("대기 인원이 바뀌었어요. 다시 확인해 주세요."));
  }
  if (waiting && previous?.phase === "waiting" && previous.roomId === game.roomId &&
      previous.settingsVersion !== game.settingsVersion) toast(t("방 설정이 바뀌었어요. 다시 준비해 주세요."));
  // Storage can coalesce the final move and an immediate return.
  if (waiting && game.lastResult && previous?.phase === "playing" &&
      previous.roomId === game.roomId && previous.round === game.round) {
    const {outcome, score, coinsEarned} = game.lastResult;
    const summary = t("이전 대전 · {outcome} · {score}점", {
      outcome:t(outcomes[outcome]), score:score.toFixed(1)
    });
    toast(coinsEarned > 0 ? summary + " · " + matchCoins(outcome,coinsEarned) : summary);
  }
  // Keep the prompt through chat updates, but never approve a new lineup.
  if (aiPrompt && (!waiting || aiPrompt.roomId !== game.roomId || aiPrompt.round !== game.round ||
      aiPrompt.roster !== game.roster || aiPrompt.players.length !== game.players.length || proposedLevel(aiPrompt) !== proposedLevel(game) ||
      game.players.some(p => !p.connected))) cancelAIPrompt();
  matchMusic(!waiting);
  const spectating = !ended && !!me.eliminated;
  text("room-title", t(practice ? "{mode} 연습" : "{mode} {capacity}인전", {mode:t(rules[game.gameMode]), capacity:game.capacity}));
  $("room").dataset.rules = game.gameMode;
  $("invite").hidden = game.mode !== "create";
  text("invite-code", game.roomId);
  $("waiting").hidden = !waiting;
  $("arena").hidden = waiting;
  // A finished room can return to the waiting screen with different
  // opponents under the same invite code. Do not carry over an old draft.
  if (waiting && !game.returnedBy && previous && (previous.phase !== "waiting" || previous.returnedBy)) resetChat();
  renderChat(waitingRoom || game, playerId, send, waiting);
  if (waiting) {
    if (!game.countdownMsLeft || previous?.roomId !== game.roomId || previous.roster !== game.roster) countdownDigit = 0;
    renderWaiting();
    resetGrid();
    if (previous?.phase === "ended") window.scrollTo(0,0);
  } else {
    const fresh = previous?.round !== game.round;
    renderScore();
    $("pool-panel").hidden = practice || ended || spectating;
    $("idle-label").hidden = $("idle").hidden = !game.idleMs;
    $("bonus-info").hidden = !!game.idleMs;
    $("pool-limit").hidden = !game.scoreLimit;
    if (game.scoreLimit) text("pool-limit", "/ " + game.scoreLimit);
    else text("bonus-info",t("다음 안전한 칸을 열면 획득해요."));
    $("practice-panel").hidden = !practice || ended;
    text("practice-info", (game.gameMode === "normal" ? t("지뢰를 밟으면 잠시 행동이 막힌 뒤 연습을 계속할 수 있어요.") : t("지뢰를 밟으면 연습이 끝나요.")) + t(" 전적에 반영되지 않아요."));
    $("spectator").hidden = !spectating;
    if (spectating) text("spectator-info", t("이번 대전에서 탈락했어요. 남은 경기와 결과를 볼 수 있어요."));
    $("result").hidden = !ended;
    $("arena").classList.toggle("end", ended);
    $("arena").classList.toggle("solo", practice);
    $("arena").classList.toggle("multi", game.capacity > 2);
    $("resign").hidden = ended || spectating;
    $("events").replaceChildren(...game.events.slice().reverse().map(ev => el("li", eventMessage(ev), ev.type === "hit" ? "loss" : ev.playerId || ev.type)));
    paintBoard(game,!ended && !spectating,action,playerId);
    if (previous?.phase === "waiting" && document.activeElement !== $("chat-input")) window.scrollTo(0,0);
    if (ended) {
      if (fresh || previous?.phase !== "ended") readRewards();
      renderResult();
      if (previous?.phase === "playing") sound(me.outcome === "win" ? "win" : "loss");
    } else if (fresh) sound("start");
    else if (!game.stunMsLeft && game.revealedSafe > previous.revealedSafe) {
      sound(game.revealedSafe - previous.revealedSafe > 1 ? "flood" : "reveal");
    }
  }
  renderCatReactions(waitingRoom || game, playerId, waiting);
  updateTime();
}

export function setConnection(message, online, interactive = online) {
  if (!interactive) {
    // Making the arena inert releases keyboard focus during a handshake.
    if ($("board").contains(document.activeElement)) boardFocus = document.activeElement;
    finishRoomAction();
    cancelAIPrompt();
    $("map-dialog").close();
    $("room-settings-dialog").close();
    resetCatReactions();
  }
  connection = message;
  text("connection", t(message));
  $("connection").classList.toggle("online", online);
  $("arena").inert = $("waiting").inert = !interactive;
  if (interactive && boardFocus) {
    if (boardFocus.isConnected && !document.hidden && document.activeElement === document.body) {
      boardFocus.focus({preventScroll:true});
    }
    boardFocus = null;
  }
  notice = interactive ? "" : message;
  updateTime();
}
function updateTime() {
  if ($("room").hidden) return;
  const delta = performance.now() - received;
  const playing = game?.phase === "playing";
  const absent = playing ? game.players.filter(p => p.id !== playerId && !p.connected && !p.eliminated) : [];
  const reconnecting = absent.map(p => p.name+" "+Math.max(0, Math.ceil(((p.graceMsLeft ?? 0)-delta)/1000))+t("초"));
  const status = t(notice) || (absent.length ? t("재접속 대기 · ") + reconnecting.join(" · ") : "");
  $("disconnect").hidden = !status;
  text("disconnect", status);
  if (!notice && game?.phase === "waiting" && game.countdownMsLeft > 0) {
    const left = Math.max(0,game.countdownMsLeft-delta);
    const digit = Math.min(3,Math.max(1,Math.ceil(left/1000)));
    // A delayed room update can briefly raise the estimate by a digit.
    if (!countdownDigit || digit < countdownDigit) {
      countdownDigit = digit;
      $("countdown-number").replaceChildren(el("span",digit));
      sound("countdown");
    }
    $("countdown-bar").value = left;
  }
  if (!game || game.phase === "waiting") return;
  const elapsed = Math.floor((game.elapsedMs + (playing ? delta : 0))/1000);
  text("clock", [Math.floor(elapsed/60),elapsed%60].map(n => String(n).padStart(2,"0")).join(":"));
  if (!playing || !game.scoreRate || me.eliminated) return;
  const amount = game.scorePool + game.scoreRate * (game.idleMs ? Math.min(game.idleMsLeft,delta) : delta)/1000;
  const factor = 1 + Math.min(5,me.combo) * .1;
  if (game.scoreLimit) {
    // Normal caps the shared pot and multiplies only the move's base.
    const bonus = Math.min(game.scoreLimit,amount);
    const oneTile = game.actionPoints * factor + game.cellBonus + bonus;
    text("pool",bonus.toFixed(1));
    text("multiplier",t("콤보 ×{factor}",{factor:factor.toFixed(1)}));
    text("bonus-info",t("지금 한 칸 열면 +{score}점",{score:(Math.round(oneTile*10)/10).toFixed(1)}));
  } else {
    text("pool", (amount*factor).toFixed(1));
    text("multiplier", "×" + factor.toFixed(1));
  }
  if (game.idleMs) {
    const left = Math.max(0, game.idleMsLeft - delta);
    $("idle").value = left/game.idleMs;
    text("idle-left", (left/1000).toFixed(1) + t("초"));
  }
}
setInterval(updateTime,100);
