import {t} from "./i18n.js";
import {icon} from "./icons.js";

export const $ = id => document.getElementById(id);
const clientRoot = new URL("./",import.meta.url);
export const imageURL = name => new URL("assets/"+name+".svg",clientRoot).href;
export function el(tag, text, className) {
  const node = document.createElement(tag);
  if (text !== undefined) node.textContent = text;
  if (className) node.className = className;
  return node;
}
export function picture(name) {
  const img = el("img");
  img.alt = "";
  img.src = imageURL(name);
  return img;
}

// Browsers with site storage disabled can still play with a working cookie.
export function setting(key, value, tab = false) {
  try {
    const store = tab ? sessionStorage : localStorage;
    key = "mms:" + key;
    if (value === undefined) return store.getItem(key);
    if (value === null) store.removeItem(key);
    else store.setItem(key, value);
  } catch { return null; }
}

let toastTimer;
export function toast(message) {
  const node = $("toast");
  node.textContent = message;
  node.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => node.hidden = true, 3700);
}

export function show(id) {
  const dialog = $(id);
  if (id !== "restriction" && $("restriction").hasAttribute("data-locked")) return;
  if (!dialog.open) dialog.showModal();
  dialog.scrollTop = 0;
}

for (const button of document.querySelectorAll("[data-close]")) {
  button.onclick = () => button.closest("dialog").close();
}
for (const dialog of document.querySelectorAll("dialog")) {
  dialog.addEventListener("click", e => {
    if (e.target !== dialog || dialog.hasAttribute("data-locked")) return;
    const box = dialog.getBoundingClientRect();
    if (e.clientX < box.left || e.clientX > box.right || e.clientY < box.top || e.clientY > box.bottom) dialog.close("cancel");
  });
}

export function confirmAction(title, text, label) {
  const dialog = $("confirm");
  $("confirm-title").textContent = title;
  $("confirm-text").textContent = text;
  $("confirm-submit").textContent = label;
  dialog.returnValue = "cancel";
  show("confirm");
  return new Promise(resolve => dialog.addEventListener("close", () => resolve(dialog.returnValue === "ok"), {once: true}));
}

let audio;
let muted = setting("muted") === "true";
function updateSound() {
  icon($("sound").firstElementChild, muted ? "mute" : "volume");
  $("sound").setAttribute("aria-pressed", String(!muted));
  $("sound-label").textContent = t(muted ? "효과음 켜기" : "효과음 끄기");
}
export function sound(kind) {
  if (muted || !window.AudioContext) return;
  const melodies = {countdown: [1047], start: [440, 660, 880], win: [523, 659, 784, 1047], loss: [330, 262, 196], click: [660], flag: [880, 740]};
  try {
    audio ||= new AudioContext();
    if (audio.state === "suspended") audio.resume().catch(() => {});
    if (kind === "mine") {
      // A short bass impact with a quieter ringing overtone.
      const now = audio.currentTime;
      for (const [from,to,volume,duration] of [[190,42,.19,.32],[930,830,.045,.72]]) {
        const osc = audio.createOscillator(), gain = audio.createGain();
        osc.frequency.setValueAtTime(from,now);
        osc.frequency.exponentialRampToValueAtTime(to,now+duration);
        gain.gain.setValueAtTime(volume,now);
        gain.gain.exponentialRampToValueAtTime(.0001,now+duration);
        osc.connect(gain).connect(audio.destination);
        osc.start(now);
        osc.stop(now+duration);
      }
      return;
    }
    const chime = kind === "countdown";
    const duration = chime ? .42 : .14;
    melodies[kind].forEach((hz, index) => {
      const osc = audio.createOscillator();
      const gain = audio.createGain();
      const start = audio.currentTime + index * .088;
      osc.type = chime ? "sine" : "triangle";
      osc.frequency.value = hz;
      gain.gain.setValueAtTime(.09, start);
      gain.gain.exponentialRampToValueAtTime(.0001, start + duration);
      osc.connect(gain).connect(audio.destination);
      osc.start(start);
      osc.stop(start + duration + .01);
    });
  } catch { /* Audio is optional. */ }
}
$("sound").onclick = () => {
  muted = !muted;
  setting("muted", String(muted));
  updateSound();
  sound("click");
};
window.addEventListener("mms-language", updateSound);
updateSound();

// Cookies are shared between tabs. Never put a credential in browser
// storage or send one over the channel. The server checks the opaque
// marker against the actual cookie on each account request and join.
export let sessionMarker;
let revision = 0, sessionChanges;
// Also retire requests when a remote password change revokes the session
// but this browser still has the original cookie.
export function discardAccountResponses() {
  revision++;
}
function invalidateSession() {
  sessionMarker = null;
  window.dispatchEvent(new Event("mms-session-changed"));
}
try {
  sessionChanges = new BroadcastChannel("mms-session");
  sessionChanges.onmessage = invalidateSession;
} catch { /* Request markers still work where channels are unavailable. */ }

export async function api(path, data, {keepalive = false} = {}) {
  const options = {signal: AbortSignal.timeout(15000), keepalive};
  const current = revision, session = path === "auth/session", tracked = path !== "presence";
  const changed = () => new Error(t("계정이 변경됐어요. 다시 시도해 주세요."));
  if (data !== undefined) Object.assign(options, {
    method: "POST", headers: {"Content-Type":"application/json"}, body: JSON.stringify(data)
  });
  if (tracked && !session) {
    if (sessionMarker === null) throw changed();
    if (sessionMarker) (options.headers ??= {})["X-MMS-Session"] = sessionMarker;
  }
  let response;
  try { response = await fetch("/api/" + path, options); }
  catch { throw new Error(t("서버에 연결할 수 없어요. 네트워크를 확인해 주세요.")); }
  const result = await response.json().catch(() => ({}));
  if (tracked) {
    const next = response.headers.get("X-MMS-Session");
    if (current !== revision) throw changed();
    if (result.code === "session_changed" || result.code === "session" || (session && sessionMarker && next && next !== sessionMarker)) {
      invalidateSession();
      throw changed();
    }
    if (response.ok && next && next !== sessionMarker) {
      sessionMarker = next;
      if (!session) {
        discardAccountResponses();
        sessionChanges?.postMessage("changed");
      }
    }
  }
  if (!response.ok) {
    if (result.code === "suspended" && !session) window.dispatchEvent(new Event("mms-access-changed"));
    const error = new Error(t(result.error || "요청을 처리할 수 없어요. 다시 시도해 주세요."));
    error.code = result.code;
    error.status = response.status;
    throw error;
  }
  // Check existing session and presence responses, including after a phone
  // resumes a suspended tab. The update button lives only in the lobby.
  const version = response.headers.get("X-MMS-Client-Version");
  if (version) $("client-update").hidden = clientRoot.pathname === "/static/"+version+"/";
  return result;
}
