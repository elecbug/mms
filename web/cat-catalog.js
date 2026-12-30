// IDs are persisted by the server. Labels stay in the client for translation.
const shopFur = {
  panda:"판다", bengal:"벵갈", snowleopard:"눈표범", redpanda:"레서판다",
  marble:"모카 마블", cloud:"뭉게구름", galaxy:"은하수", koi:"비단잉어",
  cookie:"초코칩 쿠키", orca:"범고래", tiger:"호랑이", jade:"비취", opal:"오팔"
};
const shopMarks = {
  cherry:"체리", crescent:"초승달", petals:"꽃잎", stripes:"줄무늬", diamond:"다이아", paw:"발바닥",
  clover:"네잎클로버", blaze:"불꽃", constellation:"별자리"
};
const shopMoods = {
  angry:"버럭", tears:"엉엉", pleading:"애원", dizzy:"빙글빙글",
  smug:"으쓱", content:"흐뭇", tongue:"메롱", sparkle:"초롱초롱",
  yawn:"하품", determined:"결의", coin:"코인 눈"
};
const shopHats = {orbit:"궤도 왕관", mushroom:"버섯 모자", pilot:"비행사", pirate:"해적 선장", dragon:"용의 왕관"};
const shopGlasses = {flower:"꽃 안경", goggles:"스팀 고글", neon:"네온 셔터"};
const shopNeck = {prism:"프리즘 펜던트", headphones:"헤드폰", compass:"별빛 나침반"};
const shopHands = {phoenix:"불사조", ramen:"라멘", boba:"버블티", saber:"광선검", wyvern:"아기 용"};
const shopEffects = {aurora:"오로라", butterflies:"나비 정원", meteors:"유성우", eclipse:"일식"};
// Each palette supplies a base, shadow and highlight for all color slots.
export const palettes = {
  sunset:   ["노을","#ff8761","#af3474","#ffec81"],
  lagoon:   ["라군","#20d5dc","#2855b5","#baffbe"],
  sakura:   ["벚꽃","#ffbccd","#bf618e","#fff6dc"],
  nebula:   ["성운","#9b71ff","#522899","#ff97da"],
  honey:    ["꿀단지","#ffac19","#a65421","#fff090"],
  matcha:   ["말차","#9bc968","#427355","#fff5b3"],
  berry:    ["베리","#ed4280","#872563","#ffb390"],
  midnight: ["한밤중","#3752a0","#1d2154","#6ff3ff"],
  peacock:  ["공작 깃","#0cc69f","#213387","#9dff55"],
  volcano:  ["화산","#ff5227","#651944","#ffde53"],
  champagne:["샴페인 골드","#f4d697","#a4695c","#ffffef"]
};

export function paletteColors(value) {
  return {hat:value, frame:value, accent:value, lens:value};
}

export const fur = {
  "":"화이트", "tabby":"고등어", "ginger":"노랑", "siamese":"샴",
  "calico":"삼색", "tortie":"카오스", "black":"까망", "tuxedo":"턱시도",
  "cream":"크림", "silver":"실버", "lilac":"라일락", "peach":"복숭아", ...shopFur,
  "ghost":"유령 고양이", "superghost":"슈퍼 유령 고양이"
};
export const mark = {
  "":"홍조", "heart":"볼하트", "freckle":"주근깨", "bandage":"반창고",
  "whiskers":"수염", "bolt":"번개", "star":"별사탕", "dots":"물방울", ...shopMarks
};
export const mood = {
  "":"무표정", "smile":"방긋", "wink":"윙크", "doze":"졸려",
  "star":"반짝", "shock":"깜짝", "grin":"장난꾸러기", "heart":"반했냥", ...shopMoods
};
export const head = {
  "":"광부 헬멧", "bare":"맨머리", "cap":"야구 모자", "beanie":"털모자",
  "wizard":"마법사", "crown":"왕관", "sprout":"새싹", "chef":"요리사",
  "ribbon":"리본", "frog":"개구리", "trophy":"금빛 트로피", "laurel":"황금 월계관", ...shopHats,
  "comeback":"역전의 제왕"
};
export const glasses = {
  "":"없음", "round":"동그리", "square":"네모", "shades":"선글라스",
  "heart":"하트", "visor":"고글", "mono":"외알 안경", "patch":"안대", "comet":"혜성 안경",
  "dollar":"$-$ 안경", "laser":"터미네이터 안경", "scope":"저격수의 조준경", ...shopGlasses
};
export const neck = {
  "":"없음", "scarf":"목도리", "bell":"방울", "bow":"나비넥타이",
  "bandana":"반다나", "gem":"보석", "sailor":"세일러", "camera":"카메라", "medal":"승리 메달", ...shopNeck
};
export const hand = {
  "":"빈손", "pick":"곡괭이", "flag":"깃발", "fish":"생선",
  "milk":"우유", "wand":"요술봉", "balloon":"풍선", "flower":"꽃다발",
  "sword":"검", "shovel":"삽", "lantern":"랜턴", "gamepad":"게임패드", ...shopHands, "detector":"폭발물 탐지기",
  "hourglass":"시간의 모래시계"
};
export const effect = {
  "":"없음", "stars":"별빛", "hearts":"두근두근", "bubbles":"비눗방울",
  "music":"음표", "lightning":"찌릿찌릿", "snow":"눈송이", "leaves":"나뭇잎", "fireworks":"축포",
  "battlefield":"전장", "cosmos":"우주의 지배자", ...shopEffects
};
export const decoration = {
  "":"없음", robot:"로봇 날개", demon:"악마 날개", angel:"천사 날개", admin:"관리자 배지", early:"얼리어답터 날개"
};
export const colors = {
  "":["자동","","",""],
  "blue":["파랑","#7db9ff","#3b76d4","#d0efff"],
  "gold":["금색","#ffca5e","#d8892f","#fff4af"],
  "mint":["민트","#62e6be","#22927f","#b9fff1"],
  "violet":["보라","#ba91ff","#754dc8","#ebd6ff"],
  "rose":["분홍","#ff9ac7","#d05694","#ffe1f1"],
  "coral":["빨강","#ff775f","#c13d50","#ffd3a6"],
  "ice":["눈꽃","#f4fcff","#91a8d6","#ffffff"],
  "ink":["먹색","#433d6d","#211e40","#9793c0"],
  "lime":["연두","#a8e562","#4f9b60","#efffb2"],
  ...palettes
};
export const looks = [
  ["굴착 대장", {fur:"tabby",mood:"wink",left:"pick",right:"flag",mark:"bandage",neck:"bandana",accent:"coral",hat:"gold"}],
  ["달빛 마법사", {fur:"siamese",head:"wizard",hat:"violet",glasses:"round",frame:"gold",neck:"gem",accent:"violet",left:"wand",effect:"stars"}],
  ["딸기 우유", {fur:"calico",head:"ribbon",hat:"rose",mood:"smile",neck:"bow",accent:"rose",mark:"heart",right:"milk",effect:"hearts"}],
  ["개굴 소풍", {fur:"ginger",head:"frog",hat:"lime",mood:"grin",neck:"bell",accent:"lime",left:"flower",effect:"leaves"}],
  ["네온 DJ", {fur:"tortie",head:"cap",hat:"coral",glasses:"visor",frame:"mint",neck:"camera",accent:"violet",right:"gamepad",effect:"music"}],
  ["바다 탐험가", {fur:"tuxedo",head:"bare",glasses:"patch",neck:"sailor",accent:"blue",mark:"whiskers",left:"sword",right:"fish",effect:"bubbles"}],
  ["눈꽃 여행자", {fur:"silver",head:"beanie",hat:"mint",mood:"doze",neck:"scarf",accent:"blue",mark:"dots",right:"lantern",effect:"snow"}],
  ["왕실 셰프", {fur:"cream",head:"chef",hat:"ice",glasses:"mono",frame:"gold",neck:"bow",accent:"coral",left:"fish",right:"balloon",mood:"wink",mark:"freckle"}]
];

export const parts = {fur, mark, head, hat:colors, mood, lens:colors, glasses, frame:colors, neck, accent:colors, left:hand, right:hand, effect, decoration};

// A shop listing or gift may represent more than one equipped slot.
export const catalog = {...parts, hand, palette:colors};

// Gift categories follow the same tabs that open when trying on an item.
export const itemGroups = {
  coat:{title:"털색", parts:{fur:"털색", mark:"얼굴 무늬"}},
  face:{title:"얼굴", parts:{mood:"표정", glasses:"안경"}},
  head:{title:"모자", parts:{head:"모자"}},
  extras:{title:"액세서리", parts:{neck:"목 장식", decoration:"등"}},
  effects:{title:"주변 효과", parts:{effect:"주변 효과"}},
  hands:{title:"소품", parts:{hand:"소품"}}
};
export const tabFor = Object.fromEntries(Object.entries(itemGroups).flatMap(
  ([tab,group]) => Object.keys(group.parts).map(part => [part,tab])
));

export function itemLabel(part,value) {
  if (part === "lens" && !value) return "원래 눈 색";
  const choice = catalog[part][value];
  return Array.isArray(choice) ? choice[0] : choice;
}

// Keep paid items locked even if the current server omits a shop listing.
function listings(part, options, category) {
  return Object.fromEntries(Object.keys(options).map(id => [part+":"+id, category]));
}

export const shopItems = {
  ...listings("head",shopHats,"모자"),
  ...listings("glasses",shopGlasses,"안경"),
  ...listings("neck",shopNeck,"목 장식"),
  ...listings("hand",shopHands,"손"),
  ...listings("effect",shopEffects,"주변 효과"),
  ...listings("fur",shopFur,"털색"),
  ...listings("mark",shopMarks,"얼굴 무늬"),
  ...listings("mood",shopMoods,"표정"),
  ...listings("palette",palettes,"색상 팔레트")
};

export const winRewards = [
  {wins:100, id:"wins100", part:"neck", value:"medal"},
  {wins:200, id:"wins200", part:"glasses", value:"comet"},
  {wins:500, id:"wins500", part:"effect", value:"fireworks"},
  {wins:1000, id:"wins1000", part:"head", value:"laurel"}
];

// Equipment slots and the Perks tab use the same unlock requirements.
export const milestones = {
  streak:[{id:"quick10",part:"head",value:"trophy",threshold:10}],
  wins:winRewards.map(reward => ({...reward,threshold:reward.wins})),
  wings:Object.entries({robot:100_000,demon:500_000,angel:1_000_000}).map(([value,threshold]) => ({
    id:"decoration:"+value,part:"decoration",value,threshold
  })),
  special:[
    {id:"dollar",part:"glasses",value:"dollar"},
    {id:"detector",part:"hand",value:"detector"},
    {id:"laser",part:"glasses",value:"laser"},
    {id:"comeback",part:"head",value:"comeback"},
    {id:"ghost",part:"fur",value:"ghost"},
    {id:"superghost",part:"fur",value:"superghost"},
    {id:"scope",part:"glasses",value:"scope"},
    {id:"cosmos",part:"effect",value:"cosmos"},
    {id:"hourglass",part:"hand",value:"hourglass"},
    {id:"battlefield",part:"effect",value:"battlefield"}
  ]
};
export const rewards = Object.values(milestones).flat();
export function pendingClaim(profile, id) {
  const earned = profile?.achievements?.[id];
  return !!earned && !earned.claimedAt;
}
export function rewardFor(part,value) {
  if (part === "left" || part === "right") part = "hand";
  return rewards.find(reward => reward.part === part && reward.value === value);
}

export function normalize(choice) {
  const result = {};
  for (const [key, options] of Object.entries(parts)) {
    const value = choice?.[key];
    result[key] = typeof value === "string" && Object.hasOwn(options, value) ? value : "";
  }
  // A cached player or room may still have Cosmos in the old back slot.
  if (choice?.decoration === "cosmos") result.effect = "cosmos";
  return result;
}

export function owns(profile, id) {
  const item = profile?.inventory?.[id];
  return !!item && (!item.expiresAt || Date.now() < item.expiresAt);
}
