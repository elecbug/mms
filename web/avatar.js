import {colors, normalize} from "./cat-catalog.js";

// Draw on an integer grid so the same artwork works as a small game piece,
// a wardrobe preview and a transparent sticker. Each coat has a base color,
// shadow, markings, muzzle and eye color.
const coats = {
  "":      ["#fffbee","#cac9e3","#a1a3c6","#ffffff","#241c3d"],
  tabby:   ["#b7bdce","#7885a1","#444764","#fff7ea","#211b38"],
  ginger:  ["#ffbd64","#df7841","#b85936","#fff2cd","#301e35"],
  siamese: ["#efdcbe","#b99a92","#684c51","#97716b","#91e8ff"],
  calico:  ["#fff6df","#d3b7a8","#514456","#ffffff","#251e33"],
  tortie:  ["#514153","#352b41","#ed944a","#94594c","#ffed9f"],
  black:   ["#3a3756","#24213f","#6d6887","#565270","#dfff8e"],
  tuxedo:  ["#403e59","#2d2a48","#746883","#fffdf1","#a3f5d9"],
  cream:   ["#ffecbf","#deaf89","#e3b071","#fff9dc","#573345"],
  silver:  ["#dddfee","#989bb8","#7e85a1","#fffbff","#383056"],
  lilac:   ["#d6baff","#9c7aca","#8264ba","#ffecff","#413161"],
  peach:   ["#ffc4bd","#e18997","#eb8492","#fff2dc","#58293c"],
  panda:   ["#fff9e9","#cac6d8","#393548","#ffffff","#b5f4ff"],
  bengal:  ["#ffb04e","#d26a33","#70352c","#ffe4a3","#271635"],
  snowleopard:["#e1f0f6","#9db7d1","#5f6c8d","#ffffff","#173656"],
  redpanda:["#ee7341","#c44e31","#603040","#fff0cf","#27182e"],
  marble:  ["#c58b68","#8f5143","#61384a","#fff0cc","#271835"],
  cloud:   ["#7fdfff","#539ae4","#d3f6ff","#ffffff","#193365"],
  galaxy:  ["#393472","#23204e","#8356ca","#8470bb","#fff298"],
  koi:     ["#fff8e9","#cbbec5","#f45334","#ffffff","#272137"],
  cookie:  ["#ffc774","#cd773b","#67313b","#ffe7ad","#351731"],
  orca:    ["#313565","#222548","#558bc1","#f3fbff","#73fff0"],
  tiger:   ["#ff9231","#d74b25","#352337","#fff6d7","#211730"],
  jade:    ["#19b38c","#087578","#074354","#c2ffcd","#113341"],
  opal:    ["#d5eeff","#9482ed","#fa9fe1","#fffaff","#4d3384"],
  ghost:   ["#b1f8ffc9","#66ccf2cf","#6680dfda","#ebffffed","#232964"],
  superghost:["#6a45c5df","#4d3197e6","#ab83ffed","#ddcaffed","#9dfff5"]
};
const seats = {p1:"blue", p2:"gold", p3:"mint", p4:"violet"};
const ink = "#15132f", white = "#fffdf4", cheek = "#ff8d9f", gold = "#ffce50";
const WIDTH = 40, HEIGHT = 36;
const cache = new Map();

// Frame just the accessory for the shop, using the same layers as the live cat.
const itemFrames = {
  "head:orbit": [8,0,24,12],
  "head:mushroom": [6,0,28,14],
  "head:pilot": [8,2,24,14],
  "head:pirate": [5,0,30,15],
  "head:dragon": [5,0,30,15],
  "glasses:flower": [8,12,24,11],
  "glasses:goggles": [8,13,24,10],
  "glasses:neon": [8,14,24,8],
  "neck:prism": [12,20,16,13],
  "neck:headphones": [12,21,16,10],
  "neck:compass": [12,22,16,12],
  "effect:aurora": [0,0,22,16],
  "effect:butterflies": [0,0,20,16],
  "effect:meteors": [0,0,20,16],
  "effect:eclipse": [0,0,40,36],
  "effect:battlefield": [0,0,23,20],
  "hand:phoenix": [0,11,11,18],
  "hand:ramen": [0,11,12,15],
  "hand:boba": [1,10,10,17],
  "hand:saber": [0,5,11,24],
  "hand:wyvern": [0,8,12,19]
};

export function itemSprite(item) {
  const [part,value] = item.split(":");
  const choice = normalize({head:"bare",[part === "hand" ? "left" : part]:value});
  const sprite = draw(choice,"p1",0,itemFrames[item]);
  sprite.className = "item-sprite";
  sprite.setAttribute("aria-hidden","true");
  return sprite;
}

function draw(a, seat, step = 0, crop) {
  const sprite = document.createElement("canvas");
  const [x,y,w,h] = crop || [0,0,WIDTH,HEIGHT];
  sprite.width = w;
  sprite.height = h;
  const ctx = sprite.getContext("2d");
  if (crop) ctx.translate(-x,-y);
  const sway = [0,1,1,0,0,-1,-1,0][step];
  const [fur, shade, stripe, muzzle, naturalEye] = coats[a.fur];
  const spirit = a.fur === "ghost" || a.fur === "superghost";
  const socks = a.fur === "siamese" || a.fur === "panda" || a.fur === "redpanda";
  const [,hat, dark, light] = colors[a.hat || seats[seat] || "blue"];
  const [,accent, trim, spark] = colors[a.accent || a.hat || seats[seat] || "blue"];
  const [,rim, rimDark, glint] = colors[a.frame || (a.glasses === "round" ? "coral" : "ink")];
  const frame = !a.frame && a.glasses === "round" ? "#793253" : rim;
  const mask = a.glasses === "laser" && {"#":ink,W:white,S:"#c1d6ed",B:"#8197b9",D:"#455775",
    A:a.frame ? frame : "#65efff",R:"#ee133f",M:"#8e163a",P:"#ff745d"};
  function box(x, y, width, height, color) {
    ctx.fillStyle = color;
    ctx.fillRect(x,y,width,height);
  }
  function dot(x,y,color) { box(x,y,1,1,color); }
  // All left-side drawings can be reflected around the center of the cat.
  function mirror(fn) {
    ctx.save();
    ctx.translate(WIDTH, 0);
    ctx.scale(-1, 1);
    fn();
    ctx.restore();
  }
  function pair(fn) { fn(); mirror(fn); }
  function stamp(x, y, rows, palette) {
    for (const [j, row] of rows.entries()) {
      for (let i=0; i<row.length; i++) {
        const color = palette[row[i]];
        if (color) dot(x+i, y+j, color);
      }
    }
  }
  // Chamfered, one-pixel outlines keep the separate layers legible.
  function tile(x,y,w,h,fill,edge = ink) {
    box(x+1,y,w-2,h,edge);
    box(x,y+1,w,h-2,edge);
    box(x+1,y+1,w-2,h-2,fill);
  }

  function decoration() {
    if (a.decoration === "admin") {
      // A gilt shield and laurel. Leave room for the trophy handles.
      const metal = {"#":ink,W:white,Y:"#fff4a5",G:gold,O:"#d87b26",A:"#5f1831"};
      stamp(0,0,a.head === "trophy" || a.head === "laurel" || a.head === "orbit" || a.head === "comeback" ? [
        ".#####.", "#WWWWW#", "#GYAYG#", "#GAYAG#", "#GAAAG#",
        "#GAGAG#", "#GAGAG#", ".#OGO#.", "..###.."
      ] : [
        ".#######.", "#WWWWWWY#", "#YYYAYYG#", "#YYAYAYG#", "#GAYYYAG#", "#GAAAAAG#",
        "#GAGGGAG#", "#OAGGGAO#", ".#OGGGO#.", "..#OGO#..", "...###..."
      ],metal);
      pair(() => stamp(0,12,[
        "....##", "...#Y#", "..#YG#", "..#GO#", "##.##", "#Y##..##",
        "#GY#.#Y#", ".#GO#YG#", "..#O#GO#", "##.#G##", "#Y###O##", "#GYYO#G##",
        ".#GGGO#GG##", "..####OGGO#", "......####"
      ],metal));
      if (!a.effect) stamp(34,3,["..G..","..Y..","GYWYG","..Y..","..G.."],metal);
      return;
    }
    // The wing tips sweep up the sides of the face. Handheld props go in front.
    if (a.decoration === "robot") {
      pair(() => stamp(0,5,[
        ".##",          "#WW#",         "#BWH#",        "#BCH#",
        "#BCHD#",       ".#BCBD#",      ".#BCHBD#",     "##DBCBD#",
        "#W#DBCHB#",    "#BC#DBCD#",    "#BCH#DDB#",    ".#BCB#DD#",
        ".#DBCH#B##",   "#####B#WC#",   "#WH##DB#CB#",  "#BCHB####DB#",
        ".#BBCH#OO#D#", ".#DDBB#OW#BD#", "..##DD####BH#", ".#CH##BCHBCD#",
        ".#HB#.#DBBD#", "..##...###"
      ],{"#":ink,W:white,H:"#bffaff",C:"#30f9ff",B:"#3e9bff",D:"#3748ae",O:"#ff9a49"}));
    } else if (a.decoration === "demon") {
      pair(() => stamp(0,5,[
        ".....##",        "....#H#",       "...#HH#",       "..#HRV##",
        ".#PPVVVP##",     "#PVVVVVVP##",   "#VVRRPVVRR#",   "#VRSRPRVRS#",
        "#VRSRPVRRS#",    "#VRSSVPRRS#",   "#VRRSVPRRV#",   "#VRSVVRRRS#",
        "#VS#VRVSR#",     "#V#.#RVSR#",    "#V#.#RVRS#",    "##..#VVRRS#",
        "....#V#VRSV#",   "....##.#VRSV#", "........#VRSV#", ".........#VVR#",
        "..........#VV#",  "...........##"
      ],{"#":ink,H:"#ffde8b",R:"#ff5266",S:"#a52452",V:"#6f3794",P:"#e582fb"}));
    } else if (a.decoration === "angel") {
      pair(() => stamp(0,5,[
        ".##",          "#WW#",          "#WWW#",         "#WWW#",
        "#BWWW#",       ".#WWW#",        ".#BWWW#",       "###BWWW#",
        "#WWBSWWW#",    "#WWWBSWW#",     ".#BWWWBSW#",    "..#BWWWWW#",
        "###SBBWWB#",   "#WWWWBBBG#",    "#BWWWWWGYG#",   ".#BBWWGYWY#",
        "..##BGGYGG#",  ".#WWGWWGBB#",   ".#BWWWBBWB#",   "..#BBBWBBW#",
        "...###WWBB#",  ".....#BBBB#",   "......####"
      ],{"#":ink,W:white,B:"#b8ddff",S:"#8296d8",G:gold,Y:"#fff3a0"}));
    } else if (a.decoration === "early") {
      // Crystal feathers with gold filigree and a glint on each wingtip.
      const crystal = {"#":ink,W:white,Y:"#fff8ae",G:gold,O:"#cb7429",
        M:"#81ffe1",T:"#10cfba",B:"#2c85ce",V:"#7043bf",L:"#c59eff"};
      pair(() => {
        stamp(0,3,[
          "....##",        "...#WY#",       "...#YMG#",      "...#WMT#",
          "...#YMMG#",     ".###GMMT#",     "#WY##MTB#",     "#YMG#GTTB#",
          "#WMMG#TBG#",    "#YMTMGBB#",     ".#GTTMBV#",     ".#BTBBGB#",
          "..#GBBBV#",     ".###GVV##",     "#WYYG#VYG#",    ".#MMBGYWYG#",
          "..#TTBGYGOB#",  "...#BBBGOBT#",  "..##GVV#BTM#",  ".#YL#G#VTMM#",
          ".#LVVGVBTTG#",  ".#V#VBBBGG#",   "..#.#GGO##",    ".....##"
        ],crystal);
        if (!a.effect) {
          if (step === 2 || step === 3) dot(1,5,white);
          else stamp(0,4,[".Y.","YWY",".Y."],crystal);
        }
      });
    }
  }

  // Use a single translucent silhouette so the wings show through.
  // Keep the usual eye and paw positions, but trail away into mist below them.
  function spiritCat() {
    const royal = a.fur === "superghost";
    const mist = {"#":royal ? "#392071" : "#374690da",F:fur,S:shade,B:stripe,W:muzzle,
      C:royal ? "#70fff4" : "#e1fffa",M:royal ? "#50cafbbe" : "#76f1ff94",
      V:royal ? "#a173ff91" : "#8093e685",G:gold,Y:"#ffffbe"};
    if (royal && !a.decoration) {
      // Two little spirits hover out of phase with one another.
      function wisp(dy) {
        stamp(1,4+dy,[
          "....V..","...VM..","..VMC.V",".VMCMCM","VMCWCCM","MCW#W#C",
          "MCWWWWC",".MCCCMM","..VMVM.","...V..."
        ],mist);
      }
      wisp(sway);
      mirror(() => wisp(-sway));
    }
    pair(() => stamp(8,6,[
      "..##........","..#C#.......",".#CWC#......",".#CBBC######",
      ".#CBBBCWWWWW",".#CBBCWWWWWW",".#CCWFFFFFFF",".#CWFFFFFFFF",
      ".#CFFFFFFFFF",".#WFFFFFFFFF","#CFFFFFFFFFF","#CFFFFFFFFFF",
      "#CFFFFFFFFFF","#CSFFFFFFFFF","#CSSSSFFFFFW",".#CCSSSSWWWW",
      "..##CWSSSWWW","....##CCCCCC","......######"
    ],mist));
    if (royal) {
      stamp(17,10,["..YY..",".YG...",".YG..Y",".GGYG.","..GG.."],mist);
      pair(() => stamp(9,12,["..C...",".BC...","BBCC..","...C..","......","..B..."],mist));
    } else {
      stamp(17,10,["..BB..",".BWWB.","BWCWWB",".BWWB.","..BB.."],mist);
    }
    stamp(11,25,[
      "..#CFFWWWWWWFFCC#","..#CSFFWWWWFFSSC#","..#CSSFFFFFFSSSC#........V",
      "..#CSSSFFFFSSSSCC#......MV","...#CSSSSSSSSSSSCCM...VMM","...#CBBSSSSSSSSSSCCCMMCCM",
      "....#MCBBBBBBBBSSSSSSCCM",".....VMMCCBBBBBBBBCCCMV",".......VMMCCCCCCCCMMV"
    ],mist);
    stamp(12+sway,34,["...V....VMMMMMV.....M","V....VMMVVV......VM"],mist);
    const [x,y] = [[19,29],[21,30],[24,31],[27,31],[30,31],[33,30],[35,28],[36,26]][step];
    stamp(x-1,y-1,[".M.","CWC",".M."],mist);
    pair(() => stamp(5+sway,20-sway,[".V.",".M.","MC.",".M."],mist));
  }

  function body() {
    // Curled tail, hind paws, body and bib.
    box(25,29,8,4,ink);
    tile(30,24,5,8,fur);
    box(25,30,7,2,shade);
    box(31,27,3,2,stripe);
    box(13,22,14,11,ink);
    box(14,23,12,9,fur);
    box(15,24,10,8,shade);
    box(17,24,6,8,fur);
    box(18,25,4,6,muzzle);
    pair(() => {
      tile(12,30,7,5,fur);
      box(13,33,5,1,shade);
      dot(14,32,shade);
      dot(16,32,shade);
      box(11,23,4,7,ink);
      box(12,24,3,5,shade);
    });
    if (a.fur === "calico" || a.fur === "tortie") {
      box(14,25,3,4,stripe);
      box(23,27,3,4,"#ed944a");
    }
    if (socks) pair(() => box(13,31,5,3,stripe));
    if (a.fur === "panda") {
      box(14,24,12,3,stripe);
      box(31,25,3,6,stripe);
    } else if (a.fur === "redpanda") {
      box(31,25,3,2,muzzle);
      box(31,27,3,2,shade);
      box(30,30,4,1,muzzle);
      pair(() => box(14,24,3,6,stripe));
    } else if (a.fur === "bengal" || a.fur === "snowleopard") {
      pair(() => {
        box(14,24,3,2,stripe);
        box(16,27,2,1,stripe);
        box(13,31,2,1,stripe);
      });
      box(31,25,3,1,stripe);
    } else if (a.fur === "marble") {
      stamp(16,25,["CC...B","BCC..B","BBCCBB",".BBCCB","..BBCC"],{C:muzzle,B:stripe});
    } else if (a.fur === "cloud") {
      box(31,25,3,3,white);
      pair(() => box(13,32,5,2,white));
      box(16,25,8,4,stripe);
      box(17,24,6,6,white);
    } else if (a.fur === "galaxy") {
      stamp(17,25,["..Y..",".PYP.","YYWYY",".PYP.","..Y.."],{Y:gold,W:white,P:stripe});
      dot(32,26,white);
      dot(15,31,gold);
      dot(26,32,"#6efcff");
    } else if (a.fur === "koi") {
      box(15,25,3,4,stripe);
      box(23,27,3,3,naturalEye);
      box(23,31,3,1,stripe);
      box(31,25,3,2,naturalEye);
    } else if (a.fur === "cookie") {
      stamp(17,25,["..CC..",".CCC.B","..CCBB","BB....","BC..CC","...CCB"],{B:stripe,C:muzzle});
      box(31,25,3,2,stripe);
      dot(31,25,shade);
      pair(() => box(13,31,2,2,stripe));
    } else if (a.fur === "orca") {
      box(17,24,6,7,muzzle);
      box(18,31,4,1,stripe);
      box(31,27,3,2,muzzle);
      pair(() => box(14,32,3,2,muzzle));
    } else if (a.fur === "tiger") {
      pair(() => {
        box(13,31,5,2,muzzle);
        box(15,25,3,1,stripe);
        box(15,28,3,1,stripe);
      });
      box(31,25,3,1,stripe);
      box(30,30,4,1,stripe);
    } else if (a.fur === "jade") {
      stamp(17,25,["..GG..",".GWWG.","GWLSSG",".GDSG.","..GG.."],
        {G:gold,W:muzzle,L:fur,S:shade,D:stripe});
      pair(() => box(13,31,5,1,gold));
      box(31,27,3,1,gold);
    } else if (a.fur === "opal") {
      stamp(17,25,["P..CC.","PPWWCC","PWWYY.","SWWY.P","CSWWPP","CCSSP."],
        {P:stripe,W:muzzle,C:"#62e7ea",Y:"#ffdd95",S:shade});
      pair(() => box(13,31,5,1,"#62e7ea"));
      box(31,25,3,2,"#62e7ea");
      if (step >= 4) stamp(31,26,[".W.","WWW",".W."],{W:white});
    }
  }

  function face() {
    // Ears and stepped silhouette.
    pair(() => {
      stamp(9,6,[".##...",".#F#..","#FFF#.","#FPPF#","#FPPPF","#FPPFF","#FFFFF"],
        {"#":ink, F:a.fur === "redpanda" ? muzzle : socks ? stripe : fur, P:a.fur === "redpanda" ? stripe : cheek});
    });
    box(15,9,10,2,ink);
    box(14,10,12,5,fur);
    box(9,13,22,9,ink);
    box(8,16,24,5,ink);
    box(10,21,20,2,ink);
    box(12,22,16,2,ink);
    box(14,23,12,2,ink);
    box(10,12,20,9,fur);
    box(9,16,22,5,fur);
    box(11,21,18,1,fur);
    box(13,22,14,1,fur);
    box(14,23,12,1,shade);
    box(16,23,8,1,fur);
    if (a.fur === "tabby" || a.fur === "ginger") {
      box(19,10,2,6,stripe);
      pair(() => {
        box(15,11,2,4,stripe);
        box(10,15,3,2,stripe);
        box(9,18,3,1,stripe);
        box(11,21,2,1,stripe);
      });
    } else if (a.fur === "calico") {
      box(10,12,7,5,"#fa9c46");
      box(13,10,4,4,"#fa9c46");
      box(17,11,2,4,"#fa9c46");
      box(10,17,3,3,"#fa9c46");
      box(24,11,5,5,stripe);
      box(21,11,5,4,stripe);
      box(27,15,3,4,stripe);
      box(24,21,4,1,"#fa9c46");
    } else if (a.fur === "tortie") {
      box(11,12,5,4,stripe);
      box(14,10,3,4,stripe);
      box(17,14,3,4,stripe);
      box(10,17,3,3,"#a45740");
      box(22,12,5,3,"#ad5e40");
      box(27,14,3,5,stripe);
      box(24,20,5,2,stripe);
      box(13,21,3,2,stripe);
      box(20,16,2,6,"#c66d43");
    } else if (a.fur === "siamese") {
      box(16,14,8,8,stripe);
      box(12,16,16,5,stripe);
      box(14,21,12,2,stripe);
      box(13,15,14,2,"#87635b");
    } else if (a.fur === "tuxedo") {
      box(19,15,2,5,muzzle);
      box(18,18,4,4,muzzle);
      box(16,20,8,3,muzzle);
      box(14,21,12,2,muzzle);
      box(16,23,8,1,muzzle);
    } else if (a.fur === "panda") {
      pair(() => stamp(11,14,[
        "...SSS.","..SSSSS",".SSSSSS","SSSSSSS","SSSSSSS",".SSSSS.","..SSS.."
      ],{S:stripe}));
    } else if (a.fur === "bengal") {
      // Rosettes, brow stripes and a pale ruff under the whiskers.
      pair(() => stamp(9,10,[
        "......B..B.", "......BB.B.", ".BB....B.B.", ".BSB...B.BB",
        "..BB.BB...B", "....BSB....", "BB...B....S", "SSB........",
        "BB.........", "...CC......", "B.CCCCC....", "..B.BCCCC..", "....CCCCC.."
      ],{B:stripe,S:shade,C:muzzle}));
    } else if (a.fur === "snowleopard") {
      pair(() => stamp(9,10,[
        "........B..", "......B.S..", ".S.BB...SB.", ".B.BSB.....",
        ".S..B..BB..", "...S...SB..", "BB........C", "SB..CCCCC.C",
        "..B.CCCCCCC", "....CCCCCCC", "BB.CCCCCCCC", "..BB..BBCCC", "....S..CCCC"
      ],{B:stripe,S:shade,C:muzzle}));
    } else if (a.fur === "redpanda") {
      pair(() => stamp(9,12,[
        ".CC........",".CCC.......","..CC..CC...",".....CCCC..",
        "C...SSSSS..","CC.S....S..","CCC.....C..","CCCC...CCC.",
        "CCCCC.SSCCC","..CCCC.SSCC","....CCCSCCC"
      ],{C:muzzle,S:shade}));
    } else if (a.fur === "marble") {
      // One continuous swirl across the forehead, curling around the eyes.
      stamp(9,10,[
        ".....BBBCCCCBB.CC.....",".....BBCCBBBCC.CC.....","..CCCCCCBB.BCC.CBB....",
        ".CCBBBBBB.CCC.BBB.CCC.",".B.BBB..CCCC.BBBCCC.B.",".BBB..CC..BBBBCCC..BB.",
        "BB..CC...BBBCC....BBCC","B.C......BCC......B.CC","B.C......CC.........CB",
        "B.CC.....CC........CBB","BB.CCC.........CCCCBB.","..BBBBB.......BBBBB...",
        "....CCCCC....CCC......"
      ],{C:muzzle,B:stripe});
    } else if (a.fur === "cloud") {
      stamp(11,10,["......WWW......",".....WWWWW..W..","...WWWWWWWWWWW.","..CCCCCCCCCCCCC"],
        {W:muzzle,C:stripe});
      pair(() => stamp(9,16,[
        ".WW........","WWWW.......","WWWW.......","WWWWW......","WWWWWWW....",
        "..WWWWWWWWW","....CCCCWWW"
      ],{W:muzzle,C:stripe}));
    } else if (a.fur === "galaxy") {
      stamp(9,10,[
        ".....B....Y....PP.....",".........YWY..PPL.....","..PW......Y.PPLL..B...",
        ".PP.......PPPLLP....P.","..PP....PPPPLLPP.B....","....PPPPPLLPP.........",
        "..Y....PLLPP......P...",".YWY...PP...........B.","..Y................P..",
        "........B..........Y..",".....P.........P..YWY.","......LL......PL...Y.."
      ],{P:stripe,L:"#ec8ce7",B:"#6eeaff",Y:gold,W:white});
    } else if (a.fur === "koi") {
      stamp(9,10,[
        "........RRRR..........",".....B.RRRRRR..B......",".RR...RRRRRRRR.BBB....",
        ".RRR...RRRRRR...BB.RR.",".RRRR...RRRR......RRR.",".BRR.....RR......RRBB.",
        "BBB..............R.BBB","BB..................BB",".........RR......RRRR.",
        ".RR......RR......RRRRR","RRRRR...........RRRBB.","..RRRR..........R.BB..",
        "....BB..........RR...."
      ],{R:stripe,B:naturalEye});
    } else if (a.fur === "cookie") {
      // Uneven chocolate chips with a toasted rim and crumbs.
      stamp(9,10,[
        ".....SBB...C.C..S.....",".....BBB..CC....B.....",".C....S..C...SBBB.CC..",
        ".CC...C..BBS..BB..C...",".SBB.C...BB..........S",".BBBS..C..S...CC...BBS",
        ".SB........C......BBBS","C...C....C.........SC.",".C.......S....C.......",
        ".........C....C...C..S","S..BB.............B.CS","..CBBS..CCCCCC...BBS..",
        "....SSCCCCCCCCCCSS...."
      ],{B:stripe,S:shade,C:muzzle});
    } else if (a.fur === "orca") {
      pair(() => stamp(9,10,[
        ".....SSSBBB","....B......","...BB......","..WWW......",
        ".WWWWW.....",".WWWB......","..B........","S.........S",
        "SS.........","BBS........","WWBBB...WWW","..WWWWWWWWW","....WWWWWWW"
      ],{S:shade,B:stripe,W:muzzle}));
      box(16,23,8,1,muzzle);
    } else if (a.fur === "tiger") {
      pair(() => {
        box(10,8,3,1,stripe);
        stamp(9,10,[
          "......KK..K",".......KK.K",".KK....SKKK",".KKK.....KK",
          "..SKK.....K",".WWWWW.....","KK.WWWW....","SKK..WW....",
          "W.KK.......","WW.......WW","KKWW...WWWW","..KKWWWWWWW","....KWWWWWW"
        ],{K:stripe,S:shade,W:muzzle});
      });
      box(16,23,8,1,muzzle);
    } else if (a.fur === "jade") {
      pair(() => stamp(9,10,[
        ".....SS...G",".....D...GW","..LL..S.GWL",".WWLL..GLLS",
        ".W..LL..GSS",".L....L..GD","SS........G","DS........L",
        "GDS.......W","LGSS...LLWW","LLGG..LWWWW","..LLGGWWWWW","....SSGWWWW"
      ],{L:"#6bf6ae",S:shade,D:stripe,W:muzzle,G:gold}));
    } else if (a.fur === "opal") {
      stamp(9,10,[
        ".....PPYY..CCC..S.....",".....PPYYWCC...SS.....",".CC..WWYWC....S..PPC..",
        ".CCCWWWWC...SS..PPCCC.",".YYCC..C..SS...PP.CYY.",".PYYC...SS..WWWW..YYP.",
        "SPP....W...WWYYW...PPS","CSS...WW..WWYYW....SSC","CCC...P..WWYY..CC..SSS",
        "Y..C..PP.WW...CCC..PPY","YPPC....PP....CC..PPYY","..PPCCC......SS...PP..",
        "....SSPPWWWWW..CCC...."
      ],{P:stripe,W:muzzle,C:"#62e7ea",Y:"#ffdd95",S:shade});
      for (const [x,y,offset] of [[15,13,0],[28,17,2],[23,12,4],[11,17,6]]) {
        const phase = (step+offset)%8;
        if (phase === 0) stamp(x-2,y-2,["..S..",".SWS.","SWWWS",".SWS.","..S.."],{W:white,S:shade});
        else if (phase === 1 || phase === 7) stamp(x-1,y-1,[".S.","SWS",".S."],{S:shade,W:white});
        else if (phase === 2 || phase === 6) dot(x,y,white);
      }
    } else if (a.fur !== "") {
      pair(() => box(10,17,2,1,shade));
    }
    if (a.fur) {
      box(17,20,6,3,muzzle);
      box(16,21,8,1,muzzle);
    }
  }

  function headwear() {
    switch (a.head) {
      case "bare": return;
      case "mushroom": {
        const cap = {"#":ink,H:a.hat ? hat : "#ff515b",D:a.hat ? dark : "#bc264b",
          L:a.hat ? light : "#ff9771",W:white,C:"#fff1c4",O:"#df9865"};
        pair(() => stamp(6,0,[
          "........######",".....###LLLHHH","...##LLHHHHWWW","..#LLHHHHHWWWW",
          "..#LHHHHHHWWWW",".#LHHWWWWHHWWW",".#HHWWWWWHHHHH","#LHHWWWWWHHHHH",
          "#HHHHWWWHHHDDD","#DDHHHHDDDDDDD",".##DDDDDDDDDDD","...##CCOCCOCCO",
          ".....##COCCOCC",".......#######"
        ],cap));
        return;
      }
      case "pilot": {
        const leather = {"#":ink,B:"#934934",S:"#592d32",G:gold,Y:"#ffefa4",W:white,
          H:a.hat ? hat : "#4baaca",D:a.hat ? dark : "#275180",L:a.hat ? light : "#9affff"};
        pair(() => stamp(8,2,[
          "........####",".....###BBBS","....#BBBBBBS","...#B######S",
          "..#B#YYYGGG#",".###GYWWWLHG","##SGYWWLHHHD","#GSGGWLHHHDD",
          "#GS#GGHHHDDG","#SSS#GGGGGG#","#BS#S######S","#BS#########",
          "#SS#........",".##........."
        ],leather));
        tile(18,7,4,4,"#d27539");
        box(19,8,2,1,gold);
        return;
      }
      case "pirate": {
        const captain = {"#":ink,W:white,G:gold,Y:"#fff59e",B:"#343052",S:"#574d75",
          H:a.hat ? hat : "#ea2946",D:a.hat ? dark : "#a61940",L:a.hat ? light : "#ff9690"};
        stamp(24,0,["....####","..##LLH#",".#LHHH#.","#LHHDD#.","#HH###..","#HD#....","#D#....."],captain);
        pair(() => stamp(5,1,[
          "............###","..........##SSS",".........#SSBBB","........#SBBBGG",
          "###....#SBBGGBB","#YG##.#SBBGBBBB",".#YYG##BBGBBBBB","..#GYYGGGBBBBBB",
          "...#BGGGBBBBBBB","....#BBBBBBBBBB","....#BBBBBBBBBB",".....#DDHHHHHHH",
          "......#DDDDDDDD",".......########"
        ],captain));
        stamp(16,5,["..WWWW..",".WWWWWW.","WW#WW#WW",".W#WW#W.","..WWWW..","..W##W.."],captain);
        return;
      }
      case "dragon": {
        const dragon = {"#":ink,W:white,G:gold,Y:"#fff9aa",O:"#ce662d",K:"#353153",
          H:a.hat ? hat : "#59dfbc",D:a.hat ? dark : "#14758d",L:a.hat ? light : "#a9fff2",
          E:step === 5 ? "#ff5121" : "#fff067",R:"#f0323a"};
        pair(() => {
          stamp(5,0,[
            "...##.........#","..#Y#........#G",".#YG#....#...#Y",".#YG#....#G.#YG",
            ".#YOG#..#YG#HGO",".#GGOG##YG#HLHG","..#YGGGGO#HLHDG","..#HOGGO#HHHDDG",
            ".#LH#HHHHHDDKK#","..#HD#Y##K###G#","...#H#GEERR#G#G","..#HDK##RRR##HG",
            "...#DKH#KKK#H#O","....###GHHHGGG#",".......########"
          ],dragon);
          stamp(5,3+sway,[".L.","LWL",".L."],dragon);
          if (step > 1 && step < 6) stamp(5,8-sway,["H..","LH.","LLH",".LH"],dragon);
        });
        stamp(17,6,["..GG..",".GYHG.","GYWLHG","GLHHHG",".GHOG.","..GG.."],dragon);
        if (step < 4) dot(18+step,9-step%2,white);
        return;
      }
      case "comeback": {
        const ember = {"#":ink,K:"#2c213e",S:"#574963",H:"#998398",W:white,
          Y:"#fff494",G:gold,O:"#ff7e25",R:"#ff294a",D:"#b51248"};
        pair(() => {
          stamp(7,1+sway,[
            ".......R.....",".R....RO.....",".RO...ROR....",".ROR.OGO.R...",
            "ROGORGYOOR...","ROYGYYYGGR...",".ROYYYYYOR...","..RROOOOR...."
          ],ember);
          stamp(9,0,[
            "..........#",".........#G","..#......#Y","..#G#...#GS",
            "..#HS#.#HSK","..#KS###SKK","...#KSSKKKG","...#KGGKKGY",
            "...#GYRG#GW","...#KGDK#GR","...#KKKKK#G","..#SHSSSSS#",
            "..#KKKKKKKK","...########"
          ],ember);
          dot(10+sway,2-sway,ember.O);
        });
        stamp(17,6,["..GG..",".GWRG.","GWRRRG","GRRRDG",".GDDG.","..GG.."],ember);
        return;
      }
      case "orbit": {
        // The back of the ring disappears behind the planet. The little
        // satellite follows the tilt of its two arcs.
        const space = {"#":ink,W:white,Y:"#fff6a8",G:gold,B:"#608fff",C:"#86f3ff",
          L:light,H:hat,D:dark,V:"#643da9",P:"#bc81ff"};
        const [x,y] = [[10,9],[15,10],[21,9],[27,7],[30,4],[27,2],[21,2],[13,5]][step];
        const satellite = () => stamp(x-2,y-2,["..B..","..C..","BCWCB","..C..","..B.."],space);
        stamp(8,1,[
          "..............#########.", "..........####GGYYYYYYG#",
          ".......###YYYY####....G#", "....###YYG####",
          "..##YYG###", ".#YG###", "#YG#"
        ],space);
        if (step > 4) satellite();
        stamp(14,0,[
          "....####....", "..##LLHH##..", ".#LWWLHHHD#.", ".#LLHHHHHD#.",
          "#LHHHHLHHDD#", "#HLLLHHDDDV#", "#HHHHDDVVVV#", "#DDDDVVPPVV#",
          ".#VVPPPVVV#.", ".#PPVVVVVV#.", "..##VVVV##..", "....####...."
        ],space);
        stamp(8,4,[
          ".....................#G#", "...................##YG#",
          "................###YYG#.", ".............###YYGG##..",
          "#G#......####YYGG###....", "#YG######YYGGG###.......",
          ".#YYYYYYGG###...........", "..########.............."
        ],space);
        if (step <= 4) satellite();
        return;
      }
      case "laurel": {
        const metal = {"#":ink,W:white,Y:"#fff9a4",G:gold,O:"#ce6725"};
        pair(() => stamp(7,1,[
          "....###......", "....#WY#.....", "....#YGG#....",
          ".###.#GO#.##.", ".#WY##GO##W#.", ".#YGG#OG#YG#.",
          "..#OGG#GGGO#.", "##.##GOOGO#..", "#WYY##GOG#...",
          ".#YGGGG#OG###", "..##OOOGGGGOO", "....#########"
        ],metal));
        stamp(16,6,["...##...","..#LL#..",".#LWAA#.","#LWAADD#",".#AADD#.","..#DD#..","...##..."],
          {"#":ink,W:white,A:hat,L:light,D:dark});
        if (step === 2 || step === 6) stamp(step === 2 ? 9 : 28,1,[".W.","WYW",".W."],metal);
        return;
      }
      case "trophy": {
        // The #1 is lettering drawn in pixels, independent of device fonts.
        const bronze="#bc6324", shine="#fff4a0";
        pair(() => {
          stamp(6,1,[".DDDDDDD","DYYYYYYY","DYWDDDDD","DYYD....",".DYD....",".DYBDDDD","..DBBYYY","...DDDDD"],
            {D:ink,Y:gold,W:shine,B:bronze});
        });
        box(12,0,16,8,ink);
        box(13,1,14,6,gold);
        box(14,2,1,5,shine);
        box(25,2,2,5,"#ffae31");
        box(11,0,18,2,ink);
        box(12,1,16,1,shine);
        box(13,7,14,2,ink);
        box(14,7,12,1,gold);
        box(15,8,10,2,ink);
        box(16,8,8,1,bronze);
        box(18,9,4,3,ink);
        box(19,9,2,2,gold);
        tile(14,10,12,4,"#9b532f");
        box(17,11,6,2,gold);
        stamp(15,2,[".X.X...X.","XXXXX.XX.",".X.X...X.","XXXXX..X.",".X.X..XXX"], {X:"#744019"});
        return;
      }
      case "crown":
        stamp(11,3,[
          "........##........","..#....#HH#....#..",".#H#..#HLLH#..#H#.",
          ".#LH##HHHHHH##HL#.","..#HHHHH##HHHHH#..","..#HHHH#RR#HHHH#..",
          "..#HLHH#RR#HHLH#..","..#HHHHH##HHHHH#..","..#DDDDDDDDDDDD#..",
          "..#LLLLLLLLLLLL#..","..##############.."
        ],{"#":ink,H:hat,D:dark,L:light,R:"#ff517e"});
        return;
      case "sprout":
        stamp(18,7,["#H#","#D#","#D#"],{"#":ink,H:hat,D:dark});
        stamp(13+sway,2,["..###.........",".#LLH#...####.","#HHHHH#.#LLLH#",".#DHHH##HHHH#.","..####HD####..",".....#H#......"],
          {"#":ink,L:light,H:hat,D:dark});
        return;
      case "ribbon":
        stamp(19,5,[".###......###.","#LLH#....#LLH#","#LHHH####HHHL#","#HHHD#LH#DHHH#","#HHHD#HH#DHHH#","#DHHH####HHHD#",".#DD#....#DD#.","..##......##.."],
          {"#":ink,H:hat,D:dark,L:light});
        return;
      case "wizard":
        stamp(11,1,[
          "..........######..",".........#HHHHHH#.","........#HHHHDDDD#",".......#LLHHHD###.",
          "......#LHHHHHD#...",".....#LHHHHHHHD#..","....#LHHHWHHHHD#..","...#LHHHWWWCHHHD#.",
          "...#HHHHHWHHHHHD#.","..#DDDDDDDDDDDDD#.","..#CCCCCCCCCCCCC#."
        ],{"#":ink,H:hat,D:dark,L:light,W:white,C:gold});
        tile(6,11,28,4,hat);
        box(7,13,26,1,dark);
        return;
      case "chef":
        tile(10,4,20,7,hat);
        tile(14,2,12,8,hat);
        box(12,6,16,4,hat);
        box(16,3,6,1,light);
        pair(() => {
          box(12,5,3,1,light);
          box(14,8,1,3,dark);
          box(17,7,1,4,dark);
        });
        tile(12,10,16,5,hat);
        box(13,13,14,1,dark);
        return;
      case "frog":
        tile(9,7,22,8,hat);
        box(10,13,20,1,dark);
        pair(() => {
          tile(10,4,7,8,hat);
          box(11,7,5,5,hat);
          box(12,6,3,4,white);
          box(13,7,2,2,ink);
          box(11,11,3,1,cheek);
          box(17,11,2,1,ink);
        });
        box(19,12,2,1,ink);
        return;
      case "beanie":
        tile(11,7,18,7,hat);
        tile(14,5,12,6,hat);
        box(12,8,16,4,hat);
        tile(17,1,6,6,light);
        box(18,5,4,1,dark);
        for (let x=13; x<=27; x+=3) box(x,8,1,4,dark);
        tile(8,11,24,5,hat);
        box(9,14,22,1,dark);
        box(24,12,4,2,light);
        return;
      case "cap":
        tile(10,7,20,7,hat);
        tile(13,5,14,6,hat);
        box(11,8,18,4,hat);
        box(18,4,4,2,ink);
        box(19,4,2,1,light);
        box(12,8,2,4,light);
        box(25,6,1,6,dark);
        stamp(18,7,[".W.","WWW",".W."],{W:white});
        tile(8,11,21,4,dark);
        box(9,12,18,1,light);
        return;
      default:
        // Mining helmet with a lamp and two cat-ear bumps.
        tile(9,8,22,7,hat);
        box(10,7,20,3,ink);
        box(11,7,18,4,hat);
        box(11,6,18,1,ink);
        pair(() => {
          box(13,5,4,2,ink);
          box(14,6,2,1,hat);
          box(11,11,4,1,dark);
        });
        tile(7,12,26,4,hat);
        box(8,14,24,1,dark);
        box(12,8,4,1,light);
        box(11,9,2,1,light);
        tile(16,9,8,7,light);
        box(18,10,4,5,white);
        box(19,11,2,3,hat);
    }
  }

  function expression() {
    // Only tint the eyes. A coat can reuse its natural eye color for markings.
    const [,iris,edge,shine] = colors[a.lens];
    // Thin eyelids need more contrast than the pupils on light coats.
    const eye = a.lens === "ice" ? edge : iris || naturalEye;
    function openEye() {
      if (iris) {
        stamp(13,16,[".##.","#WI#","#I##",".SL."],
          {"#":ink,W:white,I:iris,S:edge,L:shine});
        return;
      }
      box(14,17,2,3,eye);
      dot(14,17,white);
    }
    switch (a.mood) {
      case "smile":
        pair(() => { box(13,18,4,1,eye); box(14,17,2,1,eye); dot(13,19,eye); dot(16,19,eye); });
        break;
      case "wink":
        openEye();
        box(23,18,4,1,eye); dot(25,17,eye); dot(25,19,eye);
        break;
      case "doze":
        pair(() => { box(13,19,4,1,eye); dot(12,18,eye); dot(17,18,eye); });
        break;
      case "star":
        pair(() => stamp(12,16,["..D..",".DWD.","DWGWD",".DWD.","..D.."],{D:ink,G:iris || gold,W:shine || white}));
        break;
      case "heart":
        pair(() => stamp(12,16,[".R.R.","RWRRR","RRRRR",".RRR.","..R.."],{R:iris ? eye : "#ee3772",W:white}));
        break;
      case "shock":
        pair(() => {
          tile(12,16,5,5,white);
          if (iris) box(13,17,3,2,iris);
          box(14,17,1,2,ink);
        });
        break;
      case "grin":
        pair(() => { box(14,17,2,3,eye); box(12,16,2,1,edge || eye); dot(16,18,eye); });
        break;
      case "angry":
        pair(() => stamp(12,16,["EE....",".EEE..","..EWEE","..EE.."],{E:eye,W:white}));
        break;
      case "tears":
        pair(() => stamp(13,17,["...EE","EEE..",".BW..",".BW..",".CB..",".BB.."],
          {E:eye,W:"#b6faff",C:"#2dccff",B:"#2482df"}));
        break;
      case "pleading":
        pair(() => stamp(12,16,["..###.",".#WW##",".#W###",".#BBWC","..CCC."],
          {"#":ink,W:white,B:edge || "#6755b6",C:iris || "#50caff"}));
        break;
      case "dizzy":
        pair(() => stamp(12,16,["EEEEE","EWWWE","EWEWE","EWEEE","EWWWW"],{E:eye,W:muzzle}));
        break;
      case "smug":
        pair(() => stamp(13,17,["EEEEE",".WEW.",".EEE."],{E:eye,W:white}));
        box(13,15,3,1,eye);
        dot(16,16,eye);
        break;
      case "content":
        pair(() => stamp(12,16,["..EE..",".EEEE.","E....E"],{E:eye}));
        break;
      case "tongue":
        pair(() => stamp(13,16,["EE...",".EEE.","...EE",".EEE.","EE..."],{E:eye}));
        break;
      case "sparkle":
        pair(() => stamp(13,15,[".###.","##Y##","#WY##","YYWYY","#VYV#",".###."],
          {"#":"#292553",V:edge || "#8156ce",Y:iris || gold,W:white}));
        break;
      case "yawn":
        pair(() => stamp(12,16,["...EE.","......","E....E",".EEEE."],{E:eye}));
        break;
      case "determined":
        pair(() => stamp(12,15,["EE....",".EEE..",".WEEEE",".WWEWE","..EEE."],
          {E:edge || eye,W:white}));
        break;
      case "coin":
        pair(() => {
          stamp(12,14,["..###..",".#WYY#.","#WGDGG#","#YGDGG#","#YGDGD#",".#GDD#.","..###.."],
            {"#":ink,W:white,Y:shine || "#ffed71",G:iris || gold,D:edge || "#d07213"});
          if (step < 3) dot(14+step,16+step,white);
        });
        break;
      default: pair(openEye);
    }
    if (a.mood === "shock" || a.mood === "smile" || a.mood === "grin") {
      box(18,20,4,2,ink);
      box(19,22,2,1,ink);
      box(19,21,2,1,cheek);
      if (a.mood === "grin") box(18,20,4,1,white);
    } else if (a.mood === "tears" || a.mood === "dizzy") {
      stamp(18,20,[".##.","#RR#","#PP#"],{"#":ink,R:"#a02650",P:cheek});
    } else if (a.mood === "tongue") {
      stamp(17,20,["######",".#PPR.",".#RPR.","..RR.."],{"#":ink,P:cheek,R:"#de3d70"});
    } else if (a.mood === "angry") {
      stamp(17,21,[".####.","#....#"],{"#":ink});
    } else if (a.mood === "pleading") {
      stamp(18,21,[".##.","#..#"],{"#":ink});
    } else if (a.mood === "smug") {
      stamp(18,20,["....#",".###."],{"#":ink});
    } else if (a.mood === "content") {
      stamp(17,20,["#.##.#",".#..#."],{"#":ink});
    } else if (a.mood === "yawn") {
      stamp(17,19,["..##..",".#RR#.","#RRRR#",".#PP#.","..##.."],{"#":ink,R:"#8c214b",P:cheek});
    } else if (a.mood === "determined") {
      stamp(17,20,[".####.","#WWWW#",".####."],{"#":ink,W:white});
    } else if (a.mood === "coin") {
      stamp(17,20,["#....#",".####.","..RR.."],{"#":ink,R:"#dd4777"});
    } else {
      box(19,20,2,1,ink);
      dot(18,21,ink); dot(21,21,ink);
      if (a.mood === "wink" || a.mood === "heart") { dot(17,20,ink); dot(22,20,ink); }
    }
  }

  function markings() {
    // Small painted motifs replace the blush under the original markings.
    switch (a.mark) {
      case "cherry":
        pair(() => stamp(9,17,["..GG",".G..","RRR.","RWR.",".DD."],
          {G:"#259e4a",R:"#ef1a48",D:"#972351",W:"#ffadac"}));
        return;
      case "crescent":
        stamp(9,17,[".GG.", "GW..", "GW..", ".GWG", "..OO"],{G:gold,W:"#ffefa1",O:"#cc741b"});
        stamp(27,18,[".O.","OWO",".O."],{O:"#ed8822",W:gold});
        return;
      case "petals":
        pair(() => stamp(9,17,[".P..","PRPP","RGPR","PRRP",".P.P"],
          {P:"#ff92bf",R:"#de357c",G:gold}));
        return;
      case "stripes":
        pair(() => stamp(9,18,[".TT..","TT.B.","..BB.",".BB.."],{T:"#19cdb0",B:"#3c5abd"}));
        return;
      case "diamond":
        pair(() => stamp(8,17,["..B..",".BWB.","BWWTB",".BTB.","..B.."],
          {B:"#4a40c6",W:"#91ffff",T:"#4398fc"}));
        return;
      case "paw":
        pair(() => stamp(8,17,[".P.P.","P...P","..P..",".PPP.",".PSP."],{P:"#dc4079",S:"#ff83ab"}));
        return;
      case "clover":
        pair(() => stamp(8,17,["LG.LG","GGGGG",".GYD.","GGDDD","DG.DD","..D.."],
          {G:"#20bf5f",L:"#94de32",D:"#0a865d",Y:gold}));
        return;
      case "blaze":
        pair(() => stamp(8,16,["..R..","..RR.",".RO.R",".ROOR","ROYYR",".RYR."],
          {R:"#ec3140",O:"#ff8028",Y:"#fff165"}));
        return;
      case "constellation":
        pair(() => stamp(8,16,["..B..",".BWB.","..BS.",".B..S","BYBS.",".B..B","...BWB","....B."],
          {B:"#6043d7",S:"#4a99ff",W:step < 4 ? white : gold,Y:step < 4 ? gold : white}));
        return;
    }
    pair(() => box(10,20,3,1,cheek));
    switch (a.mark) {
      case "heart": pair(() => stamp(10,19,["R.R","RRR",".R."],{R:"#f0527b"})); break;
      case "freckle": pair(() => { dot(10,19,"#713a36"); dot(11,20,"#713a36"); dot(13,20,"#713a36"); }); break;
      case "bandage": tile(10,19,7,4,"#ffcc96","#804044"); box(13,20,1,2,white); break;
      case "whiskers": pair(() => { box(6,19,5,1,ink); box(6,21,4,1,ink); }); break;
      case "bolt": stamp(10,18,[".GG","GG.",".GG",".G."],{G:gold}); break;
      case "star": pair(() => stamp(10,19,[".G.","GWG",".G."],{G:gold,W:white})); break;
      case "dots": pair(() => { dot(10,19,"#7ab9ff"); box(11,20,2,1,"#79ceff"); dot(13,21,white); }); break;
    }
  }

  function glasses() {
    if (!a.glasses) return;
    if (a.glasses === "flower") {
      const petals = {G:gold,Y:"#fff9a5",F:a.frame ? frame : "#ff83b0",
        L:a.frame ? glint : "#ffe0ca",D:a.frame ? rimDark : "#b52670"};
      pair(() => stamp(8,12,[
        "......FF....","...FFLFFLFF.","..LFFDLLDFFF","..LFFYYYYFFD","...FY....YF.",
        ".FLFY....GFD",".FFFG....GFD","...FG....GF.","..FFDGGGGFFD","..FFFDFDFFD.","...DD.FD.D.."
      ],petals));
      box(19,17,2,2,ink);
      box(19,17,2,1,gold);
      return;
    }
    if (a.glasses === "goggles") {
      const brass = {"#":ink,W:white,C:"#95f1ff",B:"#3087be",V:"#363369",
        F:a.frame ? frame : "#db8036",L:a.frame ? glint : "#ffe69a",D:a.frame ? rimDark : "#834345"};
      tile(8,16,24,4,brass.D);
      pair(() => stamp(10,13,[
        "...####...","..#LLFL#..",".#L#BB#F#.","#LF#WCB#F#","#LBCBBBVF#",
        "#FBBBBVVF#","#FD#VV#DF#",".#LF##FD#.","..#FFDD#..","...####..."
      ],brass));
      pair(() => dot(8,17,brass.L));
      return;
    }
    if (a.glasses === "neon") {
      const lights = a.frame ? [glint,frame,rimDark] : ["#76faff","#9886ff","#ff4ba5"];
      pair(() => {
        stamp(8,14,[
          "############","#KKKKKKKKKKK",".#KKKKKKKKKK",".#KKKKKKKK##",
          "..#KKKKKKK#.","..#KKKKKKK#.","...#KKKKK#..","....#####..."
        ],{"#":ink,K:"#292250"});
        // A reflection moves from the bridge toward each temple.
        for (let i=0;i<3;i++) {
          box(9+i,15+2*i,10-i,1,lights[i]);
          const x = 18-step-i;
          if (x >= 9+i) dot(x,15+2*i,white);
        }
      });
      return;
    }
    if (a.glasses === "scope") {
      const scope = {"#":ink,F:a.frame ? frame : "#46607c",H:a.frame ? glint : "#a5d4e6",
        D:"#032d3a",B:"#146557",C:"#22e57d",W:"#beffad"};
      stamp(20,12,[
        "...#####.....","..#HHFFF#....",".#HBBDDBF#...","#HBDDDDDB####",
        "#FBDDDDDBF#C#","#FDDDDDDDF#C#","#FBDDDDDBF###","#FBDDDDDB#...",
        ".#FBBDBBF#...","..#FFFFF#....","...#####....."
      ],scope);
      const x = 25+sway, y = 17+[0,0,1,1,0,0,-1,-1][step];
      for (const sign of [-1,1]) {
        dot(x+sign*3,y,scope.C);
        dot(x+sign*2,y,scope.W);
        dot(x,y+sign*3,scope.C);
        dot(x,y+sign*2,scope.W);
      }
      dot(x,y,white);
      return;
    }
    if (mask) {
      stamp(20,15,[
        "#WS#######B#", "#D#MRPRRM#D#", "#B#RPWPRR#B#",
        "#D#MRPRRM#D#", "#SB######BS#", ".#DBSSB#AS#.", "..#D#D#DS#..",
        "..#B#B#B#...", "...#####...."
      ],mask);
      const pulse = [2,3,3,2,1,0,0,1][step];
      box(29,16,4+pulse,3,"#ff193540");
      box(28,17,8+pulse,1,mask.R);
      box(26,17,3+pulse,1,mask.P);
      box(25,17,pulse > 1 ? 2 : 1,1,white);
      return;
    }
    if (a.glasses === "dollar") {
      // Stamp both dollar signs upright. Only the temples are mirrored.
      const metal = {"#":ink,W:white,Y:a.frame ? glint : "#fff4a0",
        G:a.frame === "ink" ? "#969ac6" : a.frame ? frame : gold,O:a.frame ? rimDark : "#df8322"};
      pair(() => stamp(8,16,["###","OGG","###"],metal));
      stamp(17,16,["######","YGGGGO","######"],metal);
      for (const x of [10,21]) {
        stamp(x,12,[
          "...###...", "..##Y###.", ".#WYYYYG#", "#YY#G###.", "#YY#G##..",
          ".#YYGGG#.", "..##G#GG#", ".###G#GO#", "#YGGGGO#.", ".###G##..", "...###..."
        ],metal);
      }
      if (step === 2 || step === 6) stamp(step === 2 ? 10 : 27,12,[".Y.","YWY",".Y."],metal);
      return;
    }
    if (a.glasses === "comet") {
      // Swept temples and matching star rims around the two tinted lenses.
      box(18,17,4,2,ink);
      const comet = {"#":ink,W:white,Y:a.frame ? frame : gold,L:a.frame ? glint : "#fff5ab",
        V:"#393178",B:"#6469dd",C:"#6de6ff"};
      pair(() => {
        stamp(5,13,["BB....",".CCB..","...WC.","..BBBC"],comet);
        stamp(9,13,[
          ".....#.....","....#Y#....","...#YLY#...","###YBBBY###",
          "#YLWCVVVYY#",".#YVVVVVY#.","..#YVBVY#..","..#YY#YY#..","..###.###.."
        ],comet);
      });
      return;
    }
    if (a.glasses === "patch") {
      for (let i=0; i<5; i++) box(10+i*3,16+i,4,1,ink);
      tile(11,15,7,6,frame);
      box(13,17,3,1,glint);
      return;
    }
    if (a.glasses === "mono") {
      for (let i=0; i<5; i++) dot(11,19+i,frame);
      dot(12,23,glint);
    } else {
      box(9,17,3,1,rimDark);
      box(18,17,4,1,frame);
      box(28,17,3,1,rimDark);
    }
    if (a.glasses === "visor") {
      tile(10,15,20,6,rimDark);
      box(11,16,18,2,frame);
      box(11,19,18,1,"#55faff");
      box(13,16,4,1,glint);
      box(13,17,2,1,glint);
      return;
    }
    function lens() {
      if (a.glasses === "heart") {
        stamp(11,15,[".FF..FF.","FLFFFFLF","FFFFFFFF",".FFFFFF.","..FFFF..","...FF..."],{F:frame,L:glint});
      } else if (a.glasses === "shades") {
        box(11,16,8,4,frame);
        box(12,20,6,1,rimDark);
        box(12,17,4,1,glint);
        box(12,18,2,1,glint);
      } else {
        const cut = a.glasses === "square" ? 0 : 1;
        box(11+cut,15,8-2*cut,1,frame);
        box(11+cut,20,8-2*cut,1,frame);
        box(11,15+cut,1,6-2*cut,frame);
        box(18,15+cut,1,6-2*cut,frame);
        if (cut) { dot(12,16,frame); dot(17,16,frame); dot(12,19,frame); dot(17,19,frame); }
        box(13,16,2,1,glint);
      }
    }
    lens();
    if (a.glasses !== "mono") mirror(lens);
  }

  function neckwear() {
    if (!a.neck) return;
    if (!crop) {
      tile(12,23,16,4,accent);
      box(13,25,14,1,trim);
    }
    switch (a.neck) {
      case "headphones": {
        const audio = {"#":ink,K:"#403759",S:spark,A:accent,T:trim,W:white};
        pair(() => stamp(12,23,[
          "...#####","..#SSAAA",".#SA####",".#TKKA#.",
          ".#AKWS#.","..#KSA#.","...#TT#.","....##.."
        ],audio));
        return;
      }
      case "compass": {
        const dial = {"#":ink,Y:"#fff3a3",G:gold,O:"#bb6827",B:"#13335e",S:spark,A:accent,T:trim};
        pair(() => stamp(12,22,[".###....","#SAA##..",".#TAAA##","..##TTA#"],dial));
        stamp(15,24,[
          "..######..",".#YYGGGG#.","#YBBBBBBG#","#YBBBBBBG#","#YSBBBBSG#",
          "#GSBBBBYG#","#GBBBBBBO#","#GBBBBBBO#",".#GOOOOG#.","..######.."
        ],dial);
        // Swap the two needle colors after a half turn.
        const needle = [
          ["....N.","...NN.","..GN..","..SG..",".SS...",".S...."],
          ["......","......",".SSGNN","SSGNN.","......","......"],
          [".S....",".SS...","..SG..","..GN..","...NN.","....N."],
          ["...S..","..SS..","..SG..","..GN..","..NN..","..N..."]
        ];
        const red = "#ff4646";
        stamp(17,26,needle[step%4],{G:gold,N:step < 4 ? red : white,S:step < 4 ? white : red});
        break;
      }
      case "prism": {
        const gem = ["#8affed","#61dfff","#7897ff","#b585ff","#ff9bed","#ffb376","#fff7a7","#93ffd3"];
        const facets = {"#":ink,G:gold,W:white,Y:"#ffef93",V:"#693ab6",
          L:gem[step],C:gem[(step+1)%8],R:gem[(step+2)%8]};
        // Show the full chain when the collar isn't being worn.
        if (crop) pair(() => stamp(12,20,[
          "...#####", ".##YGGGG", "#YG#####", "#G#.....", "#GG##...", ".##GG##."
        ],facets));
        pair(() => stamp(13,24,["YG...","..YG.","....G"],facets));
        stamp(15,25,[
          "..######..", ".#YGGGGG#.", "#YWWLLRRG#", "#GWLCCRVG#",
          ".#GLCRVG#.", "..#GCVG#..", "...#GG#...", "....##...."
        ],facets);
        if (step < 5) stamp(14+step*2,25,[".L.","LWL",".L."],facets);
        break;
      }
      case "medal":
        pair(() => stamp(13,23,["#SAA#..",".#SAA#.","..#SAT#","...#AT#"],
          {"#":ink,S:spark,A:accent,T:trim}));
        // The paw print swings from the ribbon while the collar stays fixed.
        stamp(16+sway,26,["..####..",".#WYYG#.","#YBYYBG#","#BYYGGB#","#YGBBGG#","#GBBBBO#",".#GOOO#.","..####.."],
          {"#":ink,W:white,Y:"#fff7a5",G:gold,O:"#d67625",B:"#a94827"});
        break;
      case "scarf":
        tile(13,24,5,7,trim); box(14,25,3,4,accent);
        box(13,24,14,1,accent); box(14,28,3,1,spark);
        break;
      case "bow":
        pair(() => {
          tile(13,23,6,6,accent); box(17,25,2,2,trim); dot(14,24,spark);
        });
        tile(18,24,4,4,accent); break;
      case "bandana":
        for (let i=0;i<5;i++) {box(13+i,25+i,14-i*2,2,ink);box(14+i,25+i,12-i*2,1,accent);}
        box(19,26,2,2,spark);
        break;
      case "gem":
        stamp(16,24,["...DD...","..DSSD..",".DSAASD.","DSTAATSD",".DTATTD.","..DTTD..","...DD..."],{D:ink,S:spark,A:accent,T:trim}); break;
      case "sailor":
        pair(() => { box(15,25,3,1,white); box(17,26,2,1,accent); box(18,27,2,2,trim); });
        box(19,26,2,4,cheek); break;
      case "camera":
        tile(15,25,10,6,accent); tile(18,26,4,4,trim); dot(19,27,spark); dot(16,26,white);
        break;
      case "bell":
        tile(17,25,6,6,gold); box(18,28,4,1,"#9b592e"); dot(19,26,white); dot(20,29,ink);
    }
  }

  function prop(which) {
    const maple = "#bf713c";
    if (!which) return;
    if (["pick","flag","wand","sword","shovel","flower"].includes(which)) {
      box(5,18,3,13,ink);
      box(6,18,1,12,maple);
    }
    const palette = {D:ink,A:accent,T:trim,W:white,S:spark,G:gold,P:cheek,B:"#84d2ff",L:"#78d47b",R:"#ff516d",O:"#ed9043"};
    switch (which) {
      case "ramen": {
        const bowl = {...palette,Y:"#ffef91",C:"#bb3644",H:"#b5feea"};
        // Two chopsticks, a soft-boiled egg and a curl of steam.
        for (let i=0; i<4; i++) {
          dot(3+[0,1,1,0,0,-1,-1,0][(step+i)%8],12+i, i ? white : bowl.H);
        }
        stamp(0,11,[
          ".........O..","........O..O","........O.O.",".......O.O..",
          "...DDDDDD...",".DDYYWWWGDD.","DLYGYWOWYGYD","DWWWWWWWWWWD",
          "DRRCRRRRCRRD",".DRWWRRWWCD.",".DRRRRRRCCD.","..DCCCCCCD..",
          "...DDWWDD...","....DDDD...."
        ],bowl);
        break;
      }
      case "boba":
        stamp(1,10,[
          "......DD..",".....DRD..",".....DPD..","....DRD...","..DDDDDD..",
          ".DWWSSSSD.","DPPPPPPPPD","DDDDDDDDDD",".DWYYGGGD.",".DWYGYGGD.",
          ".DWGGGGOD.",".DGGDGGOD.",".DDOGODOD.",".DOGDGODD.","..DODDOD..","..DDDDDD.."
        ],{...palette,Y:"#ffeda9"});
        break;
      case "saber": {
        const beam = a.accent ? accent : "#23fbff";
        box(3,7,5,15,beam+"55");
        box(4,6,3,16,beam);
        box(5,7,1,15,white);
        const y = 20-2*step;
        box(3,y,5,1,beam);
        dot(4,y,white);
        stamp(1,21,[
          ".DDDDDDD.","DSBBBBBSD",".DDGGGDD.","..DTTTD..","..DASAD..","..DTTTD..","..DSBSD..","...DDD..."
        ],palette);
        break;
      }
      case "wyvern": {
        const dragon = {D:ink,W:white,Y:"#ffef98",G:gold,L:"#98ff92",M:"#25c389",T:"#047178",V:"#7855c5",P:"#ff91d6"};
        // The hatchling perches on the paw while its wing beats behind it.
        stamp(0,19,[
          "....DDDD...","...DMMYYD..","D..DMMLYYD.","DMDTMMLYYD.",".DTTMDLMD..","..DDDDDD..."
        ],dragon);
        const wing = [0,1,2,2,1,0,0,0][step];
        stamp(0,13+wing,[
          "DD....","DLD...","DMLDD.","DMPPLD","DTVPML",".DTVTM","..DDTM"
        ].slice(wing),dragon);
        stamp(3,10-sway,[
          "...D..D..","..DGDGD..","..DGLMD..",".DLLLLMD.","DLWLLWLD.",
          "DLDLLDLD.","DLMMLLMD.",".DLYYYD..","..DYYMD..","..DTYMD..","..DTTMD.."
        ],dragon);
        stamp(1,8+(step%3),[".G.","GWG",".G."],dragon);
        break;
      }
      case "hourglass": {
        const sand = {"#":ink,W:white,Y:"#fff7ae",G:gold,O:"#cc6330",C:"#8ffaff",B:"#4d69c6",V:"#30225c"};
        // Tip the empty top bulb onto its side before the loop starts again.
        ctx.save();
        if (step === 7) ctx.transform(0,1,-1,0,25,14);
        stamp(0,14,[
          ".#########.","#YWYGGGGOO#",".#WCCCCCB#.",".#CWVVVVB#.","..#CVVVB#..",
          "...#CVB#...","..#CVVVB#..",".#CWVVVVB#.",".#CCCCCCB#.","#YWYGGGGOO#",".#########."
        ],sand);
        if (step < 2) box(3,17,5,1,sand.G);
        if (step < 4) box(4,18,3,1,sand.Y);
        if (step < 6) {
          dot(5,19,sand.G);
          dot(5,20+step%2,sand.Y);
        }
        if (step < 2) box(4,22,3,1,sand.G);
        else box(3,22,5,1,sand.G);
        if (step >= 4) box(4,21,3,1,sand.Y);
        if (step >= 6) dot(5,20,sand.G);
        ctx.restore();
        break;
      }
      case "detector": {
        const radar = {"#":ink,S:"#a1bdd4",B:"#526484",M:"#134541",L:"#58ffc0",D:"#198768",
          Y:"#fff2a6",G:gold,O:"#e98421",R:step < 2 ? "#ffac80" : "#ff455d",W:white};
        // Search coil below the paw and a sweeping radar above the grip.
        stamp(0,29,[
          ".....#S#..","..###SS#..",".#WSSSSS#.","#S######S#","#B#....#B#",".#SSSSSS#.","..######.."
        ],radar);
        stamp(0,8,[
          "..##.......",".#WR#......",".#RR#......","..##.......","..#........",
          ".#########.","#YGGGGGGOO#","#Y#######O#","#G#MDDDM#O#","#G#DMMRD#O#",
          "#G#DMLMD#O#","#G#DMMMD#O#","#G#MDDDM#O#","#O#######O#","#OO#R##B#O#","#OOO###OOO#",".#########."
        ],radar);
        const [dx,dy] = [[0,-1],[1,-1],[1,0],[1,1],[0,1],[-1,1],[-1,0],[-1,-1]][step];
        dot(5+dx,18+dy,radar.L);
        dot(5+2*dx,18+2*dy,white);
        break;
      }
      case "phoenix": {
        const fire = {"#":ink,W:white,Y:"#fff3a0",G:"#ffbf37",O:"#ff7627",R:"#f82d4c",P:"#a51756"};
        // Tail plumes hang outside the paw. Folding the wing only changes
        // the outer silhouette, leaving the eye and beak clear.
        stamp(0,19,[
          "....##...","...#RR###","..#OGOOR#",".#GYGRR#.",".#YOR#G#.",
          "#GGR#.#..","#OR#.....","#R#......","#P#......",".#......."
        ],fire);
        stamp(1,11-sway,[
          "..#...#...","..#R.#O#..",".#RO#YG#..",".#OGGGO#..",
          "..#YYYGG#.","..#WWG#G##",".#OGGGGYY#",".#OGGYY##.",
          "#ROGYW#...","#ROGYY#...",".#ROG#....","..###....."
        ],fire);
        const wings = [
          ["#.....","#R#...","#GO#..","#YGO#.","#GYGO#","#OGYO#",".#OGR#","..#R#."],
          ["#.....","#O##..","#YGO#.","#GYGO#","#OGYO#",".#OGR#","..#R#."],
          ["##....","#YGO#.","#GYGO#","#OGYO#",".#OGR#","..#R#."],
          ["..###.",".#GGO#","#GYGO#","#YGO#.","#O##..","#....."]
        ];
        const wing = [0,1,2,3,3,2,1,0][step];
        stamp(0,13+[0,1,2,5][wing]-sway,wings[wing],fire);
        dot(1+(step%3),11-step,step < 4 ? gold : fire.O);
        break;
      }
      case "pick":
        stamp(1,14,["....DDD....","..DDWBBDD..",".DWWWBABBD.","DWBBTDTTTBD","DBDDD.DDDTD","DD.......DD"],palette);
        break;
      case "flag":
        stamp(0,12,[".....DDD","...DDRWD",".DDRRRRD","DRRRRRRD",".DRRRRRD","..DDDRRD",".....DDD"],palette);
        break;
      case "fish":
        stamp(2,19,["...DD...","..DBWD..",".DBBWBD.","DBDWBBD.","DBBBBDD.","DBBWBDD.",".DBBBD..","..DBD...",".DBBBD..","DDDDDDD."],palette);
        break;
      case "milk":
        stamp(2,18,["..DDDD..",".DWWWWD.","DSSSSSSD","DWWWWWWD","DWBWWBWD","DWBBBBWD","DWWBBWWD","DWWWWWWD","DBBBBBBD",".DDDDDD."],palette);
        break;
      case "wand":
        stamp(1,12,["....D....","...DGD...","...DWD...","DDDWWGDDD","DGGWGGGGD",".DGWGGGD.","..DGGGD..","..DGDGD..",".DD...DD."],palette);
        break;
      case "balloon":
        box(5,22,1,6,white);
        box(5+sway,18,1,5,white);
        stamp(1+sway,10,["..DDDDD..",".DWWAAAD.","DWWAAAAAD","DWAAAAAAD","DAAAAAAAD","DAAAAAATD",".DAAAATD.","..DAATD..","...DDD...","....A...."],palette);
        break;
      case "flower":
        stamp(1,15,["...DDD...","..DRRRD..",".DDRRRDD.","DRRGGGRRD","DRRGGGRRD",".DDRRRDD.","..DRRRD..","...DDD...","LLL..L.LL",".LLLLLLL."],palette);
        break;
      case "sword":
        stamp(3,9,["...D...","..DWD..",".DWWBD.",".DWWBD.",".DWWBD.",".DWWBD.",".DWWBD.",".DWWBD.",".DWWBD.",".DWWBD.",".DWWBD.","DDDDDDD","DGGAGGD","DDDDDDD"],palette);
        break;
      case "shovel":
        stamp(3,12,["...D...","..DWD..",".DWWBD.","DWWWBBD","DWWWBDD","DWWBBDD",".DBBBD.","..DDD.."],palette);
        break;
      case "lantern":
        stamp(1,17,["...DDD...","..D...D..",".DDDDDDD.",".DAAAAAD.","DDDDDDDDD","DGGGWGGGD","DGWWWGGGD","DGGWWGGGD","DOOGGGOOD","DDDDDDDDD",".DTTTTTD.","..DDDDD.."],palette);
        break;
      case "gamepad":
        stamp(0,21,["..DDDDDD..",".DAAAAAAD.","DADAAAASAD","DDDDAARADD","DADDAAAAAD","DTTDDDDTTD","DDD....DDD"],palette);
    }
  }

  function paw(holding) {
    const x = holding ? 5 : 9;
    if (spirit) {
      stamp(x,25,[".MCCCM.","CFBFBFS","CFFFFFS",".MSSSM.","..MMM.."],
        {F:fur,B:stripe,S:shade,C:"#bdfffc",M:"#6adff7a8"});
      return;
    }
    const pad = a.fur === "panda" || a.fur === "redpanda" ? ink : shade;
    tile(x,25,7,5,socks ? stripe : fur);
    box(x+1,28,5,1,pad);
    dot(x+2,26,pad);
    dot(x+4,26,pad);
  }

  function effects() {
    const palette = {G:gold,W:white,P:"#ff88af",V:"#caa0ff",B:"#74e4ff",L:"#92ec87"};
    if (a.effect === "cosmos") {
      const space = {"#":ink,W:white,Y:"#fff095",G:gold,O:"#ff8444",R:"#ba395e",
        C:"#9affff",B:"#499bff",V:"#6546c6",P:"#c59bff",L:"#987bffad"};
      // The two stars trade places after eight frames, keeping the loop seamless.
      const orbit = [[4,22],[3,16],[5,11],[10,7],[17,4],[24,3],[30,5],[35,9],
        [37,14],[36,20],[33,26],[28,30],[22,32],[15,32],[9,30],[6,27]];
      orbit.forEach(([x,y],i) => {
        const [nx,ny] = orbit[(i+1)%orbit.length];
        dot(x,y,space.L);
        dot(Math.round((x+nx)/2),Math.round((y+ny)/2),space.L);
        if (i%8 === step) stamp(x-1,y-1,[".C.","CWC",".C."],space);
      });
      // With a back item the open corners leave room for the planets
      // without covering the badge or hiding them behind the wings.
      stamp(a.decoration ? 29 : 0,a.decoration ? 1-sway : 6-sway,[
        "....###....","..##YYY##..",".#YWYYGGO#.",".#YYGGOO#PP",
        "#GGGO#PPPW#","#O#PPPW#R#.","PPP##OORR#.","..##RRR##..","....###...."
      ],space);
      stamp(a.decoration ? 0 : 31,a.decoration ? 26+sway : 16+sway,[
        "...###...",".##CCC##.",".#CWCCB#.","#CBCCBBB#","#BBBBCCV#",
        "#VBCCBVV#",".#BBVVV#.",".##VVV##.","...###..."
      ],space);
      const star = ["..G..",".GYG.","GYWYG",".GYG.","..G.."];
      if (a.decoration) stamp(32+sway,29,star,space);
      else pair(() => stamp(3+sway,1,star,space));
      return;
    }
    if (a.effect === "battlefield") {
      const battle = {"#":ink,W:white,C:"#8ef5ff",B:"#82a5d4",S:"#49577e",D:"#252744",
        R:"#ff4050",M:"#ae264b",O:"#ff782e",G:"#ffc332",Y:"#fff58b",A:"#a25255"};
      function missile(x,y) {
        stamp(x,y,[
          ".......####","......#WRR#",".....#WWRR#","....#WWBBM#",
          ".###WCCBB#.","#RRWWBSB#..",".#RWBSS##..","..#SS#RR#..",
          ".OY##..R#..","OGY....#...","R.........."
        ],battle);
        if (step%2) stamp(x-1,y+9,[".OG","RO.","O.."],battle);
      }
      function mine(x,y,armed) {
        stamp(x,y,[
          "...B...","B.#S#.B",".#WBS#.","BSBXRSB",".#SDD#.","B.#D#.B","...B..."
        ],{...battle,X:armed ? white : battle.R});
      }
      function burst(x,y) {
        stamp(x,y,[
          "....R......",".R..O....R.",".OR.G...O..","..OGYG.OO..","R.OGYYGG..R",
          "ROGYWWYGGOO",".OGWWWWYO..","..GYWWYGOR.","ROGYYYYGOOR",".ROGGOOO...",
          "....RO..R.."
        ],battle);
      }
      if (crop) {
        missile(0,0);
        mine(2,13,false);
        burst(12,8);
        return;
      }
      // Alternate the two mines. Frame zero shows a live mine and a blast
      // together, including when animation is disabled or a sticker is saved.
      function flank(age,flight) {
        missile(flight-2,8-2*flight);
        if (age < 3 || age === 7) {
          mine(0,28,age === 2);
          if (age === 2) stamp(2,24,[".G.","GWG",".G."],battle);
        } else if (age === 3) {
          stamp(0,27,["...Y...","O.GWG.O",".GWWWG.","YWWWWWY",".GWWWG.","O.GWG.O","...Y..."],battle);
        } else {
          const rise = age-4;
          stamp(0,21-2*rise,[
            "..BBB...",".BSSSBB.","BSSDDSSB","SSDDDDSS",".DDAADD.",".AADDAA.","...AA..."
          ],battle);
          if (age < 6) burst(0,25-rise);
          else stamp(1,25,[".OO..R.",".R...O.","...G...","O.....R","..OO..."],battle);
          dot(0,21-rise,battle.G);
          dot(8,23-2*rise,battle.O);
          dot(6,18-rise,battle.R);
        }
      }
      flank((step+4)%8,(step+2)%8);
      mirror(() => flank(step,(step+4)%8));
      return;
    }
    if (a.effect === "butterflies") {
      function butterfly(x,y,color,phase) {
        const folded = (step+phase)%4 === 3;
        stamp(x,y,folded ? [
          ".C...C.",".WCDCW.","..CDC..","..VDV..",".C...C."
        ] : [
          "CC...CC","CWCDCWC","VCCDCCV",".VCDCV.",".CC.CC."
        ],{...palette,D:ink,C:color});
      }
      butterfly(1,3+sway,palette.P,2);
      butterfly(crop ? 12 : 32,1-sway,palette.B,0);
      butterfly(crop ? 7 : 1,(crop ? 10 : 30)-sway,gold,1);
      if (!crop) butterfly(32,29+sway,palette.L,3);
      return;
    }
    if (a.effect === "meteors") {
      function meteor(x,y,phase,color) {
        const age = (step+phase)%8;
        x -= Math.floor(age/2);
        y += age;
        for (let i=1; i<=5; i++) {
          dot(x+i,y-i,color);
          dot(x+i,y-i+1,i < 3 ? white : palette.V);
        }
        stamp(x-2,y-2,["..C..","..W..","CWWWC","..W..","..C.."],{W:white,C:color});
      }
      meteor(5,5,1,palette.B);
      meteor(crop ? 13 : 35,4,5,gold);
      if (!crop) {
        meteor(5,25,5,palette.P);
        meteor(35,25,2,palette.B);
      }
      return;
    }
    if (a.effect === "eclipse") {
      // Parallel scan lines keep the sun's rim a single pixel wide. The
      // prominences move around the edge while the moon stays in place.
      const corona = ["#fff4ac","#ffad32","#ff5926","#f4345166"];
      for (let y=0; y<HEIGHT; y++) {
        const dy = y-17.5;
        const radius = Math.round(Math.sqrt(Math.max(0,15**2 - dy*dy)));
        box(20-radius,y,radius*2,1,"#21153c");
        for (let x=Math.max(0,radius-4); x<20; x++) {
          const dx = x+.5;
          const gap = Math.abs(Math.sqrt(dx*dx + dy*dy) - 15);
          if (gap > 3.5) continue;
          const color = corona[Math.round(gap)];
          dot(20+x,y,color);
          dot(19-x,y,color);
        }
      }
      for (let i=0; i<8; i++) {
        const angle = Math.PI*(i/4 + step/32);
        const x = 18+Math.round(16*Math.cos(angle));
        const y = 16+Math.round(16*Math.sin(angle));
        stamp(x,y,[".O.","OGO",".O."],{G:gold,O:corona[2]});
      }
      stamp(6+sway,5-sway,["..G..","..W..","GWWWG","..W..","..G.."],palette);
      stamp(29-sway,26+sway,["..G..","..W..","GWWWG","..W..","..G.."],palette);
      return;
    }
    if (a.effect === "aurora") {
      const wave = [0,1,2,1,0,-1,-2,-1];
      const curtain = ["#acfff2","#33f5ba","#2ae0dd","#45b2fc","#797dfa","#9867f3","#aa73e8a0","#ba87e960"];
      function glow(phase) {
        const age = (step+phase)%8;
        for (let x=0; x<(crop ? sprite.width : 12); x++) {
          const edge = (a.decoration ? 6 : 11) + wave[(Math.floor(x/2)+age)%8];
          const height = 5 + wave[(x+age)%8];
          for (let y=0; y<=height && y<=edge; y++) dot(x,edge-y,curtain[y]);
        }
        if (crop) {
          stamp(3,0,["..B..","..W..","BWWWB","..W..","..B.."],palette);
          stamp(16,1,[".B.","BWB",".B."],palette);
          stamp(11,13,[".B.","BWB",".B."],palette);
          return;
        }
        for (let x=0; x<9; x++) {
          const foot = 31 + wave[(Math.floor(x/2)+age+2)%8];
          dot(x,foot,curtain[2]);
          dot(x,foot-1,curtain[4]);
          if (x%2) dot(x,foot-2,curtain[6]);
        }
        stamp(3+wave[age],0,["..B..","..W..","BWWWB","..W..","..B.."],palette);
        stamp(1+age,32,[".B.","BWB",".B."],palette);
      }
      glow(0);
      if (!crop) mirror(() => glow(3));
      return;
    }
    if (a.effect === "fireworks") {
      // Stagger two bursts. Leave the badge and the center of the face clear.
      function burst(x, y, color, phase) {
        const age = (step + phase) % 8;
        const r = [3,4,4,4,1,1,2,2][age];
        for (const sign of [-1,1]) {
          dot(x+sign*r,y,color);
          dot(x,y+sign*r,color);
          if (r > 1) {
            dot(x+sign*(r-1),y-r+1,gold);
            dot(x+sign*(r-1),y+r-1,gold);
          }
        }
        if (age !== 3) dot(x,y,white);
        if (age === 0 || age === 1) {
          box(x-1,y,3,1,white);
          box(x,y-1,1,3,white);
        }
      }
      if (a.decoration !== "admin") burst(4,4,"#ff829d",0);
      burst(35,4,"#64f5ff",a.decoration === "admin" ? 0 : 2);
      pair(() => stamp(1,30+sway,["..P..","B.G..",".G.G.","..G.B","..P.."],palette));
      return;
    }
    const shapes = {
      stars:["..G..","..G..","GGWGG","..G..","..G.."],
      hearts:[".P.P.","PWPPP","PPPPP",".PPP.","..P.."],
      bubbles:[".BBB.","BW..B","B...B","B..BB",".BBB."],
      music:[".VVVV",".V..V",".V.VV","VV.VV","VV..."],
      lightning:["..GG.",".GG..","GGGGG","..GG.",".GG.."],
      snow:["W.B.W",".WBW.","BBWBB",".WBW.","W.B.W"],
      leaves:["..LLL",".LLGL","LLGLL","LGLL.","LL..."]
    };
    if (!a.effect) return;
    if (a.decoration) {
      // Keep the selected effect visible above wing tips and away from the badge.
      if (a.decoration !== "admin") stamp(0,0,shapes[a.effect],palette);
      stamp(35,0,shapes[a.effect],palette);
      pair(() => stamp(0,30,shapes[a.effect],palette));
      return;
    }
    stamp(2,4,shapes[a.effect],palette);
    stamp(33,2,shapes[a.effect],palette);
    pair(() => {
      const color = a.effect === "hearts" ? cheek : spark;
      box(6,1,1,3,color);
      box(5,2,3,1,color);
      box(3,31,1,3,color);
      box(2,32,3,1,color);
    });
  }

  effects();
  if (crop) {
    headwear();
    glasses();
    neckwear();
    prop(a.left);
    return sprite;
  }
  if (a.decoration) decoration();
  if (spirit) spiritCat();
  else {
    body();
    face();
  }
  // Layer the half mask's steel brow under hats, keeping the optic visible.
  if (mask) stamp(20,10,[
    ".######.....", "#WWSSSB##...", "#SBB#DSWB#..", "#BDSWWSSBD#.", "#SBBDDD#AD#."
  ],mask);
  headwear();
  expression();
  markings();
  glasses();
  neckwear();
  prop(a.left);
  mirror(() => prop(a.right));
  paw(a.left);
  mirror(() => paw(a.right));
  return sprite;
}


// The faceplate, ears and chassis share a centerline. Mirror the left
// half on the same pixel grid as the regular cats, then add a jointed tail.
function drawRobot(seat) {
  const sprite = document.createElement("canvas");
  sprite.width = WIDTH;
  sprite.height = HEIGHT;
  const ctx = sprite.getContext("2d");
  const [,signal,shade,glow] = colors[seats[seat]];
  const palette = {
    "#":ink, W:"#ffffff", F:"#e0ebff", S:"#99aed1", B:"#506386",
    V:"#101733", T:"#283b62", P:cheek, A:signal, D:shade, L:glow
  };
  const shell = [
    "..................##", ".................#LL", "......##.........#WA",
    ".....#WW#........#DD", ".....#WSW#........##", ".....#WAAW#.......#S",
    ".....#WADAW#...#####", ".....#WADDAW###WWWWW", ".....#WAASWWWWWWFFFF",
    ".....#WSWFFFFFSSSAAA", ".....#WWFFSSSSSSSSSS", "....#WFSS###########",
    "....#WFS#VVVVVVVVVVV", "..###FS#VVVTTTTTTTTT", ".#WSSFS#VVVVVVVVVVVV",
    ".#WAAFS#VVVVVLAAVVVV", ".#WADFS#VVVVVLAAVVVV", ".#WADFS#VVVVVAAAVVVV",
    ".#SBBFS#VVVVVAAAVVVV", "..###FS#VPPPVVVVVVVL", "....#SFS#VVVVVVVLVLV",
    "....#SFFS#VVVVVVVLVV", ".....#SFFS##########", "......#SFFFFFFFFFFFF",
    ".......##SSSBBBSSSSS", ".........######BBB##", "........#WWWS#AAAAAA",
    ".......#WFSSB#WWWWWW", ".......#FSS#B#FS#VVV", ".......#WAA#B#FS#VAA",
    "........#DD#B#FS#VVV", ".........###B#FSSSSS", "..........#WWWF#BB##",
    ".........#WFFFFS##..", ".........#SAAASS#...", "..........######....",
  ];
  const tail = [
    ".####.", "#WLLA#", "#WAAA#", ".#DD#.", "..#S#.",
    "..#B#.", "##SS#.", "BB##..", "##...."
  ];
  function paint(rows, x, y, mirror) {
    rows.forEach((row, j) => {
      for (let i = 0; i < row.length; i++) {
        if (row[i] === ".") continue;
        ctx.fillStyle = palette[row[i]];
        ctx.fillRect(x+i, y+j, 1, 1);
        if (mirror) ctx.fillRect(WIDTH-1-i, y+j, 1, 1);
      }
    });
  }
  paint(tail, 31, 23, false);
  paint(shell, 0, 0, true);
  return sprite;
}

// A move replaces the scoreboard nodes. Start each new canvas at the same
// point in its seat's idle cycle so a click never resets the motion.
function idle(cat, seat) {
  const offset = {p1:0,p2:660,p3:1320,p4:1980};
  cat.classList.add("live");
  cat.style.animationDelay = -(performance.now() + (offset[seat] || 0)) + "ms";
  return cat;
}

// Only the server's seat type selects this sprite. It isn't a cosmetic
// and can't be chosen by the wardrobe, sticker exporter or gift catalog.
export function playerAvatar(player) {
  if (!player.bot) return liveAvatar(player.avatar, player.id);
  const cat = copySprite(raster("bot/"+player.id, () => drawRobot(player.id)), "full");
  cat.dataset.character = "robot-cat";
  return idle(cat,player.id);
}

// Only equipped cats and the large fitting preview move. Keep thumbnails
// and sticker exports on frame zero. One clock survives scoreboard redraws.
const reduced = matchMedia("(prefers-reduced-motion: reduce)");
const frameMs = 220;
const currentStep = () => reduced.matches ? 0 : Math.floor(performance.now()/frameMs) % 8;
const visible = new Set();
const motion = new IntersectionObserver(entries => {
  for (const {target,isIntersecting} of entries) {
    if (isIntersecting && target.isConnected) visible.add(target);
    else visible.delete(target);
    if (!target.isConnected) motion.unobserve(target);
  }
  updateMotion();
});
let timer;
function updateMotion() {
  if (reduced.matches || document.hidden || !visible.size) {
    clearInterval(timer);
    timer = null;
  } else if (!timer) {
    timer = setInterval(updateMotion, frameMs);
  }
  if (document.hidden) return;
  const step = currentStep();
  for (const cat of visible) {
    const a = normalize(cat.dataset), seat = cat.dataset.motion;
    const ctx = cat.getContext("2d");
    ctx.clearRect(0,0,WIDTH,HEIGHT);
    ctx.drawImage(catSprite(a,seat,step),0,0);
  }
}
reduced.addEventListener("change",updateMotion);
document.addEventListener("visibilitychange",updateMotion);

const movingProps = ["hourglass","phoenix","detector","balloon","ramen","saber","wyvern"];
const movingItems = Object.entries({
  fur:["ghost","superghost","opal"], mark:["constellation"], mood:["coin"],
  head:["comeback","sprout","laurel","orbit","dragon"],
  glasses:["scope","dollar","laser","neon"], neck:["medal","prism","compass"],
  effect:["fireworks","aurora","butterflies","meteors","eclipse","battlefield","cosmos"],
  left:movingProps, right:movingProps
});

export function liveAvatar(choice,seat = "p1") {
  const a = normalize(choice);
  const moving = movingItems.some(([slot,values]) => values.includes(a[slot])) ||
    (a.decoration === "early" && !a.effect);
  const cat = copySprite(catSprite(a,seat,moving ? currentStep() : 0),"full");
  Object.assign(cat.dataset,a);
  if (moving) {
    cat.dataset.motion = seat;
    motion.observe(cat);
  }
  return idle(cat,seat);
}

export function avatar(choice, seat = "p1", view = "full") {
  const a = normalize(choice);
  if (view !== "full") {
    a.left = a.right = a.effect = a.decoration = "";
    if (view !== "neck") a.neck = "";
  }
  const cat = copySprite(catSprite(a,seat,0), view);
  Object.assign(cat.dataset, a);
  return cat;
}

// The scoreboard re-renders on incoming moves. Cache only a bounded number
// of source rasters. Returned canvases remain independent DOM nodes.
function catSprite(a,seat,step) {
  const key = [seat,step,...Object.values(a)].join("/");
  return raster(key, () => draw(a,seat,step));
}

function raster(key, paint) {
  if (!cache.has(key)) {
    if (cache.size >= 96) cache.delete(cache.keys().next().value);
    cache.set(key, paint());
  }
  return cache.get(key);
}

function copySprite(sprite, view) {
  const cat = document.createElement("canvas");
  cat.className = "avatar";
  cat.setAttribute("aria-hidden","true");
  const [x,y,w,h] = view === "face" ? [7,5,26,20] : view === "head" ? [5,0,30,25] :
    view === "neck" ? [7,16,26,19] : [0,0,WIDTH,HEIGHT];
  cat.width = w;
  cat.height = h;
  const ctx = cat.getContext("2d");
  ctx.drawImage(sprite, x,y,w,h, 0,0,w,h);
  if (view === "face" || view === "head") {
    // The shoulders and tail start on the same row as the chin.
    ctx.clearRect(0,h-1,14-x,1);
    ctx.clearRect(26-x,h-1,w,1);
  }
  return cat;
}

export function downloadCat(choice, seat) {
  const cat = avatar(choice, seat);
  const canvas = document.createElement("canvas");
  canvas.width = canvas.height = 960;
  const ctx = canvas.getContext("2d");
  ctx.imageSmoothingEnabled = false;
  ctx.drawImage(cat, 0,48,960,864);
  canvas.toBlob(blob => {
    if (!blob) return;
    const link = document.createElement("a");
    link.download = "mms-cat.png";
    link.href = URL.createObjectURL(blob);
    link.click();
    setTimeout(() => URL.revokeObjectURL(link.href), 30000);
  });
}
