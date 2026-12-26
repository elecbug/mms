import {t} from "./i18n.js";
import {$, api} from "./ui.js";

// The check is optional. Delivery always resolves the recipient again.
export function recipientCheck(prefix) {
  const input = $(prefix+"-name"), button = $(prefix+"-check"), status = $(prefix+"-lookup");
  let revision = 0;
  function reset() {
    revision++;
    delete status.dataset.state;
    status.textContent = "";
    button.disabled = input.disabled || !input.value.trim();
  }
  function report(state, text) {
    status.dataset.state = state;
    status.textContent = text;
  }
  input.addEventListener("input",reset);
  input.closest("dialog").addEventListener("close",reset);
  button.onclick = async () => {
    const name = input.value.trim();
    if (!name || button.disabled || input.disabled) return;
    const request = ++revision;
    button.disabled = true;
    report("checking",t("회원 확인 중…"));
    try {
      await api("auth/recipient",{name});
      if (request === revision) report("found",t("등록된 회원이에요."));
    } catch (err) {
      if (request === revision) report("error",err.message);
    } finally {
      if (request === revision) button.disabled = false;
    }
  };
  return reset;
}
