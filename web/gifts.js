import {avatar, liveAvatar} from "./avatar.js";
import {colors, hand, parts} from "./cat-catalog.js";
import {language, t} from "./i18n.js";
import {recipientCheck} from "./recipient.js";
import {$, api, confirmAction, el, show, sound} from "./ui.js";

const categories = {
  head:"모자 디자인", hat:"모자 색", fur:"털색", mark:"얼굴 무늬", mood:"표정",
  glasses:"안경", frame:"안경 색", neck:"목 장식", accent:"장식 색",
  hand:"손", effect:"주변 효과", decoration:"장식"
};
const catalog = {...parts, hand};
const resetLookup = recipientCheck("gift");

function giftValues(part) {
  if (part === "decoration") return ["early"];
  return Object.keys(catalog[part]).filter(id => id && id !== "bare");
}

function label(part, value) {
  if (value === "trophy") return t("금빛 #1 트로피");
  const choice = catalog[part][value];
  return t(catalog[part] === colors ? choice[0] : choice);
}

function preview(part, value, draw = avatar) {
  // Show a color on its matching accessory, even on a plain cat.
  const sample = {frame:{glasses:"round"}, accent:{neck:"scarf"}};
  return draw({...sample[part], [part === "hand" ? "left" : part]:value});
}

const fullLabel = (part,value) => t(categories[part]) + " · " + label(part,value);

export function giftDetails(item) {
  if (typeof item !== "string") return null;
  const [slot,value,extra] = item.split(":");
  // Inbox entries and keepsakes received before the two categories merged.
  const part = slot === "left" || slot === "right" ? "hand" : slot;
  if (extra !== undefined || !Object.hasOwn(categories,part) || !giftValues(part).includes(value)) return null;
  return {part,value,label:fullLabel(part,value),preview:preview(part,value)};
}

function sender() {
  const form = $("gift-form"), part = $("gift-part"), item = $("gift-item");
  const recipient = $("gift-name"), send = $("gift-send");
  const error = $("gift-error"), status = $("gift-status");
  function clear() { error.textContent = status.textContent = ""; }
  function render() {
    clear();
    $("gift-preview").replaceChildren(preview(part.value,item.value,liveAvatar));
    $("gift-kind").textContent = t(categories[part.value]);
    $("gift-title").textContent = label(part.value,item.value);
  }
  function populate() {
    const key = part.value;
    const values = giftValues(key);
    item.replaceChildren(...values.map(id => new Option(label(key,id),id)));
    if (key === "head") item.value = "trophy";
    render();
  }
  recipient.value = "";
  resetLookup();
  part.replaceChildren(...Object.entries(categories).map(([key,title]) => new Option(t(title),key)));
  part.onchange = populate;
  item.onchange = render;
  recipient.oninput = clear;
  populate();

  form.onsubmit = async event => {
    event.preventDefault();
    if (send.disabled) return;
    clear();
    const name = recipient.value.trim();
    const key = part.value + ":" + item.value;
    const details = {name, item:fullLabel(part.value,item.value)};
    send.disabled = true;
    try {
      if (!await confirmAction(t("선물을 보낼까요?"),
        t("{name} 님에게 ‘{item}’ 선물을 보내면 취소할 수 없어요.",details), t("보내기"))) return;
      form.inert = true;
      await api("auth/gift",{name,item:key});
      status.textContent = t("{name} 님에게 ‘{item}’ 선물을 보냈어요.",details);
      recipient.value = "";
      resetLookup();
      sound("win");
    } catch (err) {
      if (err.code === "gift_recipient") resetLookup();
      error.textContent = err.message;
    } finally {
      form.inert = false;
      send.disabled = false;
      recipient.focus();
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
      const item = part + ":" + value;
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
