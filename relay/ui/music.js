const audio = document.querySelector("audio");
const title = document.getElementById("track");
let revision;

async function refresh() {
  try {
    const response = await fetch("state", {cache: "no-store"});
    if (!response.ok) return;
    const state = await response.json();
    title.textContent = state.title || "Choose a file in Audi Display Manager.";
    if (revision === state.revision) return;
    revision = state.revision;
    audio.hidden = !revision;
    if (revision) {
      audio.src = "audio?id=" + encodeURIComponent(revision);
    } else {
      audio.removeAttribute("src");
      audio.load();
    }
  } catch {
    title.textContent = "Audi Display Manager disconnected.";
  }
}
audio.addEventListener("error", () => { title.textContent = "This audio file could not be played."; });
void refresh();
setInterval(refresh, 1000);
