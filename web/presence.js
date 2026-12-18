import {$, api} from "./ui.js";
import {language, t} from "./i18n.js";

let online, timer, pending = false;
function display() {
  $("online").hidden = !online;
  if (online) $("online-count").textContent = t("약 {n}명 접속 중", {n:online.toLocaleString(language)});
}

// Count visible visitors in both the lobby and games. A missed heartbeat
// must not interfere with authentication, matchmaking or reconnection.
async function refresh() {
  clearTimeout(timer);
  if (document.hidden || pending) return;
  pending = true;
  try {
    online = (await api("presence", {})).online;
  } catch {
    online = null;
  } finally {
    pending = false;
    display();
    if (!document.hidden) timer = setTimeout(refresh, 30000);
  }
}

window.addEventListener("mms-language", display);
document.addEventListener("visibilitychange", refresh);
window.addEventListener("online", refresh);
window.addEventListener("pageshow", event => { if (event.persisted) refresh(); });
refresh();
