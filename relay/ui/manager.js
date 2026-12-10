const get = id => document.getElementById(id);
const input = get("audio");
const feedback = get("feedback");
const confirmation = get("confirm");
let closing = false;
let confirmAction = "exit";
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
    get("track").textContent = status.track || "No file selected";
    get("clear").disabled = !status.track;
    get("uninstall").hidden = !status.removable;
  } catch {
    get("connection").textContent = "Manager disconnected";
  }
}

get("add").onclick = () => input.click();
input.onchange = async () => {
  const file = input.files[0];
  if (!file) return;
  if (file.size > 80 * 1024 * 1024) {
    feedback.textContent = "Choose a file smaller than 80 MB.";
    input.value = "";
    return;
  }
  get("add").disabled = true;
  feedback.textContent = "Preparing " + file.name + "…";
  try {
    await send("music", file, {"X-Audi-Track": encodeURIComponent(file.name)});
    feedback.textContent = "Open Display Manager in the car to play.";
    await refresh();
  } catch (error) {
    feedback.textContent = error.message;
  } finally {
    input.value = "";
    get("add").disabled = false;
  }
};

get("clear").onclick = async () => {
  try {
    await send("clear");
    feedback.textContent = "";
    await refresh();
  } catch (error) {
    feedback.textContent = error.message;
  }
};
function confirm(action) {
  confirmAction = action;
  const uninstall = action === "uninstall";
  get("confirm-title").textContent = uninstall ? "Uninstall Audi Display Manager?" : "Clear this session?";
  get("confirm-description").textContent = uninstall
    ? "This removes the manager executable and clears this session. Remove any Steam launch option you added before starting the game again."
    : "The manager will stop and remove the temporary music file and browser session.";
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
