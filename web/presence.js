import {$, api} from "./ui.js";
import {language, t} from "./i18n.js";

const interval = 30000, slack = 4000;
let online, timer, due, checking, pending, idle = false;
function display() {
  $("online").hidden = !online;
  if (online) $("online-count").textContent = t("약 {n}명 접속 중", {n:online.toLocaleString(language)});
}

function finish(count, combined = false) {
  clearTimeout(timer);
  pending = null;
  online = count;
  display();
  // Active checks can stick to the original 30-second cadence. At idle,
  // count two 15-second checks from the last reply so network delays do
  // not accumulate until every heartbeat needs a separate request.
  const now = Date.now();
  due = (combined && !idle ? Math.max(due,now - slack) : now) + interval;
  if (!document.hidden) timer = setTimeout(refresh,due - now);
}

function pause() {
  clearTimeout(timer);
  due = 0;
  checking = null;
  pending?.abort();
  pending = null;
}

// Let the first visible notification check carry the count. Tabs waiting
// for another page's announcement lock still get a count independently.
function visit() {
  idle = false;
  if (document.hidden) return pause();
  clearTimeout(timer);
  if (pending) return;
  due = Date.now();
  timer = setTimeout(refresh,1000);
}

async function refresh() {
  clearTimeout(timer);
  if (!due || document.hidden || pending) return;
  checking = null;
  const request = pending = new AbortController();
  let count;
  try {
    count = (await api("presence", {}, {signal:request.signal})).online;
  } catch {
    count = null;
  }
  if (pending === request) finish(count);
}

// If the next notification check is already due within four seconds of
// the heartbeat, let it carry the count. Keep a bounded fallback timer in
// case the notification loop stops, changes audience or loses the lock.
export function planPresence(delay) {
  idle = delay > slack;
  if (pending || document.hidden || !due) return;
  const until = due - Date.now();
  if (delay < until || until <= 0) return;
  clearTimeout(timer);
  // If the idle schedule missed the window, use the same bounded slack
  // for the standalone request. Later checks can then line up again.
  timer = setTimeout(refresh,delay <= until + slack ? delay + 1000 : until + slack);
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
      if (!signal.aborted) {
        if (Number.isSafeInteger(count) && count > 0) finish(count,true);
        else refresh();
      }
    }
  }
}

window.addEventListener("mms-language", display);
document.addEventListener("visibilitychange", visit);
window.addEventListener("online", visit);
window.addEventListener("pagehide", pause);
window.addEventListener("pageshow", event => { if (event.persisted) visit(); });
visit();
