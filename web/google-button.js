// Each challenge has a fresh document so Google Identity Services is
// initialized exactly once per nonce, even when switching account dialogs.
const notify = data => parent.postMessage(data, location.origin);
function start(event) {
  if (event.origin !== location.origin || event.source !== parent || parent === window || event.data?.type !== "setup") return;
  window.removeEventListener("message", start);
  const {clientId, nonce, intent, language} = event.data;
  document.documentElement.lang = language;
  const script = document.createElement("script");
  script.src = "https://accounts.google.com/gsi/client?hl=" + encodeURIComponent(language);
  script.onerror = () => notify({type:"failed"});
  script.onload = () => {
    try {
      const google = window.google.accounts.id;
      google.initialize({
        client_id:clientId, nonce, auto_select:false, button_auto_select:false,
        callback:({credential}) => notify({type:"credential", credential})
      });
      const button = document.getElementById("button");
      let lastWidth, ready = false;
      function render() {
        const width = Math.floor(button.clientWidth);
        if (!width) return;
        if (width !== lastWidth) {
          lastWidth = width;
          button.replaceChildren();
          google.renderButton(button, {
            type:"standard", size:"large", theme:"outline", locale:language, width,
            text:intent === "login" ? "signin_with" : intent === "signup" ? "signup_with" : "continue_with"
          });
        }
        // A loaded script can still leave an empty button when blocked.
        if (!ready && button.childElementCount && button.clientHeight > 0 && button.clientHeight <= innerHeight) {
          ready = true;
          notify({type:"ready"});
        }
      }
      render();
      new ResizeObserver(render).observe(button);
    } catch { notify({type:"failed"}); }
  };
  document.head.append(script);
}
window.addEventListener("message",start);
