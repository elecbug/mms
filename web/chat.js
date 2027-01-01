import {t} from "./i18n.js";
import {$, el, serverNow} from "./ui.js";
import {chatOptions, pruneChatSelection, setChatRoom} from "./chat-actions.js";

const panel = $("chat"), scroller = $("chat-history"), log = $("chat-log"), input = $("chat-input");
const jump = $("chat-jump"), toggle = $("chat-toggle"), body = $("chat-body");
const badge = jump.querySelector("b");
const limit = 120;
const lifetime = 48 * 60 * 60 * 1000;
const deadlines = new Map();
let expiryTimer;
let roomId, phase, round, roster, send, inView = false, readThrough = 0;

function checkDraft() {
  const text = input.value.trim();
  const size = Array.from(text).length;
  $("chat-count").textContent = size >= limit - 20 ? size + "/" + limit : "";
  input.setAttribute("aria-invalid", String(size > limit));
  $("chat-send").disabled = input.disabled || !size || size > limit;
}
export function setChatMuted(muted) {
  input.disabled = muted;
  input.placeholder = t(muted ? "채팅 금지 중" : "메시지 입력");
  if (muted) input.value = "";
  checkDraft();
}
window.addEventListener("mms-language", () => setChatMuted(input.disabled));
input.oninput = checkDraft;
$("chat-form").onsubmit = event => {
  event.preventDefault();
  if (!roomId || $("chat-send").disabled) return;
  if (send({type:"chat", roomId, phase, round, roster, text:input.value.trim()})) {
    input.value = "";
    checkDraft();
    input.focus({preventScroll:true});
  }
};

let following = true;
function atBottom() {
  return !log.childElementCount || scroller.scrollHeight - scroller.scrollTop - scroller.clientHeight < 8;
}
function followChat() {
  following = true;
  scroller.scrollTop = log.childElementCount ? scroller.scrollHeight : 0;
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
}, {threshold:.75}).observe(scroller);
scroller.onscroll = () => {
  following = atBottom();
  updateUnread();
};
// The privacy notice can wrap onto more lines in the in-game sidebar.
// Keep the latest message visible unless the reader scrolled up.
const chatResize = new ResizeObserver(() => {
  if (following && !body.hidden) followChat();
});
chatResize.observe(scroller);
chatResize.observe($("chat-privacy"));
window.addEventListener("mms-language", updateUnread);

function expand(open) {
  body.hidden = !open;
  toggle.setAttribute("aria-expanded",String(open));
  if (open) followChat();
  updateUnread();
}
toggle.onclick = () => expand(body.hidden);
jump.onclick = () => {
  expand(true);
  input.focus({preventScroll:true});
  panel.scrollIntoView({block:"center"});
};
$("chat-return").onclick = () => {
  jump.focus({preventScroll:true});
  window.scrollTo(0,0);
};

export function resetChat() {
  clearTimeout(expiryTimer);
  deadlines.clear();
  resetCatReactions();
  setChatRoom(null);
  roomId = null;
  readThrough = 0;
  panel.hidden = jump.hidden = true;
  log.replaceChildren();
  $("chat-empty").hidden = false;
  input.value = "";
  checkDraft();
  expand(true);
}

// Score cards are rebuilt on each move. Keep one message and one hit
// deadline per seat so another player's move cannot restart either cue.
const reactions = new Map();
let seenSeq, seenRound;

function clearBubble(cat) {
  clearTimeout(cat.speechTimer);
  cat.bubble?.remove();
  cat.bubble = null;
}

function clearReaction(cat) {
  clearBubble(cat);
  clearTimeout(cat.hitTimer);
  cat.avatar?.classList.remove("cat-hit");
}

export function resetCatReactions() {
  for (const cat of reactions.values()) clearReaction(cat);
  reactions.clear();
  seenSeq = seenRound = undefined;
}

export function renderCatReactions(state, playerId, waiting) {
  if (state.mode === "practice") return;
  if (seenRound !== state.round) resetCatReactions();
  const cards = waiting ? $("seats") : $("players");
  const now = performance.now();
  for (const [id,cat] of reactions) {
    if (!state.players.some(p => p.id === id)) {
      clearReaction(cat);
      reactions.delete(id);
    }
  }
  for (const p of state.players) {
    const card = cards.querySelector("." + p.id);
    const hits = p.mineHits || 0;
    const cat = reactions.get(p.id) || {hits};
    reactions.set(p.id,cat);
    cat.avatar = card.querySelector(".avatar");
    // Compare per-seat totals. The position and stun stay private.
    if (p.id !== playerId && hits > cat.hits) {
      cat.hitAt = now;
      clearTimeout(cat.hitTimer);
      cat.hitTimer = setTimeout(() => {
        cat.avatar.classList.remove("cat-hit");
        cat.hitAt = undefined;
      },1400);
    }
    cat.hits = hits;
    if (cat.hitAt !== undefined) {
      cat.avatar.style.setProperty("--hit-delay",(cat.hitAt-now)+"ms");
      cat.avatar.classList.add("cat-hit");
    }
    // A fresh snapshot contains old chat history too. IDs are room
    // sequence numbers, so only newer messages should appear over cats.
    const latest = state.chat?.findLast(m => m.playerId === p.id && deadlines.has(m.id));
    if (state.chat && latest?.id !== cat.messageId) {
      cat.messageId = latest?.id;
      clearBubble(cat);
      if (seenSeq !== undefined && latest && latest.id > seenSeq) {
        cat.bubble = el("span",undefined,"cat-bubble");
        cat.bubble.setAttribute("aria-hidden","true");
        cat.bubble.append(el("bdi",latest.text));
        cat.speechTimer = setTimeout(() => {
          cat.bubble.remove();
          cat.bubble = null;
        },4500);
      }
    }
    if (cat.bubble) card.append(cat.bubble);
  }
  seenRound = state.round;
  seenSeq = state.seq;
}

// A disconnected or suspended page can miss the server's cleanup frame.
// Remove expired rows locally without changing the socket's delta baseline.
function pruneChat() {
  clearTimeout(expiryTimer);
  const now = serverNow();
  let next = Infinity;
  for (const [id, deadline] of deadlines) {
    if (!Number.isFinite(deadline) || deadline <= now) deadlines.delete(id);
    else next = Math.min(next,deadline);
  }
  pruneChatSelection(deadlines);
  for (const row of [...log.children]) {
    if (!deadlines.has(Number(row.dataset.id))) row.remove();
  }
  for (const cat of reactions.values()) {
    if (cat.bubble && !deadlines.has(cat.messageId)) clearBubble(cat);
  }
  if (Number.isFinite(next)) expiryTimer = setTimeout(refreshExpiry,Math.min(next-now,lifetime));
}
function refreshExpiry() {
  if (!deadlines.size) return;
  pruneChat();
  $("chat-empty").hidden = !!log.childElementCount;
  updateUnread();
}
window.addEventListener("pageshow",refreshExpiry);
document.addEventListener("visibilitychange",() => { if (!document.hidden) refreshExpiry(); });

// The same form follows the room through ready, play and rematches. A
// matchmaking transfer can change rooms on an existing WebSocket.
export function renderChat(state, playerId, sender, waiting) {
  if (state.mode === "practice") return;
  if (roomId !== state.roomId) {
    resetChat();
    roomId = state.roomId;
    setChatRoom(roomId);
    send = sender;
    panel.hidden = jump.hidden = false;
  }
  phase = state.phase;
  round = state.round;
  roster = state.returnedBy ? state.roster : undefined;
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
    deadlines.clear();
    for (const message of state.chat) deadlines.set(message.id,message.sentAt+lifetime);
    pruneChat();
    // Unblocking can restore a message between two existing rows.
    let next = log.firstElementChild;
    for (const message of state.chat) {
      if (!deadlines.has(message.id)) continue;
      if (next && Number(next.dataset.id) === message.id) {
        next = next.nextElementSibling;
        continue;
      }
      const row = el("div",undefined,message.playerId);
      row.dataset.id = message.id;
      if (message.playerId === playerId) {
        row.classList.add("own");
        follow = true;
      } else {
        row.append(chatOptions(message));
      }
      row.append(el("bdi",message.name), document.createTextNode(" "), el("bdi",message.text));
      log.insertBefore(row,next);
    }
    $("chat-empty").hidden = !!log.childElementCount;
  }
  if (follow) followChat();
  updateUnread();
}
