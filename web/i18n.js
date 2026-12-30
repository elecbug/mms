import {english} from "./en.js";

export const levels = {easy:"초급", normal:"중급", hard:"고급", expert:"전문가", giant:"대형", mega:"초대형"};
export const botLevelNames = {
  1:"입문", 2:"초급", 3:"중급", 4:"고급", 5:"전문가",
  6:"고수", 7:"달인", 8:"챔피언", 9:"전설", 10:"극한"
};

export function browserLanguage() {
  for (const tag of [...(navigator.languages || []), navigator.language]) {
    const language = tag?.toLowerCase().split(/[-_]/)[0];
    if (language === "en" || language === "ko") return language;
  }
  return "en";
}

export function localLanguage() {
  try { return localStorage.getItem("mms:language") || "auto"; }
  catch { return "auto"; }
}
export function saveLocalLanguage(value) {
  try { localStorage.setItem("mms:language", value); }
  catch { /* Use the selection for this page even if storage is blocked. */ }
}

export let preference, language;
export function t(source, values) {
  const template = language === "en" && Object.hasOwn(english, source) ? english[source] : source;
  if (!values) return template;
  return template.replace(/\{(\w+)\}/g, (_, key) => values[key]);
}

export function coinLabel(amount) {
  return amount === 1 ? t("1코인") : t("{amount}코인",{amount:amount.toLocaleString(language)});
}

// Only the server awards coins. A rewarded loss is second place in a
// four-player match, and a rewarded draw is a shared first place.
export function matchCoins(outcome, amount) {
  const place = t(outcome === "win" ? "1위" : outcome === "draw" ? "공동 1위" : "2위");
  return place + " · +" + coinLabel(amount);
}

// Only capture strings from the original template. Usernames, chat-like game
// events and form values must never be walked and translated as UI labels.
const labels = [];
const walker = document.createTreeWalker(document, NodeFilter.SHOW_TEXT);
while (walker.nextNode()) {
  const node = walker.currentNode;
  if (/[가-힣]/.test(node.data)) labels.push([node, node.data]);
}
for (const element of document.querySelectorAll("[title],[aria-label],[alt],[placeholder],meta[name=description]")) {
  for (const name of ["title", "aria-label", "alt", "placeholder", "content"]) {
    const attr = element.getAttributeNode(name);
    if (attr && /[가-힣]/.test(attr.value)) labels.push([attr,attr.value]);
  }
}

export function useLanguage(value) {
  const choice = ["ko","en"].includes(value) ? value : "auto";
  const next = choice === "auto" ? browserLanguage() : choice;
  if (preference === choice && next === language) return;
  preference = choice;
  language = next;
  document.documentElement.lang = language;
  for (const [node, original] of labels) {
    if (node.isConnected || node.ownerElement?.isConnected) {
      node.nodeValue = original.replace(original.trim(), t(original.trim()));
    }
  }
  document.getElementById("language-label").textContent = language.toUpperCase();
  window.dispatchEvent(new Event("mms-language"));
}

window.addEventListener("languagechange", () => useLanguage(preference));
useLanguage(localLanguage());
