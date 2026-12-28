import {giftDetails} from "./gifts.js";
import {coinLabel, language, t} from "./i18n.js";
import {icon} from "./icons.js";
import {recipientCheck} from "./recipient.js";
import {$, api, confirmAction, el, picture, sessionMarker, setting, show} from "./ui.js";

const inbox = $("inbox"), list = $("inbox-list"), banner = $("mail-alert");
const noticeDialog = $("guest-announcement"), lobbyNotice = $("lobby-notice");
const compose = $("compose"), direct = $("message-private"), live = $("message-live");
const deadline = $("message-deadline");
const form = $("message-form"), recipient = $("message-name"), message = $("message-text");
const resetLookup = recipientCheck("message");
let active;
const current = state => active === state && state.marker === sessionMarker;
const announcementKind = entry => entry.live ? "실시간 공지" : "기본 공지";
const expired = entry => entry?.deliveryUntil && entry.deliveryUntil <= Date.now();

function formatDeadline(ms) {
  return new Date(ms).toLocaleString(language,{
    year:"numeric",month:"short",day:"numeric",hour:"2-digit",minute:"2-digit",timeZoneName:"short"
  });
}

function renderPost(node, entry, title, body, time) {
  node.toggleAttribute("data-live",!!entry?.live);
  $(title).textContent = entry ? t(announcementKind(entry)) : "";
  $(body).textContent = entry?.text || "";
  if (!entry) {
    $(time).textContent = "";
    $(time).removeAttribute("datetime");
    return;
  }
  const date = new Date(entry.deliveryUntil || entry.createdAt);
  $(time).dateTime = date.toISOString();
  $(time).textContent = entry.deliveryUntil ? t("{time}까지",{time:formatDeadline(entry.deliveryUntil)}) :
    date.toLocaleString(language,{dateStyle:"medium",timeStyle:"short"});
}
function updateLobby(entry) {
  lobbyNotice.hidden = !entry;
  renderPost(lobbyNotice,entry,"lobby-notice-kind","lobby-notice-text","lobby-notice-time");
}
// A cutoff can pass without another stream event. Members can then recover
// their previous announcement from the server. Guests only have this page.
function setPost(state,entry) {
  clearTimeout(state.postTimer);
  state.post = expired(entry) ? null : entry;
  updateLobby(state.post);
  if (!state.post?.deliveryUntil) return;
  state.postTimer = setTimeout(() => {
    if (!current(state)) return;
    if (!expired(entry)) return setPost(state,entry);
    if (state.member) {
      setPost(state,null);
      loadPost(state);
    } else {
      state.posts = state.posts.filter(post => !expired(post));
      setPost(state,state.posts.at(-1));
    }
  },Math.min(2147483647,entry.deliveryUntil-Date.now()));
}
function showPost(entry) {
  if (!entry) return;
  renderPost(noticeDialog,entry,"announcement-kind","guest-announcement-text","announcement-time");
  show("guest-announcement");
}
lobbyNotice.onclick = () => showPost(active?.post);

// Reading the lobby never acknowledges a banner or marks other mail read.
async function loadPost(state, expiredID) {
  if (!current(state)) return;
  if (state.stopped) {
    state.postRequest = null;
    return;
  }
  clearTimeout(state.postRetry);
  const latest = state.latest;
  state.postRequest = latest;
  try {
    const {entry} = await api("announcements/latest");
    if (!current(state) || state.latest !== latest) return;
    setPost(state,entry);
    // A response may cross the cutoff in transit. Ask for the fallback
    // once per expired post, even if the browser clock runs ahead.
    if (entry && !state.post && entry.id !== expiredID) {
      state.postRequest = null;
      if (!state.stopped) state.postRetry = setTimeout(() => loadPost(state,entry.id),1000);
    }
  } catch {
    if (!current(state) || state.latest !== latest) return;
    state.postRequest = null;
    if (!state.stopped) state.postRetry = setTimeout(() => loadPost(state,expiredID),10000);
  }
}

function badge(count) {
  $("mail-unread").textContent = count ? String(count) : "";
  $("mail-unread").hidden = !count;
  $("mail").setAttribute("aria-label",count ? t("메시지함 · 읽지 않음 {count}",{count}) : t("메시지함"));
}

function render(container, entry, preview = false, unread = false) {
  container.dataset.id = entry.id;
  container.toggleAttribute("data-announcement",!!entry.announcement);
  container.toggleAttribute("data-live",!!entry.live);
  if (entry.coins) container.dataset.coins = entry.coins;
  else delete container.dataset.coins;
  if (entry.item || entry.coins) container.dataset.item = entry.item || "coins";
  else delete container.dataset.item;
  const gift = entry.item && giftDetails(entry.item);
  const art = el("span",undefined,"mail-art");
  if (entry.coins) art.append(picture("coin"));
  else if (gift) art.append(gift.preview);
  else {
    const glyph = el("i");
    icon(glyph,entry.announcement ? "announcement" : entry.item ? "gift" : "mail");
    art.append(glyph);
  }
  const copy = el("span",undefined,"mail-copy");
  const title = entry.announcement ? announcementKind(entry) :
    entry.coins ? (preview ? "코인 선물이 도착했어요!" : "관리자 코인 선물") :
    entry.item ? (preview ? "선물이 도착했어요!" : "관리자 선물") : "관리자 메시지";
  copy.append(el("b",t(title)));
  if (unread) {
    container.classList.add("unread");
    copy.append(el("small",t("새 메시지")));
  }
  const content = entry.coins ? "+" + coinLabel(entry.coins) : entry.item ? gift?.label || t("꾸미기 선물") : entry.text;
  const body = el("span",content,"mail-body");
  body.dir = "auto";
  copy.append(body);
  if (!preview) {
    const date = new Date(entry.createdAt);
    const time = el("time",date.toLocaleString(language,{dateStyle:"medium",timeStyle:"short"}));
    time.dateTime = date.toISOString();
    copy.append(time);
  }
  (preview ? $("mail-preview") : container).replaceChildren(art,copy);
}

async function refresh(state) {
  const request = ++state.request;
  const valid = () => current(state) && request === state.request && inbox.open;
  $("inbox-error").textContent = "";
  try {
    const {admin,entries,readThrough} = await api("inbox");
    if (!valid()) return;
    $("message-compose").hidden = !admin;
    $("inbox-empty").hidden = entries.length > 0;
    list.hidden = !entries.length;
    list.replaceChildren(...entries.map(entry => {
      const row = el("li");
      render(row,entry,false,entry.id > readThrough);
      return row;
    }));
    const id = entries[0]?.id;
    // Mark only the entries that were fetched. A later arrival stays unread.
    if (id > readThrough && !document.hidden && !compose.open) await api("inbox/read",{id});
  } catch (error) {
    if (valid()) $("inbox-error").textContent = error.message;
  } finally {
    if (valid()) $("inbox-loading").hidden = true;
  }
}

function openInbox() {
  if (!active) return;
  if (!active.member) {
    if (!active.shown) return;
    showPost(active.shown);
    dismiss();
    return;
  }
  dismiss();
  // A posted announcement can arrive while its author is still composing.
  if (compose.open) {
    $("confirm").close("cancel");
    compose.close();
    list.scrollTop = 0;
    return;
  }
  if (!inbox.open) {
    $("inbox-empty").hidden = $("message-compose").hidden = list.hidden = true;
    list.replaceChildren();
    $("inbox-loading").hidden = false;
    show("inbox");
  }
  list.scrollTop = 0;
  refresh(active);
}
$("mail").onclick = $("mail-open").onclick = openInbox;

function localMinute(date) {
  return new Date(date.getTime()-date.getTimezoneOffset()*60000).toISOString().slice(0,16);
}
function deliveryTime() {
  if (!live.checked) return 0;
  if (!deadline.validity.valid) return NaN;
  if (!deadline.value) return 0;
  const date = new Date(deadline.value);
  // A nonexistent local time during a clock change must not silently shift.
  return date.getTime() > Date.now() && localMinute(date) === deadline.value ? date.getTime() : NaN;
}
function updateForm() {
  const announce = !direct.checked;
  const scopeChanged = recipient.disabled !== announce;
  $("message-recipient").hidden = recipient.disabled = announce;
  if (scopeChanged || !recipient.value) resetLookup();
  $("announcement-options").hidden = $("message-guests").disabled = !announce;
  if (!announce) $("message-guests").checked = false;
  $("message-scope-note").hidden = $("announcement-send").hidden = !$("message-all").checked;
  $("message-live-note").hidden = $("live-send").hidden = !live.checked;
  $("message-lobby-note").hidden = live.checked;
  $("message-deadline-options").hidden = deadline.disabled = !live.checked;
  if (!live.checked) deadline.value = "";
  const until = deliveryTime();
  const invalid = Number.isNaN(until);
  $("clear-deadline").hidden = !deadline.value && !invalid;
  deadline.setAttribute("aria-invalid",String(invalid));
  $("message-live-note").textContent = t(until ? "지금 접속 중이거나 마감 전에 접속하는 회원에게 한 번씩 전달돼요." :
    "마감 시각을 비우면 지금 접속 중인 회원만 받아요. 시각을 정하면 그 전에 접속하는 회원도 받아요.");
  $("message-guests-note").textContent = t(until ? "게스트도 마감 전까지 공지를 볼 수 있어요." :
    "활성 게스트는 현재 페이지에서만 알림과 로비 공지를 볼 수 있어요.");
  $("private-send").hidden = announce;
  const length = [...message.value.trim()].length;
  $("message-count").textContent = length + " / 500";
  $("message-count").classList.toggle("loss",length > 500);
  $("message-send").disabled = invalid || !length || length > 500 || (!announce && !recipient.value.trim());
  $("message-status").textContent = "";
  $("message-error").textContent = invalid ? t("공지 마감 시각을 현재보다 늦게 설정해 주세요.") : "";
}
form.oninput = updateForm;
$("clear-deadline").onclick = () => {
  deadline.value = "";
  updateForm();
  deadline.focus();
};
$("message-compose").onclick = () => {
  form.reset();
  deadline.min = localMinute(new Date());
  $("message-deadline-zone").textContent = Intl.DateTimeFormat().resolvedOptions().timeZone;
  updateForm();
  show("compose");
  recipient.focus();
};
compose.onclose = () => {
  if (active && inbox.open) refresh(active);
};

function confirmAnnouncement(text, isLive, includeGuests, until) {
  const details = [isLive && !until ? t("지금 접속 중인 회원의 메시지함에만 공지가 저장돼요. 미접속 회원에게는 기록이 남지 않아요.") :
    $(isLive ? "message-live-note" : "message-scope-note").textContent];
  if (!until) details.push($("message-lobby-note").textContent);
  if (includeGuests) details.push($("message-guests-note").textContent);
  if (until) details.push("\n\n"+t("전달과 로비 표시가 {time}에 끝나요.",{time:formatDeadline(until)}));
  details.push(t("발송 후에는 취소할 수 없어요."));
  return confirmAction(t(isLive ? "실시간 공지를 보낼까요?" : "기본 공지를 보낼까요?"),
    details.join(" ") + "\n\n" + text, t("공지 발송"));
}

form.onsubmit = async event => {
  event.preventDefault();
  const state = active, name = recipient.value.trim(), text = message.value.trim();
  const announce = !direct.checked, isLive = live.checked;
  const includeGuests = announce && $("message-guests").checked;
  if (!state || form.inert || $("message-send").disabled) return;
  const until = deliveryTime();
  if (Number.isNaN(until)) return updateForm();
  form.inert = true;
  try {
    const confirmed = announce
      ? await confirmAnnouncement(text,isLive,includeGuests,until)
      : await confirmAction(t("메시지를 보낼까요?"),
          t("{name} 님에게 메시지를 보내면 취소할 수 없어요.",{name}),t("보내기"));
    if (!confirmed || !current(state)) return;
    if (announce) {
      const payload = {text};
      if (includeGuests) payload.includeGuests = true;
      if (isLive) payload.live = true;
      if (until) payload.deliveryUntil = until;
      await api("auth/announcement",payload);
    } else await api("auth/message",{name,text});
    if (!current(state)) return;
    form.reset();
    updateForm();
    const status = $("message-status");
    if (!announce) status.textContent = t("{name} 님에게 메시지를 보냈어요.",{name});
    else if (until) status.textContent = t("실시간 공지를 보냈어요. 전달과 로비 표시가 {time}에 끝나요.",{time:formatDeadline(until)});
    else if (isLive) status.textContent = t(includeGuests ? "접속 중인 회원과 활성 게스트에게 실시간 공지를 보냈어요." : "접속 중인 회원에게 실시간 공지를 보냈어요.");
    else status.textContent = t(includeGuests ? "모든 회원과 활성 게스트에게 공지를 보냈어요." : "모든 회원에게 공지를 보냈어요.");
  } catch (error) {
    if (current(state) && error.code === "gift_recipient") resetLookup();
    if (current(state)) $("message-error").textContent = error.message;
  } finally {
    if (current(state)) {
      form.inert = false;
      if (compose.open) (direct.checked ? recipient : message).focus();
    }
  }
};

// A modal makes everything outside it inert. Keep a non-modal notification
// in the active dialog without changing keyboard focus or pausing a game.
function positionBanner() {
  const parent = document.activeElement?.closest("dialog[open]") || document.querySelector("dialog[open]") || document.body;
  if (parent !== banner.parentElement) parent.append(banner);
}
const dialogs = new MutationObserver(positionBanner);
function dismiss() {
  dialogs.disconnect();
  clearTimeout(active?.dismissTimer);
  banner.hidden = true;
  delete banner.dataset.id;
  delete banner.dataset.item;
  delete banner.dataset.coins;
  delete banner.dataset.announcement;
  delete banner.dataset.live;
  $("mail-preview").replaceChildren();
  document.body.append(banner);
  if (active?.member) claim(active);
  else if (active) {
    active.shown = null;
    showNextGuestAlert(active);
  }
}
$("mail-dismiss").onclick = dismiss;

// Guest alerts exist only in this visible page. A full announcement can
// stay open while additional live alerts wait their turn.
function showNextGuestAlert(state) {
  if (state.stopped || document.hidden || !banner.hidden || noticeDialog.open) return;
  while (state.queue.length) {
    const entry = state.queue.shift();
    if (entry.deliveryUntil) {
      if (expired(entry) || entry.id <= Number(setting("guest-live-shown"))) continue;
      // Keep only a public sequence number across page loads, never the text.
      setting("guest-live-shown",String(entry.id));
    }
    display(state,entry);
    return;
  }
}
noticeDialog.onclose = () => {
  renderPost(noticeDialog,null,"announcement-kind","guest-announcement-text","announcement-time");
  if (active && !active.member) showNextGuestAlert(active);
};

function display(state, entry) {
  state.shown = entry;
  for (const dialog of document.querySelectorAll("dialog")) dialogs.observe(dialog,{attributeFilter:["open"]});
  positionBanner();
  banner.hidden = false;
  render(banner,entry,true);
  state.dismissTimer = setTimeout(dismiss,entry.deliveryUntil ? Math.min(7000,entry.deliveryUntil-Date.now()) : 7000);
}

async function claim(state) {
  if (!current(state) || document.hidden || !state.pending || state.busy || state.retryTimer || !banner.hidden) return;
  state.busy = true;
  let delay = 0;
  try {
    const {entry,token,retryMs} = await api("inbox/claim",{});
    if (!current(state) || document.hidden) return;
    if (!entry) {
      // Another visible tab holds a lease, or got there just before us.
      delay = retryMs || 2000;
      return;
    }
    if (!expired(entry) && entry.id !== state.shown?.id) display(state,entry);
    const ack = {id:entry.id,token};
    try {
      // A reload just after the banner appears should not lose the receipt.
      await api("inbox/ack",ack,{keepalive:true});
    } catch (error) {
      // A dropped response can mean the server still holds our lease.
      // Retry the same acknowledgement before another tab can reclaim it.
      if (error.status && error.status < 500) return;
      await new Promise(resolve => setTimeout(resolve,1500));
      if (current(state)) await api("inbox/ack",ack,{keepalive:true});
    }
  } catch {
    delay = 3000;
  } finally {
    state.busy = false;
    if (current(state) && state.pending && !document.hidden && banner.hidden) {
      state.retryTimer = setTimeout(() => {
        state.retryTimer = null;
        claim(state);
      },delay);
    }
  }
}

function receive(state, event) {
  if (!state.member) {
    if (document.hidden || !event.announcement || event.id <= state.lastGuestID || expired(event)) return;
    state.lastGuestID = event.id;
    // Only retain posts that can reappear after the newest one expires.
    state.posts = state.posts.filter(p => event.deliveryUntil &&
      (!p.deliveryUntil || p.deliveryUntil > event.deliveryUntil));
    state.posts.push(event);
    setPost(state,event);
    state.queue.push(event);
    showNextGuestAlert(state);
    return;
  }
  // Every open editor needs fresh ownership and coins, even if another tab
  // claimed the popup.
  if (event.lastGift && event.lastGift !== state.lastGift) {
    state.lastGift = event.lastGift;
    window.dispatchEvent(new Event("mms-gifts-changed"));
  }
  const changed = event.latest !== state.latest;
  Object.assign(state,{latest:event.latest,unread:event.unread,pending:event.pending});
  if (event.latest && state.postRequest !== event.latest) loadPost(state);
  badge(state.unread);
  if (changed || !state.pending) {
    clearTimeout(state.retryTimer);
    state.retryTimer = null;
  }
  if (changed && inbox.open && !compose.open) refresh(state);
  claim(state);
}

// Members stream inbox counters and claim mail separately. The guest stream
// carries only new announcements explicitly shared with active guests.
async function watch(state) {
  if (!current(state) || document.hidden || state.controller) return;
  clearTimeout(state.reconnect);
  const controller = state.controller = new AbortController();
  const valid = () => current(state) && state.controller === controller;
  let timeout;
  function keepAlive() {
    clearTimeout(timeout);
    timeout = setTimeout(() => controller.abort(),45000);
  }
  async function connect() {
    if (!valid() || document.hidden) return;
    keepAlive();
    const response = await fetch(state.member ? "/api/inbox/events" : "/api/announcements/events",{
      signal:controller.signal, headers:{"X-MMS-Session":state.marker}
    });
    if (!valid()) return;
    if (!response.ok) {
      // Confirm revocation through api() so a late stream failure cannot
      // invalidate a session that rotated during login or logout.
      if (response.status === 401 || response.status === 409) await api(state.member ? "inbox" : "auth/session");
      return;
    }
    const reader = response.body.getReader(), decoder = new TextDecoder();
    let buffer = "";
    while (valid()) {
      const {done,value} = await reader.read();
      if (done || !valid()) return;
      keepAlive();
      const lines = (buffer + decoder.decode(value,{stream:true})).split("\n");
      buffer = lines.pop();
      for (const line of lines) {
        if (!line.trim()) continue;
        state.backoff = 1000;
        receive(state,JSON.parse(line));
      }
    }
  }
  try {
    // Only one visible tab needs the public stream. Hiding or unloading it
    // aborts both an active fetch and a pending lock request.
    if (!state.member && navigator.locks) {
      await navigator.locks.request("mms-guest-announcements",{signal:controller.signal},connect);
    } else await connect();
  } catch { /* Reconnect after a network interruption or server restart. */ }
  finally {
    controller.abort();
    clearTimeout(timeout);
    if (valid()) {
      state.controller = null;
      state.reconnect = setTimeout(() => watch(state),state.backoff);
      state.backoff = Math.min(30000,state.backoff * 2);
    }
  }
}

function stop() {
  if (!active) return;
  active.stopped = true;
  clearTimeout(active.reconnect);
  clearTimeout(active.postRetry);
  clearTimeout(active.retryTimer);
  active.retryTimer = null;
  active.controller?.abort();
  active.controller = null;
  if (!active.member) {
    active.queue = active.queue.filter(post => post.deliveryUntil && !expired(post));
    dismiss();
  }
}
function resume() {
  if (!active || document.hidden) return;
  active.stopped = false;
  if (!active.member) showNextGuestAlert(active);
  watch(active);
}
window.addEventListener("online",resume);
window.addEventListener("focus",resume);
window.addEventListener("pagehide",stop);
window.addEventListener("pageshow",resume);
document.addEventListener("visibilitychange",() => {
  if (document.hidden) stop();
  else {
    resume();
    if (active && inbox.open) refresh(active);
  }
});
window.addEventListener("mms-language",() => {
  if (!active) return;
  updateLobby(active.post);
  $("mail-open").title = t(active.member ? "메시지함 열기" : "전체 공지 열기");
  badge(active.unread);
  if (!banner.hidden) render(banner,active.shown,true);
  if (inbox.open) refresh(active);
});

export function setupInbox(member) {
  if (active?.member === member && current(active)) return;
  stop();
  clearTimeout(active?.dismissTimer);
  clearTimeout(active?.postTimer);
  active = null;
  dismiss();
  updateLobby(null);
  noticeDialog.close();
  $("guest-announcement-text").textContent = "";
  compose.close();
  inbox.close();
  list.replaceChildren();
  $("inbox-error").textContent = "";
  $("message-compose").hidden = true;
  form.inert = false;
  form.reset();
  updateForm();
  badge(0);
  $("mail").hidden = !member;
  $("mail-open").title = t(member ? "메시지함 열기" : "전체 공지 열기");
  if (sessionMarker) {
    active = {member,marker:sessionMarker,backoff:1000,request:0,unread:0,queue:[],posts:[],lastGuestID:0};
    resume();
  }
}
