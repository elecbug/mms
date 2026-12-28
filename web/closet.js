import {avatar, downloadCat, liveAvatar} from "./avatar.js";
import {colors, itemLabel, looks, normalize, owns, paletteColors, palettes, parts, shopItems, winRewards} from "./cat-catalog.js";
import {setupGifts} from "./gifts.js";
import {setupShop} from "./shop.js";
import {icon} from "./icons.js";
import {language, t} from "./i18n.js";
import {$, el, setting, show, sound, toast} from "./ui.js";

function local(key) {
  try { return JSON.parse(setting(key)); }
  catch { return null; }
}
export function guestAvatar() { return wearable(local("avatar")); }
export function guestWardrobe() { return slots(local("wardrobe")); }
export function displayAvatar(choice) {
  $("cat-badge").replaceChildren(liveAvatar(choice));
}

// Only editor drafts use the local player's permissions. Remote sprites
// and the locked item previews still render the full catalog.
function allowed(part, value, profile) {
  if (part === "decoration" && value) return profile?.decorations?.includes(value);
  if (profile?.admin) return true;
  if (part === "head" && value === "trophy") return owns(profile,"quick10");
  if (parts[part] === colors) return !Object.hasOwn(palettes,value) || owns(profile,"palette:"+value);
  const key = (part === "left" || part === "right" ? "hand" : part) + ":" + value;
  if (Object.hasOwn(shopItems,key)) return owns(profile,key);
  const reward = winRewards.find(item => item.part === part && item.value === value);
  return !reward || owns(profile,reward.id);
}
function wearable(choice, profile) {
  const cat = normalize(choice);
  for (const [part,value] of Object.entries(cat)) {
    if (!allowed(part,value,profile)) cat[part] = "";
  }
  return cat;
}
function slots(saved, profile) {
  return Array.from({length:4}, (_, i) => saved?.[i] ? wearable(saved[i],profile) : null);
}
function glyph(id) {
  const node = el("i");
  icon(node,id);
  return node;
}

function button(label, cls, click) {
  const node = el("button", undefined, cls);
  node.type = "button";
  node.title = label;
  node.setAttribute("aria-label", label);
  node.onclick = click;
  return node;
}

const equal = (a,b) => JSON.stringify(a) === JSON.stringify(b);
const optionName = (part, value) => t(itemLabel(part,value));
const pick = values => values[Math.floor(Math.random()*values.length)];

function randomLook(profile) {
  const choices = {};
  for (const [key, values] of Object.entries(parts)) {
    choices[key] = pick(Object.keys(values).filter(id => allowed(key,id,profile)));
  }
  // Leave some space around the face and paws in a shuffled outfit.
  if (Math.random() < .5) choices.glasses = "";
  if (Math.random() < .7) choices[pick(["left","right"])] = "";
  return choices;
}

let speechTimer;
export function customize(user, profile, save, initial = "looks", offers = []) {
  const member = user && !user.guest;
  const savedSlots = member ? slots(profile.wardrobe, profile) : guestWardrobe();
  const dialog = $("customizer"), form = $("cat-form"), options = $("cat-options");
  const tabs = [...$("cat-menu").children], seats = [...$("cat-seats").querySelectorAll("button")];
  const saveHint = t(member ? "착용 모습과 내 코디를 계정에 저장해요." : "착용 모습과 내 코디를 이 브라우저에 저장해요.");
  let state = {cat:wearable(user?.avatar || guestAvatar(),profile), slots:savedSlots};
  let tab = initial === "shop" ? "looks" : initial, seat = "p1", hand = "left";
  let refreshers = [];
  const past = [], future = [];

  function render(message) {
    const cat = state.cat;
    $("cat-preview").replaceChildren(liveAvatar(cat,seat));
    $("cat-look").textContent = ["fur","mark","mood","lens","head","hat","glasses","frame","neck","accent","left","right","effect","decoration"]
      .map(key => optionName(key,cat[key])).join(", ");
    $("cat-undo").disabled = !past.length;
    $("cat-redo").disabled = !future.length;
    $("cat-error").textContent = "";
    $("cat-save-info").textContent = message || saveHint;
    for (const node of seats) node.setAttribute("aria-pressed",String(node.dataset.seat === seat));
    for (const refresh of refreshers) refresh();
  }

  // Each edit replaces a small immutable draft. Closing without saving never
  // changes the equipped cat or the account's private slots.
  function change(cat, slots = state.slots, message) {
    const next = {cat, slots};
    if (equal(next,state)) return;
    past.push(state);
    if (past.length > 40) past.shift();
    future.length = 0;
    state = next;
    render(message);
  }
  function wear(part, value) { change({...state.cat, [part]:value}); }
  function editSlot(index, value) {
    const updated = [...state.slots];
    updated[index] = value;
    change(state.cat, updated, t(value ? "{n}번에 담았어요. 저장을 눌러 확정하세요." : "{n}번을 비웠어요. 실행 취소로 돌릴 수 있어요.", {n:index+1}));
  }
  function travel(from, to) {
    if (!from.length) return;
    to.push(state);
    state = from.pop();
    render();
  }

  function group(title, columns, cls = "") {
    const field = el("fieldset",undefined,"options " + cls);
    field.style.setProperty("--columns", columns);
    const legend = el("legend",t(title));
    field.append(legend);
    options.append(field);
    return {field, legend};
  }

  // Build native radio groups once per tab. Only their thumbnails change as
  // other parts are selected, preserving keyboard focus and scroll position.
  function choices(part, title, columns, view, adjust) {
    const palette = parts[part] === colors;
    const {field, legend} = group(title,columns,palette ? "swatches" : "parts");
    field.id = part === "hat" ? "hats" : part;
    const valueLabel = el("span");
    legend.append(valueLabel);
    refreshers.push(() => valueLabel.textContent = optionName(part,state.cat[part]));
    for (const value of Object.keys(parts[part])) {
      if (value === "trophy" || !allowed(part,value,profile)) continue;
      const title = optionName(part,value);
      const label = el("label");
      label.title = title;
      const radio = el("input");
      radio.type = "radio";
      radio.name = part;
      radio.value = value;
      radio.setAttribute("aria-label", title);
      radio.onchange = () => wear(part, value);
      const content = el("span");
      label.append(radio,content);
      if (palette) {
        if (Object.hasOwn(palettes,value)) {
          const [,base,dark,light] = palettes[value];
          content.style.background = `linear-gradient(135deg,${light} 25%,${base} 25% 72%,${dark} 72%)`;
        } else if (value) content.style.backgroundColor = colors[value][1];
        else content.className = "auto";
      } else label.append(el("span",title,"part-name"));
      field.append(label);
      refreshers.push(() => {
        radio.checked = state.cat[part] === value;
        if (palette) return;
        const look = {...state.cat,[part]:value};
        if (adjust) adjust(look);
        content.replaceChildren(avatar(look,seat,view));
      });
    }
  }

  function outfits() {
    const {field} = group("추천 코디",4,"outfits");
    for (const [name, look] of looks) {
      const preset = wearable(look,profile);
      const card = button(t(name),"look-card",() => change(preset));
      const art = el("span");
      card.append(art, el("span",t(name),"part-name"));
      field.append(card);
      refreshers.push(() => {
        art.replaceChildren(avatar(preset,seat));
        card.setAttribute("aria-pressed", String(equal(preset,state.cat)));
      });
    }
    const saved = group("내 코디",4,"saved-outfits");
    const usage = el("span");
    saved.legend.append(usage);
    refreshers.push(() => usage.textContent = state.slots.filter(Boolean).length + " / 4");
    for (let i = 0; i < 4; i++) {
      const slot = el("div",undefined,"slot");
      const card = button("","look-card", () => state.slots[i] ? change(state.slots[i]) : editSlot(i,state.cat));
      const remove = button(t("코디 {n} 지우기", {n:i+1}),"slot-delete", () => {
        editSlot(i,null);
        card.focus();
      });
      remove.append(glyph("close"));
      slot.append(card,remove);
      saved.field.append(slot);
      refreshers.push(() => {
        const cat = state.slots[i];
        remove.hidden = !cat;
        card.classList.toggle("empty", !cat);
        card.title = t(cat ? "코디 {n} 입기" : "{n}번에 담기", {n:i+1});
        card.setAttribute("aria-label",card.title);
        card.replaceChildren(cat ? avatar(cat,seat) : glyph("plus"), el("span",cat ? String(i+1) : t("담기")));
      });
    }
  }

  function trophyCard() {
    const owned = allowed("head","trophy",profile);
    const card = button(t("금빛 트로피"),"trophy-item",() => { if (owned) wear("head","trophy"); });
    card.id = "cat-trophy";
    card.disabled = !owned;
    const art = el("span");
    const text = el("span");
    const detail = profile?.admin ? t("관리자 권한으로 착용 가능") :
      owned && profile.inventory.quick10.gift ? t("관리자 선물 · 영구 소장") :
      owned ? t("10연승 달성 · 영구 소장") : member
      ? t("빠른 대전 10연승 · 현재 {n}/10", {n:profile.quickStreak || 0}) : t("로그인 후 빠른 대전 10연승");
    text.append(el("b",t("금빛 #1 트로피")),el("small",detail));
    card.removeAttribute("aria-label");
    card.append(art,text,glyph(owned ? "trophy" : "lock"));
    options.append(card);
    refreshers.push(() => {
      card.setAttribute("aria-pressed",String(state.cat.head === "trophy"));
      art.replaceChildren(avatar({...state.cat,head:"trophy",effect:""},"p1","head"));
    });
  }

  function victories() {
    const wins = profile?.byRoomType?.quick?.wins || 0;
    const heading = el("div",undefined,"decoration-heading");
    const title = member ? t("빠른 대전 누적 {n}승",{n:wins.toLocaleString(language)}) :
      t("로그인 후 빠른 대전에서 승리하세요.");
    heading.append(el("strong",title));
    const available = winRewards.filter(r => allowed(r.part,r.value,profile));
    if (available.length > 1) {
      const all = button(t("모두 착용"),"plain",() => {
        const next = {...state.cat};
        for (const {part,value} of available) next[part] = value;
        change(next);
      });
      all.textContent = all.title;
      heading.append(all);
      refreshers.push(() => all.disabled = available.every(r => state.cat[r.part] === r.value));
    }
    const grid = el("div",undefined,"decoration-grid win-rewards");
    options.append(heading,grid);
    for (const reward of winRewards) {
      const {part,value,id} = reward;
      const unlocked = available.includes(reward);
      const name = optionName(part,value);
      const card = button(name,"decoration-card",() => wear(part,state.cat[part] === value ? "" : value));
      card.id = "cat-" + id;
      card.disabled = !unlocked;
      card.removeAttribute("aria-label");
      const art = el("span");
      const threshold = t("{n}승",{n:reward.wins.toLocaleString(language)});
      const status = !unlocked ? t("{n}승 남음",{n:(reward.wins-wins).toLocaleString(language)}) :
        profile.inventory?.[id]?.gift ? t("관리자 선물") : owns(profile,id) ? t("영구 소장") : t("관리자 권한");
      card.append(el("strong",threshold),art,el("b",name),el("small",status));
      if (!unlocked) card.append(glyph("lock"));
      grid.append(card);
      refreshers.push(() => {
        card.setAttribute("aria-pressed",String(state.cat[part] === value));
        const {fur,mark,mood,lens,frame,accent,hat} = state.cat;
        art.replaceChildren(avatar({fur,mark,mood,lens,frame,accent,hat,head:"bare",[part]:value},seat));
      });
    }
    options.append(el("p",t("사람끼리 한 빠른 대전만 집계해요. 패배해도 승수는 유지돼요."),"decoration-note"));
  }

  function decorations() {
    const heading = el("div",undefined,"decoration-heading");
    const total = profile?.scores?.totalScore ?? 0;
    const info = !member ? t("로그인하면 장식을 획득할 수 있어요.") :
      profile.admin ? t("관리자 · 모든 장식 사용 가능") :
      t("누적 {score}점",{score:total.toLocaleString(language)});
    const clear = button(t("장식 해제"),"plain",() => wear("decoration",""));
    clear.textContent = clear.title;
    heading.append(el("strong",info),clear);
    refreshers.push(() => clear.disabled = !state.cat.decoration);
    const grid = el("div",undefined,"decoration-grid");
    options.append(heading,grid);
    for (const [value,threshold] of Object.entries({robot:100000,demon:500000,angel:1000000,admin:0,early:0})) {
      const unlocked = allowed("decoration",value,profile);
      const name = optionName("decoration",value);
      let condition = threshold ? t("누적 {score}점",{score:threshold.toLocaleString(language)}) :
        t(value === "early" ? "관리자 지급 전용" : "관리자 전용");
      if (owns(profile,"decoration:"+value)) condition = t("관리자 선물 · 영구 소장");
      const card = button(name,"decoration-card",() => wear("decoration",value));
      card.dataset.decoration = value;
      card.disabled = !unlocked;
      card.removeAttribute("aria-label");
      const art = el("span");
      card.append(art,el("b",name),el("small",condition));
      if (!unlocked) card.append(glyph("lock"));
      grid.append(card);
      refreshers.push(() => {
        card.setAttribute("aria-pressed",String(state.cat.decoration === value));
        art.replaceChildren(avatar({...state.cat,decoration:value,effect:"",left:"",right:""},seat));
      });
    }
    const note = profile?.admin ? "관리자 배지를 제외한 모든 아이템을 선물할 수 있어요." :
      "사람끼리 대전한 점수만 합산해요. 선물받은 날개는 점수와 관계없이 착용할 수 있어요.";
    options.append(el("p",t(note),"decoration-note"));
  }

  function paws() {
    const selector = el("div",undefined,"which-hand");
    const swap = button(t("양손 바꾸기"),"swap",() => {
      const {left, right} = state.cat;
      change({...state.cat,left:right,right:left});
    });
    swap.append(glyph("swap"), t("양손 바꾸기"));
    for (const side of ["left","right"]) {
      const title = t(side === "left" ? "왼쪽" : "오른쪽");
      const select = button(title,"",() => {
        if (hand === side) return;
        hand = side;
        panel();
        $(side+"-hand").focus();
      });
      select.id = side+"-hand";
      select.setAttribute("aria-pressed", String(hand===side));
      select.textContent = title;
      selector.append(select);
    }
    selector.append(swap);
    options.append(selector);
    choices(hand, hand === "left" ? "왼쪽에 들기" : "오른쪽에 들기",4,"full",a => {
      a[hand === "left" ? "right" : "left"] = "";
      a.effect = "";
    });
  }

  function panel() {
    for (const node of tabs) node.setAttribute("aria-pressed",String(node.dataset.tab === tab));
    options.replaceChildren();
    refreshers = [];
    switch (tab) {
      case "looks": outfits(); break;
      case "coat":
        choices("fur","털색",4,"face",a => { a.head = "bare"; a.glasses = a.mark = ""; });
        choices("mark","얼굴 무늬",4,"face",a => { a.glasses = ""; });
        break;
      case "face":
        choices("lens","렌즈 · 눈 색",10);
        choices("mood","표정",4,"face",a => { a.glasses = ""; });
        choices("glasses","안경",4,"face");
        choices("frame","안경 색",10);
        break;
      case "head":
        choices("head","모자 디자인",5,"head");
        choices("hat","모자 색",10);
        trophyCard();
        break;
      case "extras":
        choices("neck","목 장식",4,"neck");
        choices("accent","장식 색",10);
        choices("effect","주변 효과",4,"full");
        break;
      case "hands": paws(); break;
      case "decorations": decorations(); break;
      case "wins": victories(); break;
    }
    render();
    options.scrollTop = 0;
  }

  for (const node of tabs) node.onclick = () => { tab = node.dataset.tab; panel(); };
  for (const node of seats) node.onclick = () => { seat = node.dataset.seat; render(); };
  $("cat-undo").onclick = () => travel(past,future);
  $("cat-redo").onclick = () => travel(future,past);
  $("cat-reset").onclick = () => change(normalize({}));
  $("cat-random").onclick = () => change(randomLook(profile));
  $("cat-png").onclick = () => downloadCat(state.cat,seat);
  const speech = $("cat-speech");
  speech.hidden = true;
  clearTimeout(speechTimer);
  $("cat-stage").onclick = () => {
    sound("click");
    speech.hidden = false;
    speech.textContent = t(pick(["야옹!", "출발하자냥!", "골골골…", "준비 완료!"]));
    clearTimeout(speechTimer);
    speechTimer = setTimeout(() => speech.hidden = true, 1300);
  };

  form.inert = false;
  form.onsubmit = async function submit(event) {
    event.preventDefault();
    if (!dialog.open || form.inert) return;
    form.inert = true;
    $("cat-undo").disabled = $("cat-redo").disabled = true;
    $("cat-error").textContent = "";
    try {
      await save(state.cat, equal(savedSlots,state.slots) ? undefined : state.slots);
      if (form.onsubmit !== submit) return;
      if (!member) {
        setting("avatar",JSON.stringify(state.cat));
        setting("wardrobe",JSON.stringify(state.slots));
      }
      displayAvatar(state.cat);
      dialog.close();
      toast(t("고양이 모습을 저장했어요."));
    } catch (err) {
      // Session changes close and clear the editor before rejecting
      // pending requests. Never repaint that draft into a new session.
      if (!dialog.open || form.onsubmit !== submit) return;
      render();
      $("cat-error").textContent = err.message;
    } finally {
      if (form.onsubmit === submit) form.inert = false;
    }
  };
  function slotFor(part,value) {
    if (part === "palette") return "hat";
    if (part !== "hand") return part;
    const other = hand === "left" ? "right" : "left";
    return state.cat[hand] && state.cat[hand] !== value && !state.cat[other] ? other : hand;
  }
  function tryOn(part,value) {
    const edit = part === "palette" ? paletteColors(value) : {[slotFor(part,value)]:value};
    return {...state.cat,...edit};
  }
  function wearItem(part,value,message) {
    const slot = slotFor(part,value);
    change(tryOn(part,value));
    if (part === "hand") hand = slot;
    tab = {head:"head",hat:"head",left:"hands",right:"hands",neck:"extras",effect:"extras",accent:"extras",
      decoration:"decorations",mark:"coat",fur:"coat",glasses:"face",frame:"face",mood:"face"}[slot];
    panel();
    if (message) $("cat-save-info").textContent = message;
    if (!dialog.open) show("customizer");
    tabs.find(node => node.dataset.tab === tab)?.focus({preventScroll:true});
    // Shop items are often the last option, below the fold on phones.
    const selected = options.querySelector("input[name=" + slot + "]:checked")?.parentElement;
    selected?.scrollIntoView({block:"nearest"});
  }
  setupGifts(profile,wearItem);
  const enterShop = setupShop(profile, offers, {
    wear:wearItem,
    preview:(part,value) => liveAvatar(tryOn(part,value),seat),
    refreshInventory(fresh) {
      if (equal(profile.inventory,fresh.inventory) && equal(profile.decorations,fresh.decorations)) return;
      profile.inventory = fresh.inventory;
      profile.decorations = fresh.decorations;
      setupGifts(profile,wearItem);
      if (dialog.open) panel();
    }
  });
  if (initial === "shop" && enterShop) enterShop();
  else {
    panel();
    show("customizer");
  }
}
