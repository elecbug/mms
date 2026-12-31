import {$, api} from "./ui.js";
import {language, t} from "./i18n.js";

const interval = 30000;
let online, timer, due, checking, pending = false;
function display() {
  $("online").hidden = !online;
  if (online) $("online-count").textContent = t("약 {n}명 접속 중", {n:online.toLocaleString(language)});
}

function finish(count, combined = false) {
  clearTimeout(timer);
  pending = false;
  online = count;
  display();
  // Anchor combined checks to the original heartbeat cadence. Otherwise
  // each four-second poll can push the next count farther out of phase
  // with the two 15-second checks on an idle page.
  const now = Date.now();
  due = (combined ? Math.max(due,now - 4000) : now) + interval;
  if (!document.hidden) timer = setTimeout(refresh,due - now);
}

// Let the first visible notification check carry the count. Tabs waiting
// for another page's announcement lock still get a count independently.
function visit() {
  clearTimeout(timer);
  if (document.hidden) {
    checking = null;
    return;
  }
  if (pending) return;
  due = Date.now();
  timer = setTimeout(refresh,1000);
}

async function refresh() {
  clearTimeout(timer);
  if (document.hidden || pending) return;
  checking = null;
  pending = true;
  try {
    finish((await api("presence", {})).online);
  } catch {
    finish(null);
  }
}

// If the next notification check is already due within four seconds of
// the heartbeat, let it carry the count. Keep a bounded fallback timer in
// case the notification loop stops, changes audience or loses the lock.
export function planPresence(delay) {
  const until = due - Date.now();
  if (pending || document.hidden || !due || delay < until || delay > until + 4000) return;
  clearTimeout(timer);
  timer = setTimeout(refresh,delay + 1000);
}

export async function checkNotifications(data, signal, onHeaders) {
  if (pending || checking || !due || Date.now() < due || document.hidden) return api("notifications",data,{signal,onHeaders});
  // Keep the fallback timer running. A delayed notification reply must
  // never overwrite a newer independent count or restart its timer.
  const request = checking = {};
  let count;
  try {
    return await api("notifications",data,{signal,onHeaders,onPresence:value=>{ count = Number(value); }});
  } finally {
    if (checking === request) {
      checking = null;
      // Older revisions return no count. Keep the original endpoint usable.
      if (Number.isSafeInteger(count) && count > 0) finish(count,true);
      else refresh();
    }
  }
}

window.addEventListener("mms-language", display);
document.addEventListener("visibilitychange", visit);
window.addEventListener("online", visit);
window.addEventListener("pageshow", event => { if (event.persisted) visit(); });
visit();
