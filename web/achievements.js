import {avatar} from "./avatar.js";
import {pendingClaim, rewards} from "./cat-catalog.js";
import {perkCondition, perkName} from "./perk-conditions.js";
import {coinLabel, language, t} from "./i18n.js";
import {icon} from "./icons.js";
import {$, api, el, picture, sessionMarker, show} from "./ui.js";
import {sound} from "./sound.js";

const menu = $("achievements"), count = $("achievement-count");
const dialog = $("achievement-dialog"), list = $("achievement-list"), status = $("achievement-status");
const wallet = $("achievement-wallet"), perks = $("achievement-perks");
let view, changes;

function badge() {
  const n = Number(count.textContent);
  count.hidden = !n;
  menu.setAttribute("aria-label", n ? t("업적 {n} · 보상 수령 대기 중",{n}) : t("업적"));
}

export function updateAchievementCount(profile) {
  const pending = rewards.filter(r => pendingClaim(profile,r.id)).length;
  count.textContent = pending ? String(pending) : "";
  badge();
}

export function setupAchievements(openPerks) {
  view = null;
  dialog.close();
  list.replaceChildren();
  status.textContent = $("achievement-progress").textContent = wallet.querySelector("b").textContent = "";
  count.textContent = "";
  badge();
  menu.hidden = !openPerks;
  perks.onclick = () => {
    dialog.close();
    openPerks?.();
  };
}

function row(reward, profile) {
  const {id,part,value} = reward;
  const {earnedAt,claimedAt,coins} = profile.achievements[id];
  const item = el("li");
  item.dataset.achievement = id;
  item.dataset.status = claimedAt ? "claimed" : "pending";
  const card = el(claimedAt ? "div" : "button",undefined,"achievement-card");
  const art = el("span",undefined,"achievement-art");
  art.append(avatar({head:"bare",[part === "hand" ? "left" : part]:value}));
  const info = el("span",undefined,"achievement-info");
  info.append(el("strong",perkName(reward)),el("span",perkCondition(reward,profile)));
  const meta = el("small");
  // A migrated achievement can predate the first recorded timestamp.
  if (earnedAt && coins) {
    const date = new Date(earnedAt);
    const time = el("time",date.toLocaleDateString(language,{dateStyle:"medium"}));
    time.dateTime = date.toISOString();
    meta.append(time);
  }
  if (coins) {
    const amount = el("span","+"+coinLabel(coins));
    const coin = picture("coin");
    coin.alt = "";
    amount.prepend(coin);
    meta.append(amount);
  }
  if (meta.childNodes.length) info.append(meta);
  const action = el("span",t(claimedAt ? "수령 완료" : "보상 받기"),"achievement-action");
  const glyph = el("i");
  icon(glyph,claimedAt ? "check" : "gift");
  action.prepend(glyph);
  if (!claimedAt) card.onclick = () => claim(reward);
  card.append(art,info,action);
  item.append(card);
  return item;
}

function render(state) {
  const {profile} = state;
  updateAchievementCount(profile);
  const earned = rewards.filter(r => profile.achievements?.[r.id]);
  // Show unclaimed rewards first. Keep each row in place while claiming so
  // a second tap never lands on a different reward.
  if (!state.order) {
    const record = r => profile.achievements[r.id];
    earned.sort((a,b) => Number(!!record(a).claimedAt) - Number(!!record(b).claimedAt) ||
      (record(b).earnedAt || 0) - (record(a).earnedAt || 0));
    state.order = earned;
  } else {
    for (const reward of earned) if (!state.order.includes(reward)) state.order.push(reward);
  }
  $("achievement-progress").textContent = earned.length + " / " + rewards.length;
  wallet.hidden = false;
  wallet.querySelector("b").textContent = profile.coins === -1 ? "∞" : profile.coins.toLocaleString(language);
  $("achievement-empty").hidden = !!earned.length;
  status.textContent = !earned.length ? "" : count.hidden ? t("모든 보상을 받았어요.") :
    t("미수령 {n}개 · 업적을 눌러 보상을 받으세요.",{n:count.textContent});
  list.hidden = !earned.length;
  list.replaceChildren(...state.order.map(reward => row(reward,profile)));
}

function current(state) {
  return state === view && dialog.open && state.marker === sessionMarker;
}

async function claim(reward) {
  const state = view;
  if (!state || !current(state) || state.busy || !pendingClaim(state.profile,reward.id)) return;
  state.busy = true;
  list.setAttribute("aria-busy","true");
  status.textContent = t("보상을 받고 있어요…");
  try {
    const profile = await api("perks/claim",{id:reward.id});
    if (state.marker !== sessionMarker) return;
    changes?.postMessage("claimed");
    window.dispatchEvent(new CustomEvent("mms-achievement-claimed",{detail:profile}));
    if (!current(state)) return;
    state.profile = profile;
    render(state);
    const earned = profile.achievements[reward.id];
    const item = perkName(reward);
    status.textContent = earned.coins ? t("{item} · {coins} 수령 완료!",{item,coins:coinLabel(earned.coins)}) :
      t("{item} 수령 완료!",{item});
    const done = list.children[state.order.indexOf(reward)];
    done.classList.add("just-claimed");
    done.tabIndex = -1;
    done.focus({preventScroll:true});
    sound("reward");
  } catch (err) {
    if (current(state)) status.textContent = err.message;
  } finally {
    state.busy = false;
    if (current(state)) list.removeAttribute("aria-busy");
  }
}

export async function openAchievements(focusID) {
  if (menu.hidden) return;
  const state = view = {marker:sessionMarker};
  perks.hidden = $("customizer").open;
  list.hidden = wallet.hidden = $("achievement-empty").hidden = true;
  list.removeAttribute("aria-busy");
  list.replaceChildren();
  $("achievement-progress").textContent = "";
  status.textContent = t("불러오는 중…");
  show(dialog.id);
  try {
    state.profile = await api("profile");
    if (!current(state)) return;
    render(state);
    list.scrollTop = 0;
    const index = state.order.findIndex(reward => reward.id === focusID);
    const button = list.children[index]?.querySelector("button");
    button?.focus({preventScroll:true});
    button?.scrollIntoView({block:"nearest"});
  } catch (err) {
    if (current(state)) status.textContent = err.message;
  }
}

menu.onclick = () => openAchievements();
dialog.addEventListener("close", () => { if (!dialog.open) view = null; });
window.addEventListener("mms-gifts-changed", () => {
  if (dialog.open && !view?.busy) openAchievements();
});
window.addEventListener("mms-language", () => {
  badge();
  if (view?.profile && current(view)) render(view);
});

// Other tabs fetch their own profile. Do not broadcast account data.
try {
  changes = new BroadcastChannel("mms-achievements");
  changes.onmessage = () => {
    if (menu.hidden) return;
    window.dispatchEvent(new Event("mms-gifts-changed"));
  };
} catch { /* Reopening the dialog always checks the server. */ }
