import {liveAvatar} from "./avatar.js";
import {itemLabel, milestones} from "./cat-catalog.js";
import {icon} from "./icons.js";
import {t} from "./i18n.js";
import {perkCondition} from "./perk-conditions.js";
import {$, api, el, sessionMarker} from "./ui.js";

const notice = $("perk-notice"), list = $("perk-unlocks");
const rewards = Object.values(milestones).flat();
let lobby;

function dismiss() {
  lobby?.items.clear();
  notice.hidden = true;
  list.replaceChildren();
}
$("perk-dismiss").onclick = () => {
  dismiss();
  $("customize").focus({preventScroll:true});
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
    const info = el("span"), action = el("span",t("특전 보기"),"unlock-action");
    const arrow = el("i");
    icon(arrow,"right");
    action.append(arrow);
    info.append(el("strong", t(id === "quick10" ? "금빛 #1 트로피" : itemLabel(part,value))),
      el("span",perkCondition(reward,profile),"unlock-condition"),action);
    card.append(art,info);
    card.onclick = () => lobby.openPerk(id);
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
  const {pendingPerks,inventory,perkConditions} = await api("profile");
  if (!pendingPerks || lobby !== state) return;
  if (!visible(state)) {
    state.dirty = true;
    return;
  }
  const shown = {};
  let changed = false;
  for (const reward of rewards) {
    const at = pendingPerks[reward.id];
    if (!at) continue;
    shown[reward.id] = at;
    // Retrying a lost receipt must not reopen an already dismissed card.
    if (state.seen[reward.id] === at) continue;
    state.seen[reward.id] = at;
    changed = true;
    state.items.set(reward.id,{reward,profile:{inventory,perkConditions}});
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

export function setupPerkNotices(member, openPerk) {
  if (member && lobby && lobby.marker === sessionMarker) return;
  clearTimeout(lobby?.retry);
  dismiss();
  lobby = member ? {marker:sessionMarker,openPerk,items:new Map(),seen:{},dirty:true} : null;
  check();
}

document.addEventListener("close",check,true);
document.addEventListener("visibilitychange",check);
window.addEventListener("mms-gifts-changed",() => {
  // A coin gift can unlock a perk while the recipient is in the lobby.
  if (lobby) lobby.dirty = true;
  check();
});
window.addEventListener("mms-language",() => { if (lobby?.items.size) render(); });
