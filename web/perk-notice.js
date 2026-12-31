import {liveAvatar} from "./avatar.js";
import {pendingClaim, rewards} from "./cat-catalog.js";
import {openAchievements, setupAchievements, updateAchievementCount} from "./achievements.js";
import {icon} from "./icons.js";
import {t} from "./i18n.js";
import {perkCondition, perkName} from "./perk-conditions.js";
import {$, api, el, sessionMarker} from "./ui.js";

const notice = $("perk-notice"), list = $("perk-unlocks");
let lobby;

function dismiss() {
  lobby?.items.clear();
  notice.hidden = true;
  list.replaceChildren();
}
$("perk-dismiss").onclick = () => {
  dismiss();
  $("achievements").focus({preventScroll:true});
};

function render() {
  notice.hidden = false;
  list.replaceChildren();
  for (const {reward,profile} of lobby.items.values()) {
    const {id,part,value} = reward;
    const card = el("button");
    card.dataset.perk = id;
    card.setAttribute("aria-haspopup","dialog");
    const art = el("span",undefined,"unlock-art");
    art.append(liveAvatar({head:"bare",[part === "hand" ? "left" : part]:value}));
    const info = el("span"), action = el("span",t("업적 보기"),"unlock-action");
    const arrow = el("i");
    icon(arrow,"right");
    action.append(arrow);
    info.append(el("strong", perkName(reward)),
      el("span",perkCondition(reward,profile),"unlock-condition"),action);
    card.append(art,info);
    card.onclick = () => openAchievements(id);
    list.append(card);
  }
}

function visible(state) {
  return lobby === state && state.marker === sessionMarker && !document.hidden &&
    !$("lobby").hidden && !$("lobby").inert && !document.querySelector("dialog[open]");
}

// The lobby may follow several rounds in the same room, or a fresh login.
// Never consume a notice behind another dialog or during a room resume.
async function refresh(state) {
  if (!visible(state)) return;
  state.dirty = false;
  // Older servers return the full profile with the same achievement fields.
  const profile = await api("profile?view=perks");
  if (lobby !== state) return;
  if (!visible(state)) {
    state.dirty = true;
    return;
  }
  syncClaims(profile);
  const {pendingPerks,perkConditions} = profile;
  if (!pendingPerks) return;
  const shown = {};
  let changed = false;
  for (const reward of rewards) {
    const at = pendingPerks[reward.id];
    if (!at) continue;
    shown[reward.id] = at;
    // Retrying a lost receipt must not reopen an already dismissed card.
    if (state.seen[reward.id] === at || !pendingClaim(profile,reward.id)) continue;
    state.seen[reward.id] = at;
    changed = true;
    state.items.set(reward.id,{reward,profile:{perkConditions}});
  }
  if (!Object.keys(shown).length) return;
  if (changed) render();
  await api("perks/ack",{pendingPerks:shown},{keepalive:true});
}

// Serialize the read and receipt across tabs on browsers with Web Locks.
async function check() {
  const state = lobby;
  if (!state?.dirty || state.busy || !visible(state)) return;
  state.busy = true;
  try {
    if (navigator.locks) await navigator.locks.request("mms-perk-notices",() => refresh(state));
    else await refresh(state);
  } catch {
    if (state !== lobby) return;
    state.dirty = true;
    state.retry = setTimeout(check,10000);
    return;
  } finally {
    state.busy = false;
  }
  if (state.dirty) check();
}

// A banner receipt never claims a reward. The badge follows outstanding
// claims even when the one-time banner was dismissed in another session.
function syncClaims(profile) {
  if (!lobby) return;
  updateAchievementCount(profile);
  const before = lobby.items.size;
  for (const id of lobby.items.keys()) {
    if (!pendingClaim(profile,id)) lobby.items.delete(id);
  }
  if (lobby.items.size !== before) lobby.items.size ? render() : dismiss();
}

export function setupPerkNotices(member, openPerks) {
  if (member && lobby && lobby.marker === sessionMarker) return;
  clearTimeout(lobby?.retry);
  dismiss();
  setupAchievements(member ? openPerks : null);
  lobby = member ? {marker:sessionMarker,items:new Map(),seen:{},dirty:true} : null;
  check();
}

document.addEventListener("close",check,true);
document.addEventListener("visibilitychange",check);
window.addEventListener("mms-gifts-changed",() => {
  // A coin gift can unlock a perk while the recipient is in the lobby.
  if (lobby) lobby.dirty = true;
  check();
});
window.addEventListener("mms-achievement-claimed",event => {
  syncClaims(event.detail);
  // The coin reward may itself earn another achievement.
  if (lobby) lobby.dirty = true;
  check();
});
window.addEventListener("mms-language",() => { if (lobby?.items.size) render(); });
