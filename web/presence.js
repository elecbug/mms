import {$, api} from "./ui.js";
import {language, t} from "./i18n.js";

const interval = 30000;
let online, timer, due, pending = false;
function display() {
  $("online").hidden = !online;
  if (online) $("online-count").textContent = t("약 {n}명 접속 중", {n:online.toLocaleString(language)});
}

function finish(count, combined = false) {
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

// A foreground visit always works independently, including in tabs where
// another page holds the public announcement lock.
async function refresh() {
  clearTimeout(timer);
  if (document.hidden || pending) return;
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

export async function checkNotifications(data, signal) {
  if (pending || !due || Date.now() < due || document.hidden) return api("notifications",data,{signal});
  pending = true;
  clearTimeout(timer);
  let count;
  try {
    return await api("notifications",data,{signal,onPresence:value=>{ count = Number(value); }});
  } finally {
    if (Number.isSafeInteger(count) && count > 0) finish(count,true);
    else {
      // Older revisions return no count. Keep the original endpoint usable.
      pending = false;
      refresh();
    }
  }
}

window.addEventListener("mms-language", display);
document.addEventListener("visibilitychange", refresh);
window.addEventListener("online", refresh);
window.addEventListener("pageshow", event => { if (event.persisted) refresh(); });
refresh();
