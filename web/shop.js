import {avatar, itemSprite} from "./avatar.js";
import {itemLabel, owns, paletteColors, palettes, shopItems} from "./cat-catalog.js";
import {language, t} from "./i18n.js";
import {$, api, confirmAction, el, picture, show} from "./ui.js";
import {sound} from "./sound.js";

$("shop-rewards").ontoggle = function() {
  if (this.open) this.scrollIntoView({block:"nearest"});
};

export function renderAIRewards(levels = []) {
  $("shop-ai-rewards").replaceChildren(...levels.map(({firstCoins,secondCoins},i) => {
    // Older servers omit coin amounts and cap the payout at level 5.
    const first = firstCoins ?? Math.min(i+1,5);
    const second = secondCoins ?? Math.max(1,Math.floor(first/2));
    const row = el("tr");
    const label = el("th","AI Lv."+(i+1));
    label.scope = "row";
    row.append(label, el("td","+"+first), el("td","+"+second));
    return row;
  }));
}

const categories = {gear:"장비", fur:"털색", mark:"무늬", mood:"표정", palette:"팔레트"};

function listing({item,price}) {
  const [part,value] = item.split(":");
  const group = Object.hasOwn(categories,part) ? part : "gear";
  const name = t(itemLabel(part,value));
  return {item,price,part,value,name,group};
}

function productCard(offer, select) {
  const {item,part,group,value,name} = offer;
  const card = el("button");
  card.dataset.item = item;
  const art = el("span",undefined,"item-art");
  if (group === "gear") art.append(itemSprite(item));
  else if (part === "palette") {
    const [,base,dark,light] = palettes[value];
    const strip = el("span",undefined,"palette-strip");
    strip.style.background = `linear-gradient(to right,${dark} 28%,${base} 28% 72%,${light} 72%)`;
    card.style.setProperty("--tint",dark);
    art.append(avatar({...paletteColors(value),glasses:"round",neck:"scarf"}),strip);
  } else {
    // Keep all face details visible even if the player's outfit covers them.
    art.append(avatar({head:"bare",[part]:value},"p1","face"));
  }
  offer.status = el("span");
  card.append(art, el("b",name), offer.status);
  card.onclick = () => select(offer);
  return card;
}

export function setupShop(profile, offers, {wear,preview,refreshInventory}) {
  const catalog = offers.filter(o => Object.hasOwn(shopItems,o.item)).map(listing);
  const groups = Object.keys(categories).filter(key => catalog.some(o => o.group === key));
  const filters = $("shop-filters"), items = $("shop-items");
  const editor = $("customizer"), shop = $("shop"), open = $("cat-shop"), buy = $("shop-buy");
  const hint = $("shop-hint"), error = $("shop-error");
  const hasWallet = Number.isSafeInteger(profile?.coins);
  const available = offer => profile?.admin || owns(profile,offer.item);
  let selected, visible, buying = false, revision = 0, pendingRefresh = false;
  const active = () => (editor.open || shop.open) && open.onclick === enter;

  function balance() {
    $("cat-coins").hidden = $("shop-wallet").hidden = !hasWallet;
    if (hasWallet) {
      const unlimited = profile.coins === -1;
      $("coin-balance").textContent = $("shop-balance").textContent = unlimited ? "∞" : profile.coins.toLocaleString(language);
      $("cat-coins").title = t(unlimited ? "무제한 코인" : "보유 코인");
    }
  }
  function update() {
    for (const filter of filters.children) {
      filter.disabled = buying;
      filter.setAttribute("aria-pressed",String(filter.dataset.filter === selected.group));
    }
    for (const offer of visible) {
      offer.card.disabled = buying;
      offer.card.setAttribute("aria-pressed",String(offer === selected));
      if (available(offer)) offer.status.textContent = t(profile.admin ? "관리자 권한" : "보유 중");
      else {
        const coin = picture("coin");
        coin.alt = t("코인");
        offer.status.replaceChildren(coin,String(offer.price));
      }
    }
    const owned = available(selected);
    const missing = selected.price - (profile?.coins || 0);
    hint.textContent = !hasWallet ? t("회원으로 로그인하면 코인으로 해금할 수 있어요.") :
      !owned && missing > 0 ? t("코인이 {n}개 더 필요해요.",{n:missing}) :
      selected.part === "palette" ? t("모자·렌즈·안경테·장식에 함께 적용한 뒤 따로 바꿀 수 있어요.") :
      owned ? t("저장을 누르면 착용한 모습이 적용돼요.") :
      t("해금한 아이템은 계정에 영구 보관돼요.");
    buy.disabled = buying || !hasWallet || (!owned && missing > 0);
    buy.textContent = owned ? t("입어 보기") : t("{n}코인으로 해금",{n:selected.price});
  }
  function select(offer) {
    selected = offer;
    error.textContent = "";
    $("shop-preview").replaceChildren(preview(offer.part,offer.value));
    $("shop-name").textContent = offer.name;
    $("shop-category").textContent = t(shopItems[offer.item]);
    update();
  }
  function filter(group) {
    visible = catalog.filter(o => o.group === group);
    items.dataset.group = group;
    items.replaceChildren(...visible.map(o => o.card ??= productCard(o,select)));
    select(visible.find(o => !available(o)) || visible[0]);
    // Keep the first unowned item in view even after browsing another tab.
    items.scrollTop = 0;
    if (items.clientHeight) selected.card.scrollIntoView({block:"nearest"});
  }
  function enter() {
    if (buying || !catalog.length) return;
    $("shop-rewards").open = false;
    filters.hidden = groups.length < 2;
    filters.replaceChildren(...groups.map(group => {
      const button = el("button",t(categories[group]));
      button.dataset.filter = group;
      button.onclick = () => { if (selected.group !== group) filter(group); };
      return button;
    }));
    filter(groups[0]);
    show("shop");
    selected.card.focus();
  }
  // A gift can arrive while a purchase is in flight. Fetch the final balance
  // after that write, and ignore older reads and responses for closed drafts.
  async function refresh() {
    if (buying) { pendingRefresh = true; return; }
    const current = ++revision;
    try {
      const fresh = await api("profile");
      if (!active() || current !== revision) return;
      profile.coins = fresh.coins;
      refreshInventory(fresh);
      for (const offer of catalog) {
        const latest = fresh.shop?.find(o => o.item === offer.item);
        if (latest) offer.price = latest.price;
      }
      balance();
      if (shop.open) update();
    } catch (err) {
      if (active() && current === revision) (shop.open ? error : $("cat-error")).textContent = err.message;
    }
  }
  async function purchase() {
    if (buy.disabled || !active()) return;
    const {item,price,name,part,value} = selected;
    if (available(selected)) {
      shop.close();
      wear(part,value);
      return;
    }
    const ok = await confirmAction(t("아이템을 해금할까요?"),
      t("‘{item}’ 해금에 {n}코인을 사용해요. 구매 후 잔액은 {balance}코인이에요.", {
        item:name, n:price, balance:(profile.coins-price).toLocaleString(language)
      }), t("해금하기"));
    if (!ok || !active() || !shop.open || buying) return;
    buying = open.disabled = true;
    revision++;
    update();
    try {
      const result = await api("shop/buy",{item,expectedPrice:price});
      if (!active()) return;
      profile.coins = result.coins;
      profile.inventory = result.inventory;
      balance();
      if (shop.open) {
        shop.close();
        wear(part,value,t("{item} 해금 완료! 저장을 눌러 착용하세요.",{item:name}));
        sound("reward");
      }
    } catch (err) {
      if (!active()) return;
      (shop.open ? error : $("cat-error")).textContent = err.message;
      pendingRefresh = true;
    } finally {
      buying = false;
      if (active()) {
        open.disabled = false;
        if (shop.open) update();
        if (pendingRefresh) {
          pendingRefresh = false;
          refresh();
        }
      }
    }
  }

  balance();
  open.hidden = !catalog.length;
  open.disabled = false;
  open.onclick = enter;
  buy.onclick = purchase;
  if (hasWallet) {
    // Both dialogs use this draft. A lobby visit may end without ever
    // opening the editor, or continue there after a purchase.
    const events = new AbortController();
    const dispose = () => { if (!active()) events.abort(); };
    window.addEventListener("mms-gifts-changed",refresh,{signal:events.signal});
    window.addEventListener("mms-achievement-claimed",({detail}) => {
      if (!active()) return;
      revision++;
      profile.coins = detail.coins;
      refreshInventory(detail);
      balance();
    },{signal:events.signal});
    for (const dialog of [shop,editor]) dialog.addEventListener("close",dispose,{signal:events.signal});
  }
  return catalog.length ? enter : null;
}
