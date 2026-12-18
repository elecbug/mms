import {$, el, setting, show, toast} from "./ui.js";
import {t} from "./i18n.js";

const hats = {
  "": ["자동 (자리 색)", "", ""], blue: ["파랑", "#7db9ff", "#3b76d4"],
  gold: ["노랑", "#ffca5e", "#d8892f"], mint: ["민트", "#62e6be", "#22927f"],
  violet: ["보라", "#cc9bff", "#8251cd"], rose: ["분홍", "#ff9ac7", "#d05694"],
  coral: ["빨강", "#ff775f", "#c13d50"]
};
const seatColors = {p1:"blue", p2:"gold", p3:"mint", p4:"violet"};
const glasses = {"":"없음", round:"동그리", square:"네모", shades:"선글라스"};
const frames = {
  round:"M4 11h2v-1h1V9h4v1h1v4h-1v1H7v-1H6v-2H4z M7 11h1v-1h2v1h1v2h-1v1H8v-1H7z M12 11h2v1h-2z M14 10h1V9h4v1h1v1h2v1h-2v2h-1v1h-4v-1h-1z M15 11h1v-1h2v1h1v2h-1v1h-2v-1h-1z",
  square:"M4 11h1v-1h7v1h2v-1h7v1h1v1h-1v2h-7v-2h-2v2H5v-2H4z M6 11h5v2H6z M15 11h5v2h-5z",
  shades:"M4 10h18v1h-1v2h-1v1h-5v-1h-1v-2h-2v2h-1v1H6v-1H5v-2H4z"
};
const ns = "http://www.w3.org/2000/svg";
function part(tag, attributes) {
  const node = document.createElementNS(ns, tag);
  for (const [key,value] of Object.entries(attributes)) node.setAttribute(key, value);
  return node;
}

// Reuse the original 26×17 pixel cat. The hat changes independently from
// the seat color used on the scoreboard and claimed tiles.
export function avatar(choice, seat = "p1") {
  const hat = Object.hasOwn(hats,choice?.hat) ? choice.hat : "";
  const eyewear = Object.hasOwn(glasses,choice?.glasses) ? choice.glasses : "";
  const [,color,shadow] = hats[hat || seatColors[seat] || "blue"];
  const cat = part("svg", {class:"avatar", viewBox:"0 0 26 17", "shape-rendering":"crispEdges", "aria-hidden":"true"});
  cat.dataset.hat = hat;
  cat.dataset.glasses = eyewear;
  cat.style.setProperty("--hat", color);
  cat.style.setProperty("--hat-shadow", shadow);
  cat.append(part("use", {href:"/assets/blue.svg?v=2#cat"}));
  if (eyewear) {
    cat.append(part("path", {d:frames[eyewear], "fill-rule":"evenodd", fill:eyewear === "round" ? "#793253" : "#17142e"}));
    const shine = eyewear === "shades" ? "M6 11h3v1H7v1H6z M15 11h3v1h-2v1h-1z" : "M7 11h1v1H7z M15 11h1v1h-1z";
    cat.append(part("path", {d:shine, fill:eyewear === "shades" ? "#9acfff" : "#a5e8ff"}));
  }
  return cat;
}

export function guestAvatar() {
  try {
    const choice = JSON.parse(setting("avatar"));
    if (typeof choice?.hat === "string" && typeof choice.glasses === "string" &&
        Object.hasOwn(hats,choice.hat) && Object.hasOwn(glasses,choice.glasses)) {
      return {hat:choice.hat, glasses:choice.glasses};
    }
  } catch { /* Ignore malformed browser preferences. */ }
  return {hat:"", glasses:""};
}

export function displayAvatar(choice) {
  $("cat-badge").replaceChildren(avatar(choice));
}

function option(name, value, title, selected) {
  const label = el("label");
  label.title = t(title);
  const radio = el("input");
  radio.type = "radio";
  radio.name = name;
  radio.value = value;
  radio.checked = selected === value;
  radio.setAttribute("aria-label", t(title));
  label.append(radio);
  return label;
}

export function customize(current, member, save) {
  const form = $("cat-form");
  const initial = current || guestAvatar();
  $("cat-save-info").textContent = t(member ? "계정에 저장하고 대기방과 경기에서 보여줘요." : "이 브라우저에 저장하고 대기방과 경기에서 보여줘요.");
  $("cat-error").textContent = "";
  const colorName = el("span");
  const legend = el("legend",t("모자 색"));
  legend.append(colorName);
  $("hats").replaceChildren(legend);
  $("glasses").replaceChildren(el("legend", t("안경")));
  for (const [key,[name,color]] of Object.entries(hats)) {
    const label = option("hat", key, name, initial.hat);
    const swatch = el("span");
    if (color) swatch.style.backgroundColor = color;
    label.append(swatch);
    $("hats").append(label);
  }
  for (const [key,name] of Object.entries(glasses)) {
    const label = option("glasses", key, name, initial.glasses);
    label.append(el("span",t(name)));
    $("glasses").append(label);
  }
  const choice = () => Object.fromEntries(new FormData(form));
  function preview() {
    const selected = choice();
    const name = t(hats[selected.hat][0]);
    colorName.textContent = name;
    $("cat-preview").replaceChildren(avatar(selected));
    $("cat-preview").setAttribute("aria-label", t("모자 색 {color}, 안경 {glasses}", {color:name,glasses:t(glasses[selected.glasses])}));
    for (const label of $("glasses").querySelectorAll("label")) {
      label.querySelector("svg")?.remove();
      label.insertBefore(avatar({hat:selected.hat, glasses:label.querySelector("input").value}),label.lastChild);
    }
  }
  form.onchange = preview;
  $("cat-reset").onclick = () => {
    for (const radio of form.querySelectorAll('input[value=""]')) radio.checked = true;
    preview();
  };
  function busy(value) {
    for (const id of ["cat-save","cat-reset","hats","glasses"]) $(id).disabled = value;
  }
  form.onsubmit = async event => {
    event.preventDefault();
    if ($("cat-save").disabled) return;
    const selected = choice();
    busy(true);
    try {
      await save(selected);
      if (!member) setting("avatar",JSON.stringify(selected));
      displayAvatar(selected);
      $("customizer").close();
      toast(t("고양이 모습을 저장했어요."));
    } catch (err) { $("cat-error").textContent = err.message; }
    finally { busy(false); }
  };
  preview();
  show("customizer");
}
