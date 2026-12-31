import {giftDetails} from "./gifts.js";
import {coinLabel, language, t} from "./i18n.js";
import {icon} from "./icons.js";
import {checkNotifications, planPresence} from "./presence.js";
import {recipientCheck} from "./recipient.js";
import {$, api, confirmAction, el, picture, serverNow, sessionMarker, setting, show} from "./ui.js";

const inbox = $("inbox"), list = $("inbox-list"), banner = $("mail-alert");
const management = $("announcements");
const noticeDialog = $("guest-announcement"), lobbyNotice = $("lobby-notice");
const compose = $("compose"), direct = $("message-private"), live = $("message-live");
const deadline = $("message-deadline");
const form = $("message-form"), recipient = $("message-name"), message = $("message-text");
const resetLookup = recipientCheck("message");
let active;
const current = state => active === state && state.marker === sessionMarker;
const announcementKind = entry => entry.live ? "실시간 공지" : "기본 공지";
const expired = entry => entry?.deliveryUntil && entry.deliveryUntil <= serverNow();

function formatDeadline(ms) {
  return new Date(ms).toLocaleString(language,{
    year:"numeric",month:"short",day:"numeric",hour:"2-digit",minute:"2-digit",timeZoneName:"short"
  });
}
const deadlineLabel = entry => t("마감 · {time}",{time:formatDeadline(entry.deliveryUntil)});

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
// A cutoff can pass between checks. Members can then recover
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
  },Math.min(2147483647,entry.deliveryUntil-serverNow()));
}
function showPost(entry) {
  if (!entry) return;
  noticeDialog.dataset.key = entry.announcementKey;
  renderPost(noticeDialog,entry,"announcement-kind","guest-announcement-text","announcement-time");
  show("guest-announcement");
}
lobbyNotice.onclick = () => showPost(active?.post);

function removePost(state,key) {
  if (!state.member) {
    state.posts = state.posts.filter(post => post.announcementKey !== key && !expired(post));
    state.queue = state.queue.filter(post => post.announcementKey !== key);
  }
  if (state.post?.announcementKey === key) setPost(state,state.posts.at(-1));
  if (noticeDialog.dataset.key === key) noticeDialog.close();
  if (state.shown?.announcementKey === key) dismiss();
}

// Reading the lobby never acknowledges a banner or marks other mail read.
async function loadPost(state,{mail,expiredID} = {}) {
  if (!current(state)) return;
  if (state.stopped) {
    state.postRequest = null;
    return;
  }
  clearTimeout(state.postRetry);
  const request = state.postRequest = {latest:state.latest};
  const valid = () => current(state) && state.postRequest === request;
  try {
    // Reuse only a list requested for this same refresh. An older server
    // or a lobby post outside the retained inbox still needs a lookup.
    const box = mail && await mail.catch(()=>null);
    if (!valid()) return;
    let entry = box?.lobbyID === "0" ? null :
      box?.entries.find(post => post.announcement && String(post.id) === box.lobbyID);
    if (entry === undefined) {
      if (state.stopped) {
        state.postRequest = null;
        return;
      }
      ({entry} = await api("announcements/latest"));
    }
    if (!valid()) return;
    setPost(state,entry);
    // A deletion can leave the latest mail ID unchanged. Keep unrelated
    // banners and full announcements open, including an older lobby post.
    if (state.verifyPosts) {
      const keys = [noticeDialog.dataset.key, !banner.hidden && state.shown?.announcementKey]
        .filter(key => key && key !== entry?.announcementKey);
      if (keys.length) {
        const {entries} = box || await api("inbox");
        if (!valid()) return;
        for (const key of keys) {
          if (!entries.some(post => post.announcementKey === key)) removePost(state,key);
        }
      }
      state.verifyPosts = false;
    }
    // A response may cross the cutoff in transit. Ask for the fallback
    // once per expired post, even if the browser clock runs ahead.
    if (entry && !state.post && entry.id !== expiredID) {
      state.postRequest = null;
      if (!state.stopped) state.postRetry = setTimeout(() => loadPost(state,{expiredID:entry.id}),1000);
    }
  } catch {
    if (!valid()) return;
    state.postRequest = null;
    if (!state.stopped) state.postRetry = setTimeout(() => loadPost(state,{expiredID}),10000);
  }
}

function badge(count) {
  $("mail-unread").textContent = count ? String(count) : "";
  $("mail-unread").hidden = !count;
  $("mail").setAttribute("aria-label",count ? t("메시지함 · 읽지 않음 {count}",{count}) : t("메시지함"));
}

function render(container, entry, preview = false, unread = false) {
  container.dataset.id = entry.id;
  if (entry.announcementKey) container.dataset.key = entry.announcementKey;
  else delete container.dataset.key;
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

function mailRow(entry,admin,unread) {
  const row = el("li");
  render(row,entry,false,unread);
  if (admin && entry.announcement && entry.announcementKey) {
    const button = el("button",t("삭제"),"announcement-delete");
    const glyph = el("i");
    icon(glyph,"trash");
    button.prepend(glyph);
    button.setAttribute("aria-haspopup","dialog");
    button.onclick = () => deleteAnnouncement(entry,button.closest("dialog"));
    const time = row.querySelector("time");
    const meta = el("span",undefined,"mail-meta");
    const dates = el("span");
    time.replaceWith(meta);
    dates.append(time);
    if (entry.deliveryUntil) {
      const until = el("time",deadlineLabel(entry));
      until.dateTime = new Date(entry.deliveryUntil).toISOString();
      dates.append(until);
    }
    meta.append(dates,button);
  }
  return row;
}

async function refresh(state, panel = inbox, mail) {
  const id = panel.id, request = state.requests[id] = {};
  const valid = () => current(state) && request === state.requests[id] && panel.open;
  $(id+"-error").textContent = "";
  try {
    const {admin,entries,readThrough} = await (mail || api(id));
    if (!valid()) return;
    const rows = $(id+"-list");
    $(id+"-empty").hidden = entries.length > 0;
    rows.hidden = !entries.length;
    rows.replaceChildren(...entries.map(entry => mailRow(entry,admin || panel === management,entry.id > readThrough)));
    if (panel === management) return;
    $("message-compose").hidden = $("manage-announcements").hidden = !admin;
    const latest = entries[0]?.id;
    // Mark only the entries that were fetched. A later arrival stays unread.
    if (latest > readThrough && !document.hidden && !compose.open && !management.open) {
      await api("inbox/read",{id:latest});
      state.wake?.();
    }
  } catch (error) {
    if (valid()) $(id+"-error").textContent = error.message;
  } finally {
    if (valid()) $(id+"-loading").hidden = true;
  }
}

async function readInbox() {
  let lobbyID;
  const box = await api("inbox",undefined,{onHeaders:headers=>{ lobbyID = headers.get("X-MMS-Lobby-Post"); }});
  return {...box,lobbyID};
}

function refreshLists(state) {
  let mail;
  if (inbox.open && !compose.open) {
    mail = readInbox();
    refresh(state,inbox,mail);
  }
  if (management.open) refresh(state,management);
  return mail;
}

async function deleteAnnouncement(entry, panel) {
  const state = active;
  if (!state || state.deleting || !panel?.open) return;
  state.deleting = true;
  const status = $(panel.id+"-status");
  status.textContent = "";
  try {
    const dates = [t("발송 · {time}",{time:formatDeadline(entry.createdAt)})];
    if (entry.deliveryUntil) dates.push(deadlineLabel(entry));
    const yes = await confirmAction(t(entry.live ? "실시간 공지를 삭제할까요?" : "기본 공지를 삭제할까요?"),
      t("모든 회원의 메시지함과 로비에서 사라지고 전달이 중단돼요. 삭제한 공지는 복구할 수 없어요.") +
      "\n\n"+dates.join("\n")+"\n\n"+entry.text,t("삭제"));
    if (!yes || !current(state) || !panel.open) return;
    try {
      await api("announcements/delete",{key:entry.announcementKey});
      if (!current(state)) return;
      status.textContent = t("공지를 삭제했어요.");
    } catch (error) {
      if (!current(state)) return;
      if (error.code !== "announcement_missing") {
        $(panel.id+"-error").textContent = error.message;
        return;
      }
      status.textContent = error.message;
    }
    // Reflect the change without waiting for another notification check.
    state.revision = null;
    removePost(state,entry.announcementKey);
    loadPost(state,{mail:refreshLists(state)});
  } finally {
    state.deleting = false;
  }
}

$("manage-announcements").onclick = () => {
  if (!active || !inbox.open) return;
  $("announcements-status").textContent = "";
  $("announcements-list").replaceChildren();
  $("announcements-list").hidden = $("announcements-empty").hidden = true;
  $("announcements-loading").hidden = false;
  show("announcements");
  refresh(active,management);
};
management.onclose = () => {
  if (active && inbox.open) refresh(active);
};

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
  if (compose.open || management.open) {
    $("confirm").close("cancel");
    compose.close();
    management.close();
    list.scrollTop = 0;
    return;
  }
  if (!inbox.open) {
    $("inbox-empty").hidden = $("message-compose").hidden = $("manage-announcements").hidden = list.hidden = true;
    $("inbox-status").textContent = "";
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
  return date.getTime() > serverNow() && localMinute(date) === deadline.value ? date.getTime() : NaN;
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
  deadline.min = localMinute(new Date(serverNow()));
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
      state.wake?.();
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
  delete banner.dataset.key;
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
  delete noticeDialog.dataset.key;
  renderPost(noticeDialog,null,"announcement-kind","guest-announcement-text","announcement-time");
  if (active && !active.member) showNextGuestAlert(active);
};

function display(state, entry) {
  state.shown = entry;
  for (const dialog of document.querySelectorAll("dialog")) dialogs.observe(dialog,{attributeFilter:["open"]});
  positionBanner();
  banner.hidden = false;
  render(banner,entry,true);
  state.dismissTimer = setTimeout(dismiss,entry.deliveryUntil ? Math.min(7000,entry.deliveryUntil-serverNow()) : 7000);
}

// A pending popup can be claimed before the next counter refresh. Bring
// open editors up to date even if the claim wins that race.
function syncGift(state,id) {
  if (id > (state.lastGift || 0)) {
    state.lastGift = id;
    window.dispatchEvent(new Event("mms-gifts-changed"));
  }
}

async function claim(state) {
  if (!current(state) || document.hidden || !state.pending || state.busy || state.retryTimer || !banner.hidden) return;
  state.busy = true;
  let delay = 0;
  try {
    let revision = state.revision;
    const latest = state.latest;
    const {entry,token,retryMs} = await api("inbox/claim",{});
    if (!current(state) || document.hidden) return;
    if (!entry) {
      // Another visible tab holds a lease, or got there just before us.
      if (!retryMs && state.latest === latest) state.pending = false;
      delay = retryMs || 2000;
      return;
    }
    // The response may have been in transit when a deletion was committed.
    // Recheck just this claim without losing a different announcement's lease.
    while (entry.announcement && revision !== state.revision) {
      revision = state.revision;
      const {entries} = await api("inbox");
      if (!current(state) || document.hidden || !entries.some(item => item.id === entry.id)) return;
    }
    if (entry.coins || entry.item) syncGift(state,entry.id);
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
    if (entry.id >= state.latest) state.pending = false;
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

function receive(state, event, lobbyID) {
  if (!state.member) {
    if (event.removed) return removePost(state,event.removed);
    if (document.hidden || !event.announcement || expired(event)) return;
    if (event.id > state.lastGuestID) {
      state.lastGuestID = event.id;
      // A withdrawal can uncover a previously delivered post. Never fetch
      // any history for guests or keep it beyond the current page.
      state.posts = state.posts.filter(p => !expired(p)).slice(-99);
      state.posts.push(event);
      setPost(state,event);
    } else if (!state.waiting?.delete(event.id)) return;
    state.queue.push(event);
    showNextGuestAlert(state);
    return;
  }
  // Every open editor needs fresh ownership and coins, even if another tab
  // claimed the popup.
  syncGift(state,event.lastGift);
  const revision = event.revision || 0;
  const revised = revision !== state.revision;
  const changed = revised || event.latest !== state.latest;
  Object.assign(state,{latest:event.latest,unread:event.unread,pending:event.pending,revision});
  if (revised) state.verifyPosts = true;
  const mail = changed ? refreshLists(state) : undefined;
  if (revised || event.latest && state.postRequest?.latest !== event.latest) {
    // Personal mail can advance latest without changing the lobby. A missing
    // hint, withdrawal or expired post still needs the authoritative lookup.
    if (!state.verifyPosts && !expired(state.post) && lobbyID === String(state.post?.id || 0)) {
      clearTimeout(state.postRetry);
      state.postRequest = {latest:event.latest};
    } else loadPost(state,{mail});
  }
  badge(state.unread);
  if (changed || !state.pending) {
    clearTimeout(state.retryTimer);
    state.retryTimer = null;
  }
  claim(state);
}

// Keep the cursor only for one continuous visible visit. An open HTTP
// stream can keep a Cloud Run instance billable long after the tab closes.
let lastInteraction = Date.now();
function interact() {
  const now = Date.now();
  if (now - lastInteraction >= 120000) active?.wake?.();
  lastInteraction = now;
}
window.addEventListener("pointerdown",interact,{passive:true});
window.addEventListener("keydown",interact);

// Unrestricted guests can share a public feed. Each restricted tab needs
// its own access checks so it can notice a suspension ending early.
function sharesFeed(state) {
  return !state.member && state.view !== "locked" && state.limits === "0:0" && !!navigator.locks;
}

async function watch(state) {
  if (!current(state) || state.stopped || document.hidden || state.controller) return;
  clearTimeout(state.reconnect);
  const controller = state.controller = new AbortController();
  const valid = () => current(state) && state.controller === controller && !state.stopped && !document.hidden;
  async function poll() {
    while (valid()) {
      let delay;
      const restrictions = state.limits;
      try {
        let lobbyID;
        const result = await checkNotifications({view:state.view,restrictions,cursor:state.cursor},
          controller.signal,headers=>{ lobbyID = headers.get("X-MMS-Lobby-Post"); });
        if (!valid()) return;
        if (restrictions !== state.limits) continue;
        if (result.accessChanged) {
          window.dispatchEvent(new Event("mms-access-changed"));
        } else if (state.view !== "locked") {
          if (!result.cursor || (state.member && !result.inbox)) throw new Error();
          state.cursor = result.cursor;
          if (state.member) receive(state,result.inbox,lobbyID);
          else for (const event of result.events || []) receive(state,event);
        }
        state.backoff = 1000;
        state.checked = Date.now();
        delay = state.checked - lastInteraction < 120000 ? 4000 : 15000;
        planPresence(delay);
      } catch (error) {
        delay = error.status === 429 ? 30000 : state.backoff;
        state.backoff = Math.min(30000,state.backoff * 2);
      }
      if (valid()) await new Promise(resolve => {
        state.wake = () => {
          clearTimeout(timer);
          state.wake = null;
          resolve();
        };
        const timer = setTimeout(state.wake,delay);
      });
    }
  }
  try {
    if (sharesFeed(state)) {
      await navigator.locks.request("mms-guest-announcements",{signal:controller.signal},poll);
    } else await poll();
  } catch { /* The page hid or the lock request was interrupted. */ }
  finally {
    if (state.controller === controller) {
      state.controller = null;
      if (current(state) && !state.stopped && !document.hidden) {
        state.reconnect = setTimeout(() => watch(state),state.backoff);
      }
    }
  }
}

function stopChecks(state) {
  clearTimeout(state.reconnect);
  state.controller?.abort();
  state.wake?.();
  state.controller = null;
}

function stop() {
  if (!active) return;
  active.stopped = true;
  stopChecks(active);
  active.cursor = undefined;
  clearTimeout(active.postRetry);
  clearTimeout(active.retryTimer);
  active.retryTimer = null;
  if (!active.member) {
    // A queued alert may be withdrawn while hidden. Only resume timed
    // alerts that the server still delivers on reconnect.
    if (active.queue.length) {
      active.waiting = new Set(active.queue.filter(post => post.deliveryUntil).map(post => post.id));
      active.queue.length = 0;
    }
    dismiss();
  }
}
function resume() {
  if (!active || document.hidden) return;
  active.stopped = false;
  lastInteraction = Date.now();
  if (lastInteraction - active.checked >= 1000) active.wake?.();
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
    if (active) refreshLists(active);
  }
});
window.addEventListener("mms-language",() => {
  if (!active) return;
  updateLobby(active.post);
  $("mail-open").title = t(active.member ? "메시지함 열기" : "전체 공지 열기");
  badge(active.unread);
  if (!banner.hidden) render(banner,active.shown,true);
  refreshLists(active);
});

export function setupInbox(view,limits) {
  const member = view === "member";
  if (active && active.view === view && current(active)) {
    if (active.limits !== limits) {
      const shared = sharesFeed(active);
      active.limits = limits;
      if (shared !== sharesFeed(active)) {
        // Release a held lock or cancel a queued request. A tab returning
        // to the shared feed must not replay another tab's public alerts.
        stopChecks(active);
        if (!shared) active.cursor = undefined;
        watch(active);
      } else active.wake?.();
    }
    return;
  }
  stop();
  clearTimeout(active?.dismissTimer);
  clearTimeout(active?.postTimer);
  if (active?.deleting) $("confirm").close("cancel");
  active = null;
  dismiss();
  updateLobby(null);
  noticeDialog.close();
  $("guest-announcement-text").textContent = "";
  compose.close();
  management.close();
  $("announcements-list").replaceChildren();
  inbox.close();
  list.replaceChildren();
  $("inbox-error").textContent = "";
  $("message-compose").hidden = $("manage-announcements").hidden = true;
  form.inert = false;
  form.reset();
  updateForm();
  badge(0);
  $("mail").hidden = !member;
  $("mail-open").title = t(member ? "메시지함 열기" : "전체 공지 열기");
  if (sessionMarker && view) {
    active = {view,member,limits,marker:sessionMarker,backoff:1000,requests:{},revision:0,unread:0,queue:[],posts:[],lastGuestID:0};
    resume();
  }
}
