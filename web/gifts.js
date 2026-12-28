import {avatar, liveAvatar} from "./avatar.js";
import {catalog, colors, itemLabel, paletteColors, palettes} from "./cat-catalog.js";
import {coinLabel, language, t} from "./i18n.js";
import {recipientCheck} from "./recipient.js";
import {$, api, confirmAction, el, picture, sessionMarker, show, sound} from "./ui.js";

const categories = {
  head:"모자 디자인", hat:"모자 색", fur:"털색", mark:"얼굴 무늬", mood:"표정",
  glasses:"안경", frame:"안경 색", neck:"목 장식", accent:"장식 색",
  hand:"손", effect:"주변 효과", decoration:"장식", palette:"색상 팔레트"
};
const resetLookup = recipientCheck("gift");

// Reuse the request ID if the admin retries a send after losing the response.
let pending;
async function sendCoins(name, amount) {
  if (pending?.marker !== sessionMarker || pending?.name !== name || pending?.amount !== amount) {
    const id = [...crypto.getRandomValues(new Uint8Array(16))].map(v => v.toString(16).padStart(2,"0")).join("");
    pending = {marker:sessionMarker,name,amount,id};
  }
  const requestId = pending.id;
  await api("auth/gift-coins",{name,amount,requestId});
  if (pending?.id === requestId) pending = null;
}

function giftValues(part) {
  // Paid palettes are a single gift shared by all three color slots.
  if (catalog[part] === colors) return Object.keys(colors).filter(id => id && !Object.hasOwn(palettes,id));
  // White, blush, neutral and the miner's helmet are real items even though
  // their avatar fields use the empty string.
  const namedDefault = ["fur","mark","mood","head"].includes(part);
  return Object.keys(catalog[part]).filter(id => id ? id !== "bare" && !(part === "decoration" && id === "admin") : namedDefault);
}

const giftKey = (part,value) => part + ":" + (value || "default");

function label(part, value) {
  if (value === "trophy") return t("금빛 #1 트로피");
  return t(itemLabel(part,value));
}

function preview(part, value, draw = avatar) {
  // Show a color on its matching accessory, even on a plain cat.
  if (part === "palette") return draw({...paletteColors(value),glasses:"round",neck:"scarf"});
  const sample = {frame:{glasses:"round"}, accent:{neck:"scarf"}};
  return draw({...sample[part], [part === "hand" ? "left" : part]:value});
}

const fullLabel = (part,value) => t(categories[part]) + " · " + label(part,value);

export function giftDetails(item) {
  if (typeof item !== "string") return null;
  const [slot,code,extra] = item.split(":");
  if (!code) return null;
  const value = code === "default" ? "" : code;
  // Inbox entries and keepsakes received before the two categories merged.
  const part = slot === "left" || slot === "right" ? "hand" : slot;
  if (extra !== undefined || !Object.hasOwn(categories,part) || !giftValues(part).includes(value)) return null;
  return {part,value,label:fullLabel(part,value),preview:preview(part,value)};
}

function sender() {
  const form = $("gift-form"), part = $("gift-part"), item = $("gift-item");
  const amount = $("gift-amount"), marker = sessionMarker;
  const recipient = $("gift-name"), send = $("gift-send");
  const error = $("gift-error"), status = $("gift-status");
  function clear() { error.textContent = status.textContent = ""; }
  function render() {
    clear();
    if (part.value === "coins") {
      $("gift-preview").replaceChildren(picture("coin"));
      $("gift-kind").textContent = t("코인 선물");
      $("gift-title").textContent = amount.validity.valid ? coinLabel(amount.valueAsNumber) : "—";
      return;
    }
    $("gift-preview").replaceChildren(preview(part.value,item.value,liveAvatar));
    $("gift-kind").textContent = t(categories[part.value]);
    $("gift-title").textContent = label(part.value,item.value);
  }
  function populate() {
    const key = part.value;
    const coins = key === "coins";
    $("gift-item-field").hidden = item.disabled = coins;
    $("gift-amount-field").hidden = $("gift-amount-hint").hidden = amount.disabled = !coins;
    if (coins) return render();
    const values = giftValues(key);
    item.replaceChildren(...values.map(id => new Option(label(key,id),id)));
    if (key === "head") item.value = "trophy";
    render();
  }
  recipient.value = "";
  amount.value = amount.defaultValue;
  resetLookup();
  part.replaceChildren(...Object.entries(categories).map(([key,title]) => new Option(t(title),key)));
  part.add(new Option(t("코인"),"coins"),1);
  part.onchange = populate;
  item.onchange = render;
  amount.oninput = render;
  recipient.oninput = clear;
  populate();

  form.onsubmit = async event => {
    event.preventDefault();
    if (send.disabled || marker !== sessionMarker) return;
    clear();
    const name = recipient.value.trim();
    const coins = part.value === "coins", count = amount.valueAsNumber;
    const key = giftKey(part.value,item.value);
    const details = coins ? {name,coins:coinLabel(count)} : {name,item:fullLabel(part.value,item.value)};
    send.disabled = true;
    try {
      const confirmed = await confirmAction(t(coins ? "코인을 보낼까요?" : "선물을 보낼까요?"),
        t(coins ? "{name} 님에게 {coins}을 보내면 취소할 수 없어요." :
          "{name} 님에게 ‘{item}’ 선물을 보내면 취소할 수 없어요.",details), t("보내기"));
      if (!confirmed || marker !== sessionMarker) return;
      form.inert = true;
      if (coins) await sendCoins(name,count);
      else await api("auth/gift",{name,item:key});
      if (marker !== sessionMarker) return;
      status.textContent = t(coins ? "{name} 님에게 {coins}을 보냈어요." :
        "{name} 님에게 ‘{item}’ 선물을 보냈어요.",details);
      recipient.value = "";
      resetLookup();
      sound("win");
    } catch (err) {
      if (marker !== sessionMarker) return;
      if (err.code === "gift_recipient") resetLookup();
      error.textContent = err.message;
    } finally {
      form.inert = false;
      send.disabled = false;
      if ($("gifts").open) recipient.focus();
    }
  };
}

export function setupGifts(profile, wear) {
  const gifts = Object.values(profile?.inventory || {})
    .filter(item => item.gift && (!item.expiresAt || Date.now() < item.expiresAt))
    .sort((a,b) => b.grantedAt - a.grantedAt);
  const button = $("cat-gifts");
  button.hidden = !profile?.admin && !gifts.length;
  button.onclick = () => {
    $("gift-form").hidden = !profile.admin;
    if (profile.admin) sender();
    $("received").hidden = !gifts.length;
    const list = $("gift-list");
    list.replaceChildren();
    const shown = new Set();
    for (const {gift,grantedAt,expiresAt} of gifts) {
      const details = giftDetails(gift);
      if (!details) continue;
      const {part,value} = details;
      const item = giftKey(part,value);
      if (shown.has(item)) continue;
      shown.add(item);
      const card = el("button");
      card.type = "button";
      card.dataset.item = item;
      const description = el("span");
      const date = new Date(expiresAt || grantedAt).toLocaleDateString(language);
      description.append(el("b",label(part,value)),el("small",t(categories[part]) + " · " +
        (expiresAt ? t("{date} 만료",{date}) : date)));
      card.append(details.preview,description,el("span",t("입어 보기")));
      card.onclick = () => {
        $("gifts").close();
        wear(part,value);
      };
      list.append(card);
    }
    show("gifts");
  };
}
