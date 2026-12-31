import {levels, t} from "./i18n.js";
import "./presence.js";
import {$, api, confirmAction, el, saveRoom, sessionMarker, setting, show, toast} from "./ui.js";
import "./sound.js";
import {config, ensurePlayer, loadSession, requirePrivateLogin} from "./account.js";
import {finishRoomAction, render, resetBoard, setConnection} from "./game.js";
import {lobbySearch, waitingSearch} from "./open-match.js";
import {setupPerkNotices} from "./perk-notice.js";

let socket, roomId, playerId, state, lookup;
let connecting = false, leaving = false;
let retryTimer, attempt = 0;
let pauseTimer, resultSeq, practiceVersion, pausedSeq, pausedPractice;
let compactCells = true;
let selectedMode = "create";

const tips = [
  "깃발과 물음표는 나에게만 보여요.",
  "열린 빈칸을 더블클릭하면 연결된 영역이 펼쳐져요.",
  "일반 모드에서 내가 밟은 지뢰는 나에게만 보여요.",
  "큰 보드는 지도를 눌러 원하는 곳으로 이동하세요.",
  "공개 대전에서 ‘열린 방 바로 입장’을 누르면 조건 없이 참여할 수 있어요.",
  "오른쪽 클릭이나 F 키로 깃발, 물음표, 지우기를 전환해요.",
  "안전한 칸을 연속으로 열면 최대 1.5배 보너스를 받아요."
];
let tipIndex = 0;
window.addEventListener("mms-language", () => { $("tip-text").textContent = t(tips[tipIndex]); });
$("tip").onclick = () => {
  tipIndex = (tipIndex + 1) % tips.length;
  $("tip-text").textContent = t(tips[tipIndex]);
};
$("privacy").onclick = () => show("policy");
$("help").onclick = async () => {
  try {
    if (!config) await loadSession();
    show("guide");
  } catch (e) { toast(e.message); }
};

function matchDialog(publicMatch, focus) {
  if (lookup) finishLookup("idle");
  $("match-title").textContent = t(publicMatch ? "공개 대전" : "비공개 대전");
  $("public-options").hidden = !publicMatch;
  $("private-options").hidden = publicMatch;
  if (publicMatch) lobbySearch();
  show("match-dialog");
  $(focus).focus();
}

async function privateMatch(code) {
  try {
    if (!await requirePrivateLogin()) return;
    if (code !== undefined) joinDialog(code);
    else matchDialog(false, "create");
  } catch (err) { toast(err.message); }
}

async function settings(mode) {
  try {
    if (!config) await loadSession();
    if (lookup) return;
    $("match-dialog").close();
    selectedMode = mode;
    const practice = mode === "practice";
    const quick = mode === "quick";
    $("settings-back").hidden = practice;
    $("settings-title").textContent = t(practice ? "혼자 연습" : quick ? "상대 찾기" : "방 만들기");
    $("settings-sub").textContent = practice ? t("시간 제한 없이 연습해요. 전적에 반영되지 않아요.") : quick ? t("모드, 인원, 보드가 같은 사람끼리 매칭돼요.") : t("방을 만든 다음 초대 링크나 코드를 공유하세요.");
    $("start").textContent = t(practice ? "연습 시작" : quick ? "상대 찾기" : "방 만들기");
    $("party").hidden = $("party").disabled = practice;
    const form = $("settings-form").elements;
    form.gameMode.value = setting(mode+":rules") === "hardcore" ? "hardcore" : "normal";
    const capacity = setting(mode+":players");
    form.capacity.value = ["2","3","4"].includes(capacity) ? capacity : "2";
    const saved = setting(mode+":level");
    const selected = Object.hasOwn(levels,saved) ? saved : practice ? "easy" : "normal";
    const list = $("levels");
    list.replaceChildren(el("legend", t("보드 선택")));
    for (const [key, label] of Object.entries(levels)) {
      const rule = config.levels[key];
      const row = el("label");
      const radio = el("input");
      radio.type = "radio";
      radio.name = "level";
      radio.value = key;
      radio.checked = key === selected;
      row.append(radio, el("span", t(label)), el("small", t("{width}×{height} · 지뢰 {mines}", rule)));
      list.append(row);
    }
    show("settings");
    $("settings-scroll").scrollTop = 0;
  } catch (e) { toast(e.message); }
}

function joinDialog(code = "") {
  $("match-dialog").close();
  $("code").value = code;
  show("join-dialog");
  $("code").focus();
}

$("quick").onclick = () => matchDialog(true, "join-any");
$("private").onclick = () => privateMatch();
$("practice").onclick = () => settings("practice");
$("find").onclick = () => settings("quick");
$("create").onclick = () => settings("create");
$("join").onclick = () => joinDialog();
$("settings-back").onclick = () => {
  $("settings").close();
  const quick = selectedMode === "quick";
  matchDialog(quick, quick ? "find" : "create");
};
$("join-back").onclick = () => {
  $("join-dialog").close();
  matchDialog(false, "join");
};
$("join-any").onclick = async () => {
  if (lookup || connecting || !$("room").hidden || $("public-options").hidden) return;
  // Keep the chooser open until a seat is confirmed so retry stays in place.
  const request = {mode:"any"};
  lookup = request;
  lobbySearch("searching");
  try {
    await ensurePlayer();
    if (lookup === request && $("match-dialog").open && !config.user?.suspendUntil) connect(request);
  } catch (err) {
    if (lookup === request) finishLookup("failed",err.message);
  }
};
$("match-dialog").addEventListener("close", () => {
  if (lookup && !$("match-dialog").open) finishLookup("idle");
});

function finishLookup(status, message) {
  lookup = null;
  // The server might have assigned a seat while the user closed the
  // dialog. Explicitly release it before disconnecting in that case.
  if (status === "idle") send({type:"leave"});
  disconnect();
  lobbySearch(status,message);
}

$("switch-any").onclick = () => {
  if ($("switch-any").dataset.status !== "searching" && send({type:"any"})) waitingSearch("searching");
};
$("settings-form").onsubmit = e => {
  e.preventDefault();
  if (lookup) return;
  const {gameMode,capacity,level} = Object.fromEntries(new FormData(e.currentTarget));
  setting(selectedMode+":rules",gameMode);
  setting(selectedMode+":level",level);
  if (capacity) setting(selectedMode+":players",capacity);
  $("settings").close();
  enter({mode:selectedMode, gameMode, capacity:Number(capacity || 1), level});
};
$("join-form").onsubmit = e => {
  e.preventDefault();
  $("join-dialog").close();
  enter({mode:"join", room:$("code").value.trim().toUpperCase()});
};
$("code").oninput = e => { e.target.value = e.target.value.toUpperCase(); };

function showRoom(request) {
  setupPerkNotices(false);
  $("toast").hidden = true;
  $("lobby").hidden = true;
  $("customize").hidden = $("open-shop").hidden = true;
  $("room").hidden = false;
  $("room-title").textContent = t("게임방");
  roomId = request.mode === "resume" ? request.room : "";
  state = null;
  attempt = 0;
  resetBoard(send);
  window.scrollTo(0,0);
}

async function enter(request) {
  if (lookup || connecting || !$("room").hidden) return;
  connecting = true;
  $("lobby").inert = true;
  try {
    if (request.mode === "create" || request.mode === "join") {
      if (!await requirePrivateLogin()) return;
    } else if (request.mode !== "resume") await ensurePlayer();
    if (config.user?.suspendUntil) return;
    showRoom(request);
    connect(request);
  } catch (err) { lobby(err.message); }
  finally { connecting = false; $("lobby").inert = false; }
}

// A newer tab might take the seat while practice or a solo result is offline.
function suspendRoom() {
  if (resultSeq) {
    pausedSeq = resultSeq;
    setting("resultSeq",pausedSeq,true);
  } else if (practiceVersion) {
    pausedPractice = practiceVersion;
    setting("practiceVersion",pausedPractice,true);
  }
  disconnect();
}

function schedulePause(seq, version) {
  clearTimeout(pauseTimer);
  resultSeq = seq;
  practiceVersion = version;
  if (leaving || !(seq || version)) return;
  // A hidden page may have already scheduled a reconnect.
  if (socket?.readyState !== WebSocket.OPEN) {
    if (document.hidden) suspendRoom();
    return;
  }
  const delay = document.hidden ? 60000 : version ? 300000 : 120000;
  pauseTimer = setTimeout(() => {
    if (leaving || resultSeq !== seq || practiceVersion !== version) return;
    suspendRoom();
    if (!document.hidden) {
      setConnection(version ? "입력 시 연결" : "결과 보기",false,true);
      // A visible page can outlast the 24-hour room retention period.
      pauseTimer = setTimeout(() => {
        if ((pausedSeq || pausedPractice) && roomId && !socket && !document.hidden) connect(resume(roomId));
      },12*60*60*1000);
    }
  },delay);
}

function soloActivity() {
  if ((resultSeq || practiceVersion) && !document.hidden) schedulePause(resultSeq,practiceVersion);
}
for (const type of ["pointerdown","keydown","wheel"]) {
  window.addEventListener(type,soloActivity,{passive:true,capture:true});
}
document.addEventListener("freeze",()=>{
  if ((resultSeq || practiceVersion) && document.hidden) suspendRoom();
});

function resume(room) {
  return {mode:"resume",room,resultSeq:pausedSeq,practiceVersion:pausedPractice};
}

// A larger reveal can arrive as base64 triples of x, y and owner/value.
// Validate the entire batch before it can affect the board or its baseline.
function unpackReveals(state) {
  const {revealedData:data,width,height,phase} = state;
  if (!Array.isArray(state.revealed) || state.revealed.length ||
      !(phase === "playing" || phase === "ended" && !state.delta) ||
      ![width,height].every(n=>Number.isInteger(n) && n >= 4 && n <= 100) ||
      typeof data !== "string" || !data.length || data.length % 4 || data.length > 4*width*height) return false;
  let bytes;
  try { bytes = atob(data); } catch { return false; }
  if (bytes.length*4 !== data.length*3) return false;
  const owners = ["","start","auto","p1","p2","p3","p4"];
  const cells = [];
  let previous = -1;
  for (let i=0; i<bytes.length; i+=3) {
    const x = bytes.charCodeAt(i), y = bytes.charCodeAt(i+1), tag = bytes.charCodeAt(i+2);
    const index = y*width+x, value = (tag & 15)-1, owner = tag >> 4;
    if (x >= width || y >= height || index <= previous || value > 8 || owner >= owners.length) return false;
    if (!owner && (value !== -1 || phase !== "ended")) return false;
    if (value === -1 && (owner === 1 || owner === 2)) return false;
    const openedBy = owners[owner];
    cells.push(openedBy ? {x,y,value,openedBy} : {x,y,value});
    previous = index;
  }
  state.revealed = cells;
  delete state.revealedData;
  return true;
}

function connect(request, queued) {
  // A background reload can restore a paused room from session storage.
  if ((request.resultSeq || request.practiceVersion) && document.hidden) return disconnect();
  clearTimeout(retryTimer);
  schedulePause();
  if (!lookup) setConnection(attempt ? "재접속 중" : "연결 중", false);
  const proto = location.protocol === "https:" ? "wss:" : "ws:";
  const ws = new WebSocket(proto + "//" + location.host + "/ws");
  socket = ws;
  let previous; // Undefined before welcome, null while waiting for the first full state.
  let chat;
  const timeout = setTimeout(() => ws.close(), 17000);
  ws.onopen = () => {
    if (socket === ws) ws.send(JSON.stringify({type:"join", ...request, sessionMarker,
      keepPractice:request.mode === "practice" || request.mode === "resume" ? true : undefined,
      boardDeltas:true, compactCells:compactCells || undefined, resultDeltas:true,
      eventDeltas:true, playerDeltas:true, chatDeltas:true}));
  };
  ws.onmessage = event => {
    if (socket !== ws) return;
    const msg = JSON.parse(event.data);
    // A late welcome from a room switch must not restore a seat we left.
    if (leaving && msg.type !== "left") {
      // Older servers ignore resultAction and send a normal welcome.
      if (msg.type === "welcome" && queued?.type === "leave") {
        ws.send(JSON.stringify(queued));
        queued = null;
      }
      return;
    }
    if (lookup === request) {
      if (!$("match-dialog").open) return finishLookup("idle");
      if (msg.type === "error") {
        if (msg.reason === "no_open_room") return finishLookup("empty");
        if (msg.code === "session") loadSession().catch(() => {});
        return finishLookup("failed",t(msg.code === "retry" ? "서버에 연결할 수 없어요. 잠시 후 다시 시도해 주세요." : msg.error));
      }
      if (msg.type === "welcome") {
        lookup = null;
        $("match-dialog").close();
        showRoom(request);
        setConnection("연결 중", false);
      }
    }
    if (msg.type === "welcome") {
      waitingSearch();
      previous = null;
      chat = null;
      roomId = msg.roomId;
      playerId = msg.playerId;
      pausedSeq = pausedPractice = undefined;
      saveRoom(roomId);
    } else if (msg.type === "state") {
      // A missing baseline requires a fresh connection. Never carry state
      // across welcome messages, even on the same socket.
      const next = msg.state, keep = next.keepEvents;
      if (previous === undefined || next.roomId !== roomId) return ws.close();
      if (previous && next.seq <= previous.seq) return;
      if (next.revealedData !== undefined && (!compactCells || !unpackReveals(next))) {
        compactCells = false;
        return ws.close();
      }
      if (next.delta || keep || next.partialPlayers) {
        if (!previous || previous.phase !== next.phase || previous.round !== next.round) return ws.close();
        if (next.phase === "ended") {
          // Only the board can be reused after the first full result.
          if (!next.delta || keep || next.partialPlayers || previous.roster !== next.roster ||
              previous.revealedSafe !== next.revealedSafe || !Array.isArray(next.revealed) ||
              next.revealed.length || !Array.isArray(next.marks) || next.marks.length) return ws.close();
        } else if (next.phase !== "playing") return ws.close();
        if (next.delta && (previous.width !== next.width || previous.height !== next.height ||
            previous.mineCount !== next.mineCount)) return ws.close();
      }
      if (next.partialPlayers) {
        const changed = new Map(next.players.map(player => [player.id,player]));
        if (previous.roster !== next.roster || changed.size !== next.players.length ||
            next.players.some(player => !previous.players.some(p => p.id === player.id))) return ws.close();
        next.players = previous.players.map(player => changed.get(player.id) ?? player);
      }
      if (keep) {
        if (!Number.isInteger(keep) || keep < 1 || keep > previous.events.length || keep + next.events.length > 12) return ws.close();
        next.events = previous.events.slice(-keep).concat(next.events);
      }
      if (next.keepChat !== undefined) {
        const count = next.keepChat;
        if (!previous || previous.phase !== next.phase || previous.round !== next.round || previous.roster !== next.roster ||
            !chat || !Number.isInteger(count) || count < 1 || count > chat.length || !Array.isArray(next.chat) ||
            !next.chat.length || count + next.chat.length > 30 || next.chat[0].id <= chat.at(-1).id) return ws.close();
        next.chat = chat.slice(-count).concat(next.chat);
      }
      // Unchanged frames omit chat, including during board moves.
      if (Array.isArray(next.chat)) chat = next.chat;
      previous = next;
      clearTimeout(timeout);
      attempt = 0;
      setConnection("연결됨", true);
      if ($("switch-any").dataset.status === "empty" &&
          (msg.state.phase !== "waiting" || msg.state.players.length !== state?.players.length ||
            msg.state.settingsVersion !== state?.settingsVersion)) waitingSearch();
      state = msg.state;
      render(state, playerId);
      schedulePause(state.soloResult && state.phase === "ended" ? state.seq : undefined,
        state.mode === "practice" && state.phase === "playing" ? state.practiceVersion : undefined);
      // Send the first input only after the server accepted the guarded
      // resume and confirmed the same round and phase.
      const action = queued;
      queued = null;
      if (action && state.roomId === action.roomId && state.round === action.round &&
          (request.resultSeq && resultSeq || request.practiceVersion && practiceVersion)) send(action);
    } else if (msg.type === "left") {
      lobby();
    } else if (msg.type === "error") {
      finishRoomAction();
      if (msg.reason === "no_open_room" && !$("switch-any").hidden) return waitingSearch("empty");
      if ($("switch-any").dataset.status === "searching") waitingSearch();
      if (msg.code === "rule") {
        toast(t(msg.error));
        if (msg.reason === "chat_muted") loadSession().catch(() => {});
      } else if (msg.code === "retry") ws.close();
      else lobby(t(msg.error));
    }
  };
  ws.onclose = async event => {
    clearTimeout(timeout);
    if (socket !== ws) return;
    if (lookup === request) {
      finishLookup("failed",t("방에 연결할 수 없어요. 잠시 후 다시 시도해 주세요."));
      loadSession().catch(() => {});
      return;
    }
    if (leaving) return lobby();
    if (event.code === 1008) return lobby(t("입력 속도를 줄이고 다시 입장해 주세요."));
    if (document.hidden && (resultSeq || pausedSeq || practiceVersion || pausedPractice)) return suspendRoom();
    setConnection("연결이 끊겨 재접속하고 있어요.", false);
    if (!roomId && attempt >= 2) return lobby(t("방에 연결할 수 없어요. 잠시 후 다시 시도해 주세요."));
    if (!roomId || attempt > 0) {
      try {
        const info = await api("auth/session");
        if (socket !== ws) return;
        if (info.user?.suspendUntil) return lobby();
        if (!info.user) return lobby(t("세션이 만료됐어요. 다시 입장하세요."));
      } catch { /* Network may still be offline. */ }
    }
    if (socket !== ws) return;
    const delay = Math.min(8000, 500 * 2 ** attempt++) + Math.random()*240;
    retryTimer = setTimeout(() => {
      // Only retry an unsent input while the original guard is intact.
      // Welcome clears both guards.
      if (queued && (pausedSeq && pausedSeq === request.resultSeq ||
          pausedPractice && pausedPractice === request.practiceVersion)) connect(request,queued);
      else connect(roomId ? resume(roomId) : request);
    },delay);
  };
}

function send(message) {
  if (leaving) return false;
  if (!socket && pausedPractice && state?.mode === "practice" && state.phase === "playing" &&
      !document.hidden && ["reveal","chord","mark","resign","leave"].includes(message.type)) {
    connect(resume(roomId),message);
    return true;
  }
  if (!socket && pausedSeq && state?.soloResult && !document.hidden &&
      ["ready","returnWaiting","leave","chat"].includes(message.type)) {
    const request = resume(roomId);
    if (message.type !== "chat") request.resultAction = message.type;
    connect(request,message);
    return true;
  }
  if (socket?.readyState !== WebSocket.OPEN) return false;
  // A rematch or a return to matchmaking may already be in flight.
  if (resultSeq && ["ready","returnWaiting","leave"].includes(message.type) ||
      practiceVersion && message.type === "leave") schedulePause();
  socket.send(JSON.stringify(message));
  return true;
}

function disconnect() {
  clearTimeout(retryTimer);
  schedulePause();
  const oldSocket = socket;
  socket = null;
  oldSocket?.close();
}

function lobby(message,refresh = true) {
  disconnect();
  leaving = false;
  roomId = state = null;
  pausedSeq = pausedPractice = undefined;
  saveRoom(null);
  $("lobby").hidden = false;
  $("customize").hidden = $("open-shop").hidden = false;
  $("room").hidden = true;
  resetBoard(send);
  window.scrollTo(0,0);
  if (message) toast(message);
  if (refresh) loadSession().catch(() => {});
}

window.addEventListener("mms-play-blocked", () => {
  if (lookup) finishLookup("idle");
  if (!$("room").hidden) lobby(null,false);
  $("toast").hidden = true;
});

function aiResignationWarning() {
  return t(state.players.find(p => p.id === playerId)?.guest ? "게스트는 전적이 저장되지 않아요." :
    "AI 대전 전적에 기권패로 기록되고 코인을 받지 못해요.");
}

async function leave() {
  if ($("room").hidden || leaving) return;
  if (state?.phase === "playing" && !state.players.find(p=>p.id===playerId)?.eliminated) {
    const warning = state.mode === "practice" ? t("진행 중인 연습을 종료합니다.") :
      state.players.some(p => p.bot) ? aiResignationWarning() : t("대전 중에 나가면 기권패로 기록돼요.");
    if (!(await confirmAction(t("로비로 돌아갈까요?"), warning, t("나가기")))) return;
  }
  if (state && send({type:"leave"})) {
    leaving = true;
    saveRoom(null);
    setConnection("퇴장 중",false);
    const current = socket;
    // Allow the eight-second release transaction to acknowledge the exit.
    setTimeout(() => { if (current === socket && leaving) lobby(); }, 9000);
  } else lobby();
}

$("leave").onclick = $("back").onclick = leave;
$("home").onclick = e => { e.preventDefault(); leave(); };
$("resign").onclick = async () => {
  const round = state?.round, room = state?.roomId;
  const warning = state?.mode === "practice" ? t("지뢰 위치를 확인하고 다시 연습할 수 있어요.") :
    state?.players.some(p => p.bot) ? aiResignationWarning() : t("이번 대전은 패배로 기록돼요.");
  if (await confirmAction(t("기권할까요?"), warning, t("기권하기"))) {
    if (state?.phase === "playing" && state.roomId === room && state.round === round) send({type:"resign", roomId:room, round});
  }
};
$("invite").onclick = $("share").onclick = async () => {
  if (!roomId) return;
  const url = new URL("/", location.origin);
  url.searchParams.set("room", roomId);
  try {
    await navigator.clipboard.writeText(url.toString());
    toast(t("초대 링크를 복사했어요."));
  } catch {
    window.prompt(t("초대 링크를 복사하세요."),url.toString());
  }
};

// Wait for pagehide to disconnect. Cancelling this browser prompt keeps the room intact.
function confirmExit(event) {
  event.preventDefault();
  event.returnValue = true;
}
window.addEventListener("beforeunload", confirmExit);
$("client-update").onclick = () => {
  if (connecting || lookup || !$("room").hidden) return;
  window.removeEventListener("beforeunload",confirmExit);
  location.reload();
};
window.addEventListener("pagehide", () => {
  if (lookup) finishLookup("idle");
  else if (leaving) lobby(null,false);
  else suspendRoom();
});
window.addEventListener("pageshow", event => {
  if (event.persisted && roomId && !socket) connect(resume(roomId));
});
window.addEventListener("mms-session-changed", () => {
  if (lookup) finishLookup("idle");
  lobby(t("계정이 변경됐어요. 다시 시도해 주세요."));
});
document.addEventListener("visibilitychange", () => {
  schedulePause(resultSeq,practiceVersion);
  if (!document.hidden && (pausedSeq || pausedPractice) && roomId && !socket) connect(resume(roomId));
  if (!document.hidden && $("room").hidden) loadSession().catch(() => {});
});

async function boot() {
  const code = new URLSearchParams(location.search).get("room")?.toUpperCase();
  if (location.search) history.replaceState(null,"","/");
  const saved = setting("room",undefined,true);
  try {
    await loadSession();
    if (config.user?.suspendUntil) return;
    if (code) await privateMatch(/^[A-Z0-9]{6}$/.test(code) ? code : "");
    else if (saved && config.user) {
      const seq = Number(setting("resultSeq",undefined,true));
      const version = Number(setting("practiceVersion",undefined,true));
      if (Number.isSafeInteger(seq) && seq > 0) pausedSeq = seq;
      else if (Number.isSafeInteger(version) && version > 0) pausedPractice = version;
      await enter(resume(saved));
    }
  } catch (err) { toast(err.message); }
}
boot();
