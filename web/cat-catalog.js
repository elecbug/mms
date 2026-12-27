// IDs are persisted by the server. Labels stay in the client for translation.
export const fur = {
  "":"화이트", "tabby":"고등어", "ginger":"노랑", "siamese":"샴",
  "calico":"삼색", "tortie":"카오스", "black":"까망", "tuxedo":"턱시도",
  "cream":"크림", "silver":"실버", "lilac":"라일락", "peach":"복숭아"
};
export const mark = {
  "":"홍조", "heart":"볼하트", "freckle":"주근깨", "bandage":"반창고",
  "whiskers":"수염", "bolt":"번개", "star":"별사탕", "dots":"물방울"
};
export const mood = {
  "":"무표정", "smile":"방긋", "wink":"윙크", "doze":"졸려",
  "star":"반짝", "shock":"깜짝", "grin":"장난꾸러기", "heart":"반했냥"
};
export const head = {
  "":"광부 헬멧", "bare":"맨머리", "cap":"야구 모자", "beanie":"털모자",
  "wizard":"마법사", "crown":"왕관", "sprout":"새싹", "chef":"요리사",
  "ribbon":"리본", "frog":"개구리", "trophy":"금빛 트로피", "laurel":"황금 월계관", "orbit":"궤도 왕관"
};
export const glasses = {
  "":"없음", "round":"동그리", "square":"네모", "shades":"선글라스",
  "heart":"하트", "visor":"고글", "mono":"외알 안경", "patch":"안대", "comet":"혜성 안경"
};
export const neck = {
  "":"없음", "scarf":"목도리", "bell":"방울", "bow":"나비넥타이",
  "bandana":"반다나", "gem":"보석", "sailor":"세일러", "camera":"카메라", "medal":"승리 메달", "prism":"프리즘 펜던트"
};
export const hand = {
  "":"빈손", "pick":"곡괭이", "flag":"깃발", "fish":"생선",
  "milk":"우유", "wand":"요술봉", "balloon":"풍선", "flower":"꽃다발",
  "sword":"검", "shovel":"삽", "lantern":"랜턴", "gamepad":"게임패드", "phoenix":"불사조"
};
export const effect = {
  "":"없음", "stars":"별빛", "hearts":"두근두근", "bubbles":"비눗방울",
  "music":"음표", "lightning":"찌릿찌릿", "snow":"눈송이", "leaves":"나뭇잎", "fireworks":"축포", "aurora":"오로라"
};
export const decoration = {
  "":"장식 없음", robot:"로봇 날개", demon:"악마 날개", angel:"천사 날개", admin:"관리자 배지", early:"얼리어답터 날개"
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
  "lime":["연두","#a8e562","#4f9b60","#efffb2"]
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

export const parts = {fur, mark, head, hat:colors, mood, glasses, frame:colors, neck, accent:colors, left:hand, right:hand, effect, decoration};

// Keep paid items locked even if the current server omits a shop listing.
export const shopItems = {
  "head:orbit":"모자", "neck:prism":"목 장식", "effect:aurora":"주변 효과", "hand:phoenix":"손"
};

export const winRewards = [
  {wins:100, id:"wins100", part:"neck", value:"medal"},
  {wins:200, id:"wins200", part:"glasses", value:"comet"},
  {wins:500, id:"wins500", part:"effect", value:"fireworks"},
  {wins:1000, id:"wins1000", part:"head", value:"laurel"}
];

export function normalize(choice) {
  const result = {};
  for (const [key, options] of Object.entries(parts)) {
    const value = choice?.[key];
    result[key] = typeof value === "string" && Object.hasOwn(options, value) ? value : "";
  }
  return result;
}

export function owns(profile, id) {
  const item = profile?.inventory?.[id];
  return !!item && (!item.expiresAt || Date.now() < item.expiresAt);
}
