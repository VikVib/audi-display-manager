(() => {
  if (window !== window.top) return;
  document.addEventListener("DOMContentLoaded", () => {
    document.documentElement.style.zoom = "0.8";
  }, {once:true});

  const textBox = field => Boolean(field instanceof HTMLElement &&
    (field.isContentEditable || field.matches("textarea,[role=textbox],input:not([type]),input[type=text],input[type=search],input[type=url],input[type=email],input[type=tel],input[type=number]")) &&
    !field.readOnly && !field.disabled);
  window.audie5Editable = textBox;
  const reportFocus = () => window.audie5TextFocus(textBox(document.activeElement) ? "1" : "0");
  document.addEventListener("focusin", reportFocus, true);
  document.addEventListener("focusout", () => queueMicrotask(reportFocus), true);
  document.addEventListener("click", () => queueMicrotask(reportFocus), true);

  if (location.hostname !== "www.youtube.com") return;
  const fullscreenStyle = document.createElement("style");
  fullscreenStyle.textContent = `
    html.audi-youtube-fullscreen { zoom: 1 !important; overflow: hidden !important; background: #000 !important; }
    #movie_player.audi-video-fullscreen { position: fixed !important; inset: 0 !important; z-index: 2147483647 !important;
      margin: 0 !important; width: 100vw !important; height: 100vh !important; max-width: none !important; background: #000; }
    .audi-video-fullscreen video { object-fit: contain !important; width: 100% !important; height: 100% !important;
      left: 0 !important; top: 0 !important; }
    .audi-video-fullscreen .ytp-chrome-bottom { width: calc(100% - 24px) !important; }
  `;
  document.addEventListener("DOMContentLoaded", () => document.head.append(fullscreenStyle), {once:true});
  let expanded;
  function leaveFullscreen() {
    if (!expanded) return;
    expanded.classList.remove("audi-video-fullscreen");
    document.documentElement.classList.remove("audi-youtube-fullscreen");
    expanded = null;
    window.dispatchEvent(new Event("resize"));
  }
  function toggleFullscreen(player) {
    if (!player?.querySelector("video")) return false;
    if (expanded) {
      leaveFullscreen();
      return true;
    }
    expanded = player;
    expanded.classList.add("audi-video-fullscreen");
    document.documentElement.classList.add("audi-youtube-fullscreen");
    window.dispatchEvent(new Event("resize"));
    return true;
  }
  window.addEventListener("click", event => {
    const control = event.target.closest?.(".ytp-fullscreen-button");
    if (control && toggleFullscreen(control.closest("#movie_player"))) {
      event.preventDefault();
      event.stopImmediatePropagation();
    }
  }, true);
  window.addEventListener("keydown", event => {
    if (event.key === "Escape" && expanded) leaveFullscreen();
    else if (event.key.toLowerCase() !== "f" || event.repeat || textBox(document.activeElement) ||
      !toggleFullscreen(document.querySelector("#movie_player"))) return;
    event.preventDefault();
    event.stopImmediatePropagation();
  }, true);
  document.addEventListener("yt-navigate-start", leaveFullscreen);
})();
