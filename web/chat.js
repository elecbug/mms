import {t} from "./i18n.js";
import {$, el} from "./ui.js";

const panel = $("chat"), log = $("chat-log"), input = $("chat-input");
const jump = $("chat-jump"), toggle = $("chat-toggle"), body = $("chat-body");
const badge = jump.querySelector("b");
const limit = 120;
let roomId, phase, round, send, inView = false, readThrough = 0;

function checkDraft() {
  const text = input.value.trim();
  const size = Array.from(text).length;
  $("chat-count").textContent = size >= limit - 20 ? size + "/" + limit : "";
  input.setAttribute("aria-invalid", String(size > limit));
  $("chat-send").disabled = !size || size > limit;
}
input.oninput = checkDraft;
$("chat-form").onsubmit = event => {
  event.preventDefault();
  if (!roomId || $("chat-send").disabled) return;
  if (send({type:"chat", roomId, phase, round, text:input.value.trim()})) {
    input.value = "";
    checkDraft();
    input.focus({preventScroll:true});
  }
};

function atBottom() {
  return log.scrollHeight - log.scrollTop - log.clientHeight < 8;
}

function updateUnread() {
  if (inView && !body.hidden && atBottom() && log.lastElementChild) {
    readThrough = Number(log.lastElementChild.dataset.id);
  }
  const count = [...log.children].filter(row => !row.classList.contains("own") && Number(row.dataset.id) > readThrough).length;
  const label = count ? t("새 메시지 {count}개",{count}) : "";
  $("chat-unread").textContent = label;
  jump.setAttribute("aria-label", label || t("방 채팅"));
  badge.hidden = !count;
  badge.textContent = count;
}

new IntersectionObserver(([entry]) => {
  inView = entry.intersectionRatio >= .75;
  updateUnread();
}, {threshold:.75}).observe(log);
log.onscroll = updateUnread;
window.addEventListener("mms-language", updateUnread);

function expand(open) {
  body.hidden = !open;
  toggle.setAttribute("aria-expanded",String(open));
  if (open) log.scrollTop = log.scrollHeight;
  updateUnread();
}
toggle.onclick = () => expand(body.hidden);
jump.onclick = () => {
  expand(true);
  input.focus({preventScroll:true});
  panel.scrollIntoView({block:"center"});
};

export function resetChat() {
  roomId = null;
  readThrough = 0;
  panel.hidden = jump.hidden = true;
  log.replaceChildren();
  $("chat-empty").hidden = false;
  input.value = "";
  checkDraft();
  expand(true);
}

// The same form follows the room through ready, play and rematches. A
// matchmaking transfer can change rooms on an existing WebSocket.
export function renderChat(state, playerId, sender) {
  if (state.mode === "practice") return;
  if (roomId !== state.roomId) {
    resetChat();
    roomId = state.roomId;
    send = sender;
    panel.hidden = jump.hidden = false;
  }
  phase = state.phase;
  round = state.round;
  const waiting = phase === "waiting";
  const moved = waiting !== (panel.parentElement === $("waiting"));
  if (!moved && !state.chat) return;
  let follow = moved || atBottom();
  if (moved) {
    const typing = document.activeElement === input;
    if (waiting) $("waiting").append(panel);
    else document.querySelector(".journal").before(panel);
    if (typing) input.focus({preventScroll:true});
  }

  // Unchanged frames omit chat. Keep existing nodes so screen readers
  // announce only new messages and reading older messages stays possible.
  if (state.chat) {
    const ids = new Set(state.chat.map(message => message.id));
    for (const row of [...log.children]) {
      if (!ids.has(Number(row.dataset.id))) row.remove();
    }
    const last = Number(log.lastElementChild?.dataset.id || 0);
    for (const message of state.chat) {
      if (message.id <= last) continue;
      const row = el("div",undefined,message.playerId);
      row.dataset.id = message.id;
      if (message.playerId === playerId) {
        row.classList.add("own");
        follow = true;
      }
      row.append(el("bdi",message.name), document.createTextNode(" "), el("bdi",message.text));
      log.append(row);
    }
    $("chat-empty").hidden = !!log.childElementCount;
  }
  if (follow) log.scrollTop = log.scrollHeight;
  updateUnread();
}
