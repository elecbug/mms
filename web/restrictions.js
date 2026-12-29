import {language, t} from "./i18n.js";
import {$, el, sessionMarker, setting, show} from "./ui.js";
import {setChatMuted} from "./chat.js";

const dialog = $("restriction"), details = $("restriction-details");
const banner = $("restriction-banner"), closeButton = $("restriction-close");
let active, timer;

// Members already get access changes in the inbox stream, except when
// permanently locked. Guests only receive public announcements there.
export function restrictionMarker(user) {
  return [user?.muteUntil || 0,user?.suspendUntil || 0].join(":");
}
let subscription;
function observeRestrictions() {
  const limits = (active?.guest || active?.permanent) && sessionMarker && sessionMarker !== "none"
    ? restrictionMarker(active) : null;
  if (subscription?.marker === sessionMarker && subscription?.limits === limits) return;
  stopWatching();
  subscription = limits ? {marker:sessionMarker,limits,backoff:1000} : null;
  watchRestrictions();
}
function stopWatching() {
  if (!subscription) return;
  clearTimeout(subscription.retry);
  subscription.controller?.abort();
  subscription.controller = null;
}
async function watchRestrictions() {
  const state = subscription;
  if (!state || state.marker !== sessionMarker || document.hidden || state.controller) return;
  clearTimeout(state.retry);
  const controller = state.controller = new AbortController();
  const current = () => state === subscription && state.controller === controller && state.marker === sessionMarker;
  let timeout;
  function keepAlive() {
    clearTimeout(timeout);
    timeout = setTimeout(() => controller.abort(),45000);
  }
  try {
    keepAlive();
    const response = await fetch("/api/restrictions/events",{
      signal:controller.signal, headers:{"X-MMS-Session":state.marker,"X-MMS-Restrictions":state.limits}
    });
    if (!current()) return;
    if (!response.ok) {
      if ([401,403,409].includes(response.status)) window.dispatchEvent(new Event("mms-access-changed"));
      return;
    }
    const reader = response.body.getReader(), decoder = new TextDecoder();
    let buffer = "";
    while (current()) {
      const {done,value} = await reader.read();
      if (done || !current()) return;
      keepAlive();
      const lines = (buffer + decoder.decode(value,{stream:true})).split("\n");
      buffer = lines.pop();
      for (const line of lines) {
        if (!line.trim()) continue;
        if (JSON.parse(line).accessChanged) {
          window.dispatchEvent(new Event("mms-access-changed"));
          return;
        }
        state.backoff = 1000;
      }
    }
  } catch { /* Reconnect on a dropped stream or server restart. */ }
  finally {
    controller.abort();
    clearTimeout(timeout);
    if (current()) {
      state.controller = null;
      state.retry = setTimeout(watchRestrictions,state.backoff);
      state.backoff = Math.min(30000,state.backoff * 2);
    }
  }
}
window.addEventListener("online",watchRestrictions);
window.addEventListener("pagehide",stopWatching);
window.addEventListener("pageshow",watchRestrictions);
document.addEventListener("visibilitychange",() => document.hidden ? stopWatching() : watchRestrictions());

function openNotice() {
  if (!active) return;
  show("restriction");
  $("restriction-title").focus({preventScroll:true});
}
banner.onclick = openNotice;
closeButton.onclick = () => { if (!active?.permanent) dialog.close(); };
dialog.oncancel = event => { if (active?.permanent) event.preventDefault(); };
dialog.onclose = () => { if (active?.permanent && !dialog.open) openNotice(); };

function render() {
  if (!active) return;
  const {permanent, suspendUntil, muteUntil, restrictions = []} = active;
  const date = ms => new Date(ms).toLocaleString(language,{dateStyle:"medium",timeStyle:"medium"});
  const end = (suspend,until) => t(suspend ? "계정 정지 종료 · {date}" : "채팅 금지 종료 · {date}",{date:date(until)});
  $("restriction-title").textContent = t(permanent ? "계정이 영구 정지됐어요" : suspendUntil ? "계정이 일시 정지됐어요" : "채팅이 일시 제한됐어요");
  $("restriction-help").textContent = t(permanent ? "이 계정으로는 로비와 게임을 이용할 수 없어요." :
    suspendUntil ? "대전과 연습은 잠시 이용할 수 없어요. 전적과 공지를 확인하거나 고양이를 꾸밀 수 있어요." :
    "게임은 계속할 수 있지만 채팅 메시지는 보낼 수 없어요.");
  $("restriction-summary").textContent = permanent ? "" : end(!!suspendUntil,suspendUntil || muteUntil);
  details.replaceChildren();
  // Older decisions may have only an end time and no saved explanation.
  const cases = [...restrictions];
  for (const key of ["suspendUntil","muteUntil"]) {
    if (active[key] && !cases.some(entry => entry[key] === active[key])) cases.push({[key]:active[key]});
  }
  cases.sort((a,b) => (b.suspendUntil || 0) - (a.suspendUntil || 0));
  for (const item of cases) {
    const card = el("section");
    if (item.reviewedAt) card.append(el("small",t("제재 시작 · {date}",{date:date(item.reviewedAt)})));
    if (item.suspendUntil) card.append(el("strong",permanent ? t("영구 정지") : end(true,item.suspendUntil)));
    if (item.muteUntil) card.append(el("strong",end(false,item.muteUntil)));
    const field = (label,value) => {
      const row = el("div");
      row.append(el("small",label),el("bdi",value));
      card.append(row);
    };
    field(t("관리자 사유"),item.reason || t("사유가 입력되지 않았어요."));
    if (item.message) field(t("내 메시지 · {date}",{date:date(item.sentAt)}),item.message);
    details.append(card);
  }
}
window.addEventListener("mms-language",render);

export function updateRestrictions(user) {
  clearTimeout(timer);
  const changed = user && (!active || user.name !== active.name ||
    user.suspendUntil > (active.suspendUntil || 0) || user.muteUntil > (active.muteUntil || 0));
  active = user?.muteUntil || user?.suspendUntil ? user : null;
  observeRestrictions();
  const locked = !!active?.permanent;
  dialog.toggleAttribute("data-locked",locked);
  for (const node of document.querySelectorAll("body > header, body > main, body > footer")) node.inert = locked;
  for (const id of ["quick","private","practice"]) $(id).disabled = !!active?.suspendUntil;
  setChatMuted(!!active?.muteUntil);
  banner.hidden = !active || locked;
  closeButton.hidden = locked;
  if (!active) {
    dialog.close();
    details.replaceChildren();
    $("restriction-summary").textContent = "";
    return;
  }
  if (active.suspendUntil) {
    setting("room", null, true);
    for (const id of ["match-dialog","settings","join-dialog"]) $(id).close("cancel");
    window.dispatchEvent(new Event("mms-play-blocked"));
  }
  if (locked) {
    for (const other of document.querySelectorAll("dialog[open]")) if (other !== dialog) other.close("cancel");
  }
  render();
  if (changed || (locked && !dialog.open)) openNotice();

  // Use server time for the deadline even on a device with a skewed clock.
  // Clear expired evidence locally even when a refresh can't reach the server.
  const ends = [user.muteUntil, !locked && user.suspendUntil].filter(Boolean);
  if (!ends.length) return;
  const now = user.serverTime, start = Date.now(), until = Math.min(...ends);
  timer = setTimeout(() => {
    user.serverTime = now + Math.max(0,Date.now()-start);
    for (const item of [user,...(user.restrictions || [])]) {
      if (item.suspendUntil <= user.serverTime) delete item.suspendUntil;
      if (item.muteUntil <= user.serverTime) delete item.muteUntil;
    }
    user.restrictions = user.restrictions?.filter(item => item.muteUntil || item.suspendUntil);
    updateRestrictions(user);
    window.dispatchEvent(new Event("mms-access-changed"));
  },Math.min(2147483647,Math.max(1,until-now)));
}
