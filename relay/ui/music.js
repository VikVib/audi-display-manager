const audio = document.querySelector("audio");
const heading = document.getElementById("track");
const artwork = document.getElementById("cover");
const list = document.getElementById("tracks");
let selected = "";
let previous = "";
let fromDash = false;

function select(track, play = false) {
  const id = track?.id || "";
  const title = track?.title || "No track selected";
  heading.textContent = title;
  artwork.hidden = !track?.cover;
  if (track?.cover) artwork.src = "cover?id=" + encodeURIComponent(id) + "&v=" + encodeURIComponent(track.cover);
  if (id !== selected) {
    selected = id;
    audio.hidden = !id;
    if (id) audio.src = "audio?id=" + encodeURIComponent(id);
    else {
      audio.removeAttribute("src");
      audio.load();
    }
  }
  if (play && id) void audio.play().catch(() => {});
}

async function refresh() {
  try {
    const response = await fetch("state", {cache: "no-store"});
    if (!response.ok) return;
    const library = await response.json();
    const signature = JSON.stringify(library);
    if (signature === previous) return;
    previous = signature;
    const track = library.tracks.find(item => item.id === (fromDash ? selected : library.selected))
      || library.tracks.find(item => item.id === library.selected)
      || library.tracks[0];
    select(track);
    list.replaceChildren();
    for (const item of library.tracks) {
      const row = document.createElement("li");
      const button = document.createElement("button");
      button.className = "secondary";
      button.textContent = item.title;
      button.onclick = () => {
        fromDash = true;
        select(item, true);
      };
      row.append(button);
      list.append(row);
    }
  } catch {
    heading.textContent = "Audi Display Manager disconnected.";
  }
}

audio.addEventListener("error", () => { heading.textContent = "This audio file could not be played."; });
void refresh();
setInterval(refresh, 750);
