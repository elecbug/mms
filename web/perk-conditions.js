import {owns} from "./cat-catalog.js";
import {language, t} from "./i18n.js";

// Secret conditions arrive with the owner's profile, including for gifts.
// An administrator's permission to try on an item doesn't reveal its secret.
export function perkCondition({id,part,threshold}, profile) {
  if (!threshold) {
    return owns(profile,id) ? profile.perkConditions?.[id]?.[language] || "???" : "???";
  }
  const n = threshold.toLocaleString(language);
  let text;
  if (id === "quick10") text = t("사람끼리 빠른 대전 {n}연승",{n});
  else if (part === "decoration") text = t("사람끼리 대전 누적 {n}점",{n});
  else text = t("사람끼리 빠른 대전 누적 {n}승",{n});
  return profile ? text : t("로그인 후 · {condition}",{condition:text});
}
