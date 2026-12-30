import {avatar, downloadCat, liveAvatar} from "./avatar.js";
import {colors, itemGroups, itemLabel, looks, milestones, normalize, owns, paletteColors, palettes, parts, pendingClaim, rewardFor, shopItems, tabFor} from "./cat-catalog.js";
import {openAchievements} from "./achievements.js";
import {setupGifts} from "./gifts.js";
import {perkCondition, perkName} from "./perk-conditions.js";
import {setupShop} from "./shop.js";
import {icon} from "./icons.js";
import {language, t} from "./i18n.js";
import {$, el, setting, show, toast} from "./ui.js";
import {sound} from "./sound.js";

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
  if (parts[part] === colors) return !Object.hasOwn(palettes,value) || owns(profile,"palette:"+value);
  const key = (part === "left" || part === "right" ? "hand" : part) + ":" + value;
  if (Object.hasOwn(shopItems,key)) return owns(profile,key);
  const reward = rewardFor(part,value);
  return !reward || owns(profile,reward.id);
}
function rewardStatus(profile, {id,part,value}) {
  if (!allowed(part,value,profile)) return pendingClaim(profile,id) ? "pending" : "locked";
  if (owns(profile,id)) return profile.inventory[id].gift ? "gift" : "available";
  return profile.admin ? "admin" : "available";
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
const number = n => n.toLocaleString(language,{maximumFractionDigits:1});
const rewardStates = {
  locked:["잠김"], pending:["업적 보기","medal"], available:["착용 가능","check"],
  gift:["관리자 선물","gift"], admin:["관리자 권한","shield"]
};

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

  // Keep hints outside the scrolling grid, including on narrow screens.
  const hint = $("cat-hint");
  function hideHint() {
    hint.hidden = true;
    options.onscroll = null;
  }
  function setupReward(control, text, locked, inline = false) {
    const art = el("span",undefined,"perk-art");
    const image = el("span");
    art.append(image);
    control.append(art);
    const trigger = control.querySelector("input") || control;
    control.removeAttribute("title");
    trigger.setAttribute("aria-description",text);
    // A second copy of a revealed condition would cover neighboring cards.
    if (inline && !locked) return image;
    function positionHint() {
      const box = hint.parentElement.getBoundingClientRect(), item = control.getBoundingClientRect();
      const grid = options.getBoundingClientRect();
      if (item.bottom <= grid.top || item.top >= grid.bottom) return hideHint();
      const center = item.left - box.left + item.width/2;
      hint.style.left = Math.max(0,Math.min(center - hint.offsetWidth/2,box.width - hint.offsetWidth))+"px";
      const above = item.top - box.top - hint.offsetHeight - 5;
      const below = item.bottom - box.top + 5;
      hint.style.top = Math.max(0,above >= 0 ? above : Math.min(below,box.height-hint.offsetHeight))+"px";
    }
    function explain() {
      hint.textContent = text;
      hint.hidden = false;
      options.onscroll = positionHint;
      positionHint();
    }
    control.onpointerenter = event => { if (event.pointerType !== "touch") explain(); };
    control.onpointerleave = event => { if (event.pointerType !== "touch") hideHint(); };
    trigger.onfocus = explain;
    trigger.onblur = hideHint;
    if (locked) {
      const lock = glyph("lock");
      lock.className = "item-lock";
      art.append(lock);
      // Locked options remain focusable and tappable, but never edit the draft.
      control.setAttribute("aria-disabled","true");
      control.onclick = explain;
    } else {
      // Some touch browsers activate a control without focusing it.
      trigger.addEventListener("click",explain);
    }
    return image;
  }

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
      const reward = rewardFor(part,value);
      const locked = !allowed(part,value,profile);
      if (locked && !reward) continue;
      const title = optionName(part,value);
      const label = locked ? button(title,"look-card") : el("label");
      if (locked) label.dataset.value = value;
      else {
        label.title = title;
        const radio = el("input");
        radio.type = "radio";
        radio.name = part;
        radio.value = value;
        radio.setAttribute("aria-label", title);
        radio.onchange = () => wear(part, value);
        label.append(radio);
        refreshers.push(() => radio.checked = state.cat[part] === value);
      }
      if (value === "trophy") (label.querySelector("input") || label).id = "cat-trophy";
      const content = reward ? setupReward(label,wearHint(reward),locked) : el("span");
      if (!reward) label.append(content);
      if (palette) {
        if (Object.hasOwn(palettes,value)) {
          const [,base,dark,light] = palettes[value];
          content.style.background = `linear-gradient(135deg,${light} 25%,${base} 25% 72%,${dark} 72%)`;
        } else if (value) content.style.backgroundColor = colors[value][1];
        else content.className = "auto";
      } else label.append(el("span",title,"part-name"));
      field.append(label);
      if (!palette) refreshers.push(() => {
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

  function perkGroup(key, title) {
    const panel = el("section",undefined,"reward-progress");
    const header = el("header"), heading = el("h3",t(title)), list = el("ul");
    heading.id = key+"-title";
    panel.setAttribute("aria-labelledby",heading.id);
    header.append(heading);
    list.id = key+"-list";
    panel.append(header,list);
    options.append(panel);
    return {header,heading,list};
  }

  function wearHint(reward) {
    return pendingClaim(profile,reward.id) && !allowed(reward.part,reward.value,profile) ?
      t("달성 완료! 업적에서 보상을 받으세요.") : perkCondition(reward,profile);
  }

  function perkCard(reward, status, goal) {
    const {id,part,value} = reward;
    const item = el("li");
    item.dataset.reward = id;
    item.dataset.status = status;
    if (milestones.wings.includes(reward)) item.dataset.wing = value;
    const slots = part === "hand" ? ["left","right"] : [part];
    const wearing = () => slots.filter(slot => state.cat[slot] === value);
    const name = perkName(reward);
    const card = button(name,"perk-card",() => {
      if (status === "pending") return openAchievements(id);
      const equipped = wearing();
      if (!equipped.length) return wear(slotFor(part,value),value);
      const next = {...state.cat};
      for (const slot of equipped) next[slot] = "";
      change(next);
    });
    card.id = "cat-"+id;
    card.removeAttribute("aria-label");
    const condition = perkCondition(reward,profile);
    const revealed = owns(profile,id) || !!profile?.achievements?.[id];
    const art = setupReward(card,condition,status === "locked",goal == null && revealed);
    if (status === "pending") card.setAttribute("aria-haspopup","dialog");
    const [label,symbol] = rewardStates[status];
    const badge = el("span",undefined,"perk-state");
    const statusText = document.createTextNode(t(label));
    if (symbol) badge.append(glyph(symbol));
    badge.append(statusText);
    card.append(el("b",name),el("small",goal ?? condition),badge);
    item.append(card);
    refreshers.push(() => {
      const {fur,mark,mood,lens,frame,accent,hat} = state.cat;
      art.replaceChildren(avatar({fur,mark,mood,lens,frame,accent,hat,head:"bare",[slots[0]]:value},seat));
      const equipped = wearing().length > 0;
      if (status !== "pending") card.setAttribute("aria-pressed",String(equipped));
      if (status === "available") statusText.data = t(equipped ? "착용 중" : label);
    });
    return item;
  }

  function perks() {
    const streak = profile?.quickStreak || 0, best = profile?.bestQuickStreak || 0;
    const wins = profile?.byRoomType?.quick?.wins || 0, total = profile?.scores?.totalScore ?? 0;
    const winCount = n => t(n === 1 ? "1승" : "{n}승",{n:number(n)});
    const points = n => t("{score}점",{score:number(n)});

    function section(key, title, current, summary, amount) {
      const {header,heading,list} = perkGroup(key,title);
      const details = el("div",undefined,"reward-details");
      const count = el("b",summary), target = el("small");
      count.id = key+"-summary";
      target.id = key+"-target";
      details.append(count,target);
      const meter = el("progress");
      meter.id = key+"-meter";
      meter.setAttribute("aria-labelledby",heading.id+" "+target.id);
      list.before(details,meter);

      const available = [];
      let next, gifts = 0, pending = 0;
      for (const reward of milestones[key]) {
        const status = rewardStatus(profile,reward);
        if (status === "locked") next ??= reward;
        else if (status === "pending") pending++;
        else available.push(reward);
        if (status === "gift") gifts++;
        const goal = key === "streak" ? t("{n}연승",{n:reward.threshold}) : amount(reward.threshold);
        list.append(perkCard(reward,status,goal));
      }

      meter.hidden = !next;
      if (next) {
        meter.max = next.threshold;
        meter.value = Math.max(0,current);
        target.textContent = t("{name}까지 {amount} 남음",{name:perkName(next),amount:amount(next.threshold-current)});
      } else if (pending) {
        target.textContent = t("미수령 보상 {n}개",{n:pending});
      } else {
        target.textContent = gifts ? t("모두 착용 가능 · 선물 {n}개",{n:gifts}) : t("모두 착용 가능");
      }
      if (key === "wins" && available.length > 1) {
        const all = button(t("모두 착용"),"plain",() => {
          const next = {...state.cat};
          for (const {part,value} of available) next[part] = value;
          change(next);
        });
        all.textContent = all.title;
        header.append(all);
        refreshers.push(() => all.disabled = available.every(r => state.cat[r.part] === r.value));
      }
    }

    if (!member) options.append(el("p",t("로그인하면 특전 진행도가 기록돼요."),"decoration-note"));
    const {list} = perkGroup("special","특수 특전");
    const hidden = [];
    for (const reward of milestones.special) {
      const card = perkCard(reward,rewardStatus(profile,reward));
      if (owns(profile,reward.id) || profile?.achievements?.[reward.id]) {
        card.classList.add("revealed");
        list.append(card);
      } else hidden.push(card);
    }
    list.append(...hidden);
    section("streak","공개 대전 연승 보상",streak,t("현재 {current}연승 · 최고 {best}연승",{current:number(streak),best:number(best)}),winCount);
    section("wins","공개 대전 승리 보상",wins,t("누적 {wins}",{wins:winCount(wins)}),winCount);
    section("wings","누적 점수 날개 보상",total,t("누적 {score}점",{score:number(total)}),points);
  }

  function backItems() {
    const {field,legend} = group(itemGroups.extras.parts.decoration,3,"decoration-grid");
    field.id = "decoration";
    const total = profile?.scores?.totalScore ?? 0;
    const info = !member ? t("로그인하면 날개를 획득할 수 있어요.") :
      profile.admin ? t("관리자 · 모두 착용 가능") :
      t("누적 {score}점",{score:total.toLocaleString(language)});
    legend.replaceChildren(el("b",legend.textContent),el("span",info,"decoration-heading"));
    for (const value of Object.keys(parts.decoration)) {
      const reward = rewardFor("decoration",value);
      const unlocked = allowed("decoration",value,profile);
      const name = optionName("decoration",value);
      const card = button(name,value ? "decoration-card" : "look-card",() => wear("decoration",value));
      card.dataset.decoration = value;
      card.removeAttribute("aria-label");
      let art;
      if (value) {
        const hint = reward ? wearHint(reward) : t(value === "early" ? "관리자 지급 전용" : "관리자 전용");
        art = setupReward(card,hint,!unlocked);
        const id = "decoration:"+value;
        const detail = owns(profile,id) && profile.inventory[id].gift ? t("관리자 선물 · 영구 소장") :
          reward ? t("누적 {score}점",{score:number(reward.threshold)}) : hint;
        card.append(el("b",name),el("small",detail));
      } else {
        art = el("span");
        card.append(art,el("b",name));
      }
      field.append(card);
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
    hideHint();
    for (const node of tabs) node.setAttribute("aria-pressed",String(node.dataset.tab === tab));
    options.replaceChildren();
    refreshers = [];
    switch (tab) {
      case "looks": outfits(); break;
      case "coat":
        choices("fur",itemGroups.coat.parts.fur,4,"face",a => { a.head = "bare"; a.glasses = a.mark = ""; });
        choices("mark",itemGroups.coat.parts.mark,4,"face",a => { a.glasses = ""; });
        break;
      case "face":
        choices("lens","렌즈 · 눈 색",10);
        choices("mood",itemGroups.face.parts.mood,4,"face",a => { a.glasses = ""; });
        choices("glasses",itemGroups.face.parts.glasses,4,"face");
        choices("frame","안경 색",10);
        break;
      case "head":
        choices("head","모자 디자인",5,"head");
        choices("hat","모자 색",10);
        break;
      case "extras":
        choices("neck",itemGroups.extras.parts.neck,4,"neck");
        choices("accent","장식 색",10);
        backItems();
        break;
      case "effects": choices("effect",itemGroups.effects.parts.effect,4,"full"); break;
      case "hands": paws(); break;
      case "perks": perks(); break;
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
    tab = part === "palette" ? "head" : tabFor[part];
    panel();
    if (message) $("cat-save-info").textContent = message;
    if (!dialog.open) show("customizer");
    tabs.find(node => node.dataset.tab === tab)?.focus({preventScroll:true});
    // Shop items are often the last option, below the fold on phones.
    const selected = slot === "decoration" ? options.querySelector('#decoration [aria-pressed="true"]') :
      options.querySelector("input[name=" + slot + "]:checked")?.parentElement;
    selected?.scrollIntoView({block:"nearest"});
  }
  setupGifts(profile,wearItem);
  const enterShop = setupShop(profile, offers, {
    wear:wearItem,
    preview:(part,value) => liveAvatar(tryOn(part,value),seat),
    refreshInventory(fresh) {
      if (equal(profile.inventory,fresh.inventory) && equal(profile.decorations,fresh.decorations) &&
          equal(profile.perkConditions,fresh.perkConditions) && equal(profile.achievements,fresh.achievements)) return;
      profile.inventory = fresh.inventory;
      profile.decorations = fresh.decorations;
      profile.perkConditions = fresh.perkConditions;
      profile.achievements = fresh.achievements;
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
