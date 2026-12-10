const get = id => document.getElementById(id);
const input = get("audio");
const feedback = get("feedback");
const confirmation = get("confirm");
let closing = false;
let confirmAction = "exit";
let library = {tracks: [], selected: ""};
let selectedTrack = "";
let renderedLibrary = "";

function renderLibrary(snapshot) {
  library = snapshot;
  const signature = JSON.stringify(snapshot);
  if (signature === renderedLibrary) return;
  renderedLibrary = signature;
  const previous = selectedTrack;
  selectedTrack = snapshot.tracks.some(track => track.id === previous) ? previous : snapshot.selected;
  get("library-info").textContent = snapshot.tracks.length + " tracks" + (snapshot.mod ? " · " + snapshot.mod : "");
  const rows = get("library-tracks");
  rows.replaceChildren();
  for (const track of snapshot.tracks) {
    const row = document.createElement("li");
    const button = document.createElement("button");
    button.className = "secondary";
    button.setAttribute("aria-pressed", String(track.id === selectedTrack));
    if (track.cover) {
      const cover = document.createElement("img");
      cover.src = "api/cover?id=" + encodeURIComponent(track.id) + "&v=" + encodeURIComponent(track.cover);
      cover.alt = "";
      button.append(cover);
    }
    button.append(track.title + (track.stock ? " · Audi E5" : ""));
    button.onclick = async () => {
      selectedTrack = track.id;
      renderedLibrary = "";
      renderLibrary(library);
      try { await send("select?id=" + encodeURIComponent(track.id)); } catch (error) { feedback.textContent = error.message; }
    };
    row.append(button);
    rows.append(row);
  }
  const track = snapshot.tracks.find(item => item.id === selectedTrack);
  get("track-editor").hidden = !track;
  if (track && (previous !== selectedTrack || document.activeElement !== get("track-title"))) {
    get("track-title").value = track.title;
  }
}
const tabs = document.querySelectorAll("[data-page]");

for (const tab of tabs) {
  tab.onclick = () => {
    for (const candidate of tabs) {
      const selected = candidate === tab;
      candidate.setAttribute("aria-pressed", String(selected));
      get("page-" + candidate.dataset.page).hidden = !selected;
    }
  };
}

async function send(route, body, extraHeaders) {
  const response = await fetch("api/" + route, {
    method: "POST",
    headers: {"X-Audi-Manager": "1", ...extraHeaders},
    body
  });
  if (!response.ok) throw new Error((await response.text()).trim());
}

async function refresh() {
  if (closing) return;
  try {
    const response = await fetch("api/status", {cache: "no-store"});
    if (!response.ok) throw new Error("Manager disconnected.");
    const status = await response.json();
    get("connection").textContent = Object.values(status.active).some(Boolean)
      ? "Audi E5 connected" : "Open a media app in the Audi E5";
    for (const light of document.querySelectorAll("[data-site]")) {
      light.classList.toggle("active", !!status.active[light.dataset.site]);
    }
    renderLibrary(status.library);
    get("uninstall").hidden = !status.removable;
  } catch {
    get("connection").textContent = "Manager disconnected";
  }
}

get("add").onclick = () => input.click();
get("add-folder").onclick = () => get("audio-folder").click();

async function importFiles(picker) {
  const files = Array.from(picker.files).filter(file => /\.(mp3|wav|ogg|flac|m4a|opus|aac)$/i.test(file.name));
  if (!files.length) return;
  const progress = get("import-progress");
  progress.hidden = false;
  progress.max = files.length;
  progress.value = 0;
  get("add").disabled = get("add-folder").disabled = true;
  let added = 0;
  for (const file of files) {
    feedback.textContent = "Adding " + file.name + "…";
    try {
      await send("music", file, {"X-Audi-Track": encodeURIComponent(file.name)});
      added++;
    } catch { }
    progress.value++;
  }
  feedback.textContent = "Added " + added + " of " + files.length + " tracks";
  progress.hidden = true;
  get("add").disabled = get("add-folder").disabled = false;
  picker.value = "";
  await refresh();
}

input.onchange = () => importFiles(input);
get("audio-folder").onchange = event => importFiles(event.target);
get("rescan").onclick = () => updateLibrary("rescan");

async function updateLibrary(route, body) {
  try {
    await send(route, body);
    renderedLibrary = "";
    await refresh();
  } catch (error) {
    feedback.textContent = error.message;
  }
}

get("save-title").onclick = () => updateLibrary("title?id=" + encodeURIComponent(selectedTrack), get("track-title").value);
get("set-cover").onclick = () => get("cover-file").click();
get("cover-file").onchange = async event => {
  const picker = event.target;
  const file = picker.files[0];
  if (file) await updateLibrary("cover?id=" + encodeURIComponent(selectedTrack), file);
  picker.value = "";
};
get("remove-track").onclick = () => {
  const track = library.tracks.find(item => item.id === selectedTrack);
  if (track && window.confirm("Remove " + track.title + " from the display library?")) {
    void updateLibrary("remove?id=" + encodeURIComponent(track.id));
  }
};
function confirm(action) {
  confirmAction = action;
  const uninstall = action === "uninstall";
  get("confirm-title").textContent = uninstall ? "Uninstall Audi Display Manager?" : "Clear this session?";
  get("confirm-description").textContent = uninstall
    ? "This removes the manager executable and clears this session. Remove any Steam launch option you added before starting the game again."
    : "The manager will stop and close the browser session.";
  get("confirm-stop").textContent = uninstall ? "Uninstall" : "Clear and exit";
  confirmation.showModal();
}
get("stop").onclick = () => confirm("exit");
get("uninstall").onclick = () => confirm("uninstall");
get("cancel").onclick = () => confirmation.close();
get("confirm-stop").onclick = async () => {
  try {
    await send(confirmAction);
    closing = true;
    confirmation.close();
    get("connection").textContent = "Manager stopped";
    for (const button of document.querySelectorAll("main button")) button.disabled = true;
    feedback.textContent = "You can close this window.";
  } catch (error) {
    confirmation.close();
    feedback.textContent = error.message;
  }
};
void refresh();
setInterval(refresh, 1200);
