const paths = {
  connection:"M4 19v-3m5 3v-6m5 6V9m5 10V5",
  settings:"M6 7h12v10H6zM9 4v3m6-3v3m-6 10v3m6-3v3",
  grid:"M4 4h6v6H4zm10 0h6v6h-6zM4 14h6v6H4zm10 0h6v6h-6z",
  sliders:"M4 6h16M4 12h16M4 18h16M8 4v4m8 2v4m-5 2v4",
  camera:"M3 7h5l2-3h4l2 3h5v12H3zM16 13a4 4 0 1 0-8 0 4 4 0 0 0 8 0z",
  vehicle:"M4 17h16v-5l-3-6H7l-3 6zm0-5h16M6 17v2m12-2v2M7 14h.1m10 0h.1",
  lamp:"M12 6c8 0 8 12 0 12H9V6zm-5 2H3m4 4H3m4 4H3",
  warning:"M12 3l10 17H2zm0 6v5m0 3h.1",
  play:"M8 5l12 7-12 7z",
  pause:"M8 5v14m8-14v14",
  previous:"M6 6v12M19 6l-11 6 11 6z",
  next:"M18 6v12M5 6l11 6-11 6z",
  home:"M3 10l9-7 9 7 M5 9v11h14V9 M10 20v-6h4v6",
  search:"M15 15l6 6M17 10a7 7 0 1 1-14 0 7 7 0 1 1 14 0z",
  pin:"M12 22s7-7 7-12a7 7 0 1 0-14 0c0 5 7 12 7 12z M12 8v4",
  layers:"M3 8l9-5 9 5-9 5z M3 12l9 5 9-5M3 16l9 5 9-5"
};
const all = selector => [...document.querySelectorAll(selector)];
const get = id => document.getElementById(id);
function icon(element, name) {
  element.innerHTML = '<svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="' + paths[name] + '"/></svg>';
}
all("[data-icon]").forEach(element => icon(element, element.dataset.icon));
const screen = get("display");
const audio = get("audio");
const pages = ["home","apps","map","media","browser","youtube","bilibili","music","tunein"];
const viewerApps = {browser:"Browser",youtube:"YouTube",bilibili:"Bilibili",music:"Display Manager"};
const offlineApps = {...viewerApps,tunein:"TuneIn"};
const mediaRelay=createMediaRelay(call=>vehicleLua("controller.getControllerSafe('audie5Cockpit')."+call));
const swipePages = ["home","apps","media"];
const stage = document.querySelector(".menu-stage");
const boot = get("boot");
const parking = get("parking");
const presets = ["87.9","98.5","107.7"];
let ignition, parkingStarted, parkingSelected;
let steamProfileRequest=0, steamProfileRequested=false;
let tunerSource = "radio", favoriteList = false;
const birdFrame = get("bird-frame");
const detailFrame = get("detail-frame");
const guideCanvas = get("parking-guides");
const reverseGuide = get("reverse-guides");
const parkFeedback = get("park-feedback");
const screenPointer = get("cockpit-pointer");
let reverseGuideKey;
let sensorRanges = {}, guideKey;
boot.addEventListener("animationend", event => {
  if (event.target === boot) boot.hidden = true;
});
const tracks = [
  ["Glass Highway", "E5 Sound Library", "1"],
  ["After the Rain", "E5 Sound Library", "2"],
  ["City at Dawn", "E5 Sound Library", "3"]
];
const mapWindows = all(".map-card canvas");
const mapProjection=new WeakMap();
const index = new Map();
const navigationMap = createNavigationMap(
  (place,assist,request) => vehicleLua("controller.getControllerSafe('audie5Cockpit').setDestination("+
    place.x.toFixed(3)+","+place.y.toFixed(3)+","+Boolean(assist)+","+request+","+(Number.isFinite(place.z)?place.z.toFixed(3):"nil")+")"),
  () => vehicleLua("controller.getControllerSafe('audie5Cockpit').setDestination(nil,nil)")
);
const tileSize = 180;
let roadsReady = false;
let previousMapNodes;
let drive = {on:true,x:0,y:0,fx:0,fy:-1,speed:0,dark:false};
let controls = {page:"home",quick:false,appsOpen:false,theme:"auto",brightness:3,volume:2,track:1,playing:false,ambientOpen:false,ambientPreset:3};
let mapFrame = 0, mapWake = 0, lastMapDraw = -Infinity, mapVersion = 0;
let pageSlide, mapPausedUntil = 0;

function resizeDisplay() {
  screen.style.transform = "scale(" + (innerWidth / 1728) + "," + (innerHeight / 326) + ")";
}
addEventListener("resize", resizeDisplay);
resizeDisplay();

function setMap(payload) {
  const nodes = payload.nodes || {};
  // same node count can still be a different map
  let hash = 2166136261;
  for (const id in nodes) {
    const node = nodes[id];
    const key = id + ':' + (node.pos ? node.pos[0].toFixed(1) + ',' + node.pos[1].toFixed(1) : '')
      + ':' + (node.links ? Object.keys(node.links).length : 0) + ';';
    for (let i = 0; i < key.length; i++) {
      hash ^= key.charCodeAt(i);
      hash = Math.imul(hash, 16777619);
    }
  }
  const signature = hash >>> 0;
  if (signature === previousMapNodes && roadsReady) return;
  previousMapNodes = signature;
  index.clear();
  const edges=[];
  for (const id in nodes) {
    const from = nodes[id];
    if (!from.pos || !from.links) continue;
    for (const neighbor in from.links) {
      const to = nodes[neighbor];
      if (!to || !to.pos || (neighbor < id && to.links && to.links[id])) continue;
      const [x, y] = from.pos, [ex, ey] = to.pos;
      const radius = Math.max(from.radius || 2, to.radius || 2);
      const drivability = from.links[neighbor]?.drivability ?? 1;
      if (drivability<=0) continue;
      const edge = {x, y, ex, ey, width: Math.max(2, Math.min(radius, 11)), road: radius >= 3.5, drivability};
      edges.push(edge);
      for (let i = Math.floor(Math.min(x, ex) / tileSize); i <= Math.floor(Math.max(x, ex) / tileSize); i++) {
        for (let j = Math.floor(Math.min(y, ey) / tileSize); j <= Math.floor(Math.max(y, ey) / tileSize); j++) {
          const key = i + ":" + j;
          if (!index.has(key)) index.set(key, []);
          index.get(key).push(edge);
        }
      }
    }
  }
  roadsReady = index.size > 0;
  mapVersion++;
  navigationMap.setRoads(index,edges);
  scheduleMap();
}

function drawMap(canvas) {
  if (drive.parking?.active || controls.page==="map") return;
  const w = canvas.clientWidth, h = canvas.clientHeight;
  if (w === 0 || h === 0) return;
  const route = drive.navigation?.points;
  const key = [w,h,mapVersion,controls.theme,drive.dark,Math.round((drive.x||0)*2),
    Math.round((drive.y||0)*2),Math.round((drive.fx||0)*200),Math.round((drive.fy||0)*200),
    Math.round((drive.speed||0)/2),route?.length,route?.[0]?.join(","),route?.at(-1)?.join(",")].join("|");
  if (mapProjection.get(canvas)?.key === key) return;
  if (canvas.width !== w || canvas.height !== h) {
    canvas.width = w;
    canvas.height = h;
  }
  const ctx = canvas.getContext("2d");
  const isDark = controls.theme === "dark" || (controls.theme === "auto" && drive.dark);
  const palette = isDark
    ? {base:"#131c24", shadow:"#263442", road:"#435869", path:"#33434c", lines:"#607e91", marker:"#69d4ff", outer:"#122c3d"}
    : {base:"#e7edf1", shadow:"#c4d0dc", road:"#fafcfd", path:"#d8e1e7", lines:"#b2c8d8", marker:"#2178b5", outer:"#c5eafa"};
  ctx.fillStyle = palette.base;
  ctx.fillRect(0, 0, w, h);
  if (!roadsReady) {
    ctx.fillStyle = isDark ? "#bdcbd4" : "#425d70";
    ctx.textAlign = "center";
    ctx.font = "13px Segoe UI";
    ctx.fillText("Waiting for road data", w / 2, h * 0.34, w - 12);
  }
  const px = drive.x || 0, py = drive.y || 0;
  const zoom = 2.55 * Math.min(w,h) / 300 / (1 + Math.min(drive.speed || 0,180) / 170);
  const angle = -Math.atan2(drive.fx || 0, drive.fy || -1);
  const cx = w * 0.5, cy = h * 0.62;
  const range = Math.hypot(w, h) / zoom + tileSize;
  mapProjection.set(canvas,{key,w,h,cx,cy,px,py,zoom,angle});
  const visible = new Set();
  for (let i = Math.floor((px-range)/tileSize); i <= Math.floor((px+range)/tileSize); i++) {
    for (let j = Math.floor((py-range)/tileSize); j <= Math.floor((py+range)/tileSize); j++) {
      const edges = index.get(i + ":" + j);
      if (edges) edges.forEach(edge => visible.add(edge));
    }
  }
  ctx.save();
  ctx.translate(cx, cy);
  ctx.rotate(angle);
  ctx.scale(zoom, -zoom);
  ctx.translate(-px, -py);
  ctx.lineCap = "round";
  ctx.lineJoin = "round";
  for (const style of ["edge","street","trace"]) {
    const batches = new Map();
    for (const edge of visible) {
      if (style === "trace" && edge.width < 7) continue;
      const width = style === "trace" ? 0.47 : (edge.width * 1.2 + (style === "edge" ? 2.0 : 0));
      const color = style === "edge" ? palette.shadow : style === "trace" ? palette.lines : edge.road ? palette.road : palette.path;
      const batchKey = Math.round(width * 2) + color;
      let batch = batches.get(batchKey);
      if (!batch) {
        batch = {path:new Path2D(), width, color};
        batches.set(batchKey, batch);
      }
      batch.path.moveTo(edge.x, edge.y);
      batch.path.lineTo(edge.ex, edge.ey);
    }
    for (const batch of batches.values()) {
      ctx.lineWidth = batch.width;
      ctx.strokeStyle = batch.color;
      ctx.stroke(batch.path);
    }
  }
  if (route?.length) {
    ctx.beginPath();
    ctx.moveTo(px,py);
    route.forEach(([x,y])=>ctx.lineTo(x,y));
    ctx.lineWidth=5/zoom;
    ctx.strokeStyle=isDark?"#56c8ff":"#217cbd";
    ctx.stroke();
    const destination=drive.navigation.destination;
    if (destination) {
      ctx.beginPath();
      ctx.arc(destination[0],destination[1],7/zoom,0,Math.PI*2);
      ctx.fillStyle=isDark?"#a4defa":"#217cbd";
      ctx.fill();
    }
  }
  ctx.restore();
  ctx.save();
  ctx.translate(cx,cy);
  ctx.scale(.63,.63);
  ctx.translate(-cx,-cy);
  ctx.beginPath();
  ctx.arc(cx, cy, 22, 0, Math.PI * 2);
  ctx.fillStyle = palette.outer;
  ctx.fill();
  ctx.beginPath();
  ctx.arc(cx, cy, 16.5, 0, Math.PI * 2);
  ctx.fillStyle = isDark ? "#274451" : "#fbfeff";
  ctx.fill();
  ctx.beginPath();
  ctx.moveTo(cx, cy-11);ctx.lineTo(cx+8,cy+7);ctx.lineTo(cx,cy+3);ctx.lineTo(cx-8,cy+7);ctx.closePath();
  ctx.fillStyle = palette.marker;
  ctx.fill();
  ctx.restore();
  ctx.fillStyle = isDark ? "#bacbd8" : "#4a6880";
  ctx.font = "bold 10px Segoe UI";
  ctx.textAlign = "left";
  ctx.fillText("N", 9, 15);
}

function scheduleMap() {
  if (mapFrame || mapWake || touch?.moved || touch?.drawerSwipe) return;
  const now = performance.now();
  const wait = Math.max(mapPausedUntil,lastMapDraw+115)-now;
  if (wait > 0) {
    mapWake = setTimeout(() => { mapWake=0; scheduleMap(); },Math.ceil(wait));
    return;
  }
  mapFrame = requestAnimationFrame(now => {
    mapFrame = 0;
    if (touch?.moved || touch?.drawerSwipe || now < mapPausedUntil) return;
    lastMapDraw = now;
    mapWindows.forEach(drawMap);
  });
}
function update(data) {
  drive = data;
  if (!data.on && ignition===true) {
    steamProfileRequested=false;
    steamProfileRequest++;
    renderProfile("");
  }
  if (!data.on) screenPointer.hidden = true;
  if (!data.on || data.parking?.active) boot.hidden = true;
  else if (ignition !== true) boot.hidden = false;
  ignition = data.on;
  updateParking(data);
  screen.classList.toggle("off", !data.on);
  renderParkFeedback(data.on && data.parking?.maneuver);
  get("self-park").disabled = !data.ready || ((data.speed || 0) > 9 && parkFeedback.hidden);
  get("clock").textContent = data.clock || "--:--";
  get("drive-status").textContent = data.reverse ? "Reverse" : data.ready ? "Ready" : "Standby";
  get("charge-status").textContent = Number.isFinite(data.battery) ? Math.round(data.battery * 100) + "% battery" : "Drive system";
  navigationMap.update(data,controls.theme);
  if (controls.quick) highlightQuickTiles();
  syncPlayback();
  scheduleMap();
}
function updateParking(data) {
  const info = data.parking || {};
  const active = Boolean(data.on && info.active);
  parking.hidden = !active;
  screen.classList.toggle("parking-active", active);
  syncPanels();
  if (!active) {
    parkingStarted = parkingSelected = guideKey = reverseGuideKey = undefined;
    reverseGuide.hidden = true;
    sensorRanges = {};
    for (const frame of [birdFrame, detailFrame]) {
      frame.hidden = true;
      if (frame.hasAttribute("src")) frame.removeAttribute("src");
    }
    return;
  }
  if (parkingSelected !== info.selected || parkingStarted === undefined) {
    parkingSelected = info.selected;
    parkingStarted = performance.now();
    detailFrame.hidden = true;
    detailFrame.removeAttribute("src");
  }
  const renderTimedOut = performance.now() - parkingStarted > 2000;
  get("close-parking").disabled = data.reverse;
  get("bird-status").hidden = !birdFrame.hidden;
  get("bird-status").textContent = renderTimedOut ? "Overview unavailable" : "Loading overview";
  const damaged = Boolean(info.faults?.[info.selected]);
  if (damaged) detailFrame.hidden = true;
  const unavailable = damaged || renderTimedOut;
  get("camera-status").textContent = detailFrame.hidden ? (unavailable ? "Camera not available" : "Loading camera") : "";
  for (const side of ["front","rear","left","right"]) {
    parking.querySelector(".mask-" + side).hidden = birdFrame.hidden || !info.faults?.[side];
  }
  parking.querySelectorAll("[data-action^='cam_']").forEach(button => {
    const view = button.dataset.action.slice(4);
    button.hidden = Boolean(info.faults?.[view]);
    button.setAttribute("aria-pressed", String(view === info.selected));
  });
  drawParkingGuides();
  drawReverseGuide();
}
function renderParkFeedback(maneuver) {
  parkFeedback.hidden = !["searching","selected","active"].includes(maneuver?.status);
}
function drawReverseGuide() {
  const selected = drive.parking?.selected;
  reverseGuide.hidden = selected !== "rear" || detailFrame.hidden || !!drive.parking.faults?.rear;
  if (reverseGuide.hidden) {
    reverseGuideKey = undefined;
    return;
  }
  const steering = Math.round(Math.max(-1,Math.min(1,drive.steering || 0)) * 40);
  if (steering === reverseGuideKey) return;
  reverseGuideKey = steering;
  const ctx = reverseGuide.getContext("2d");
  const w = reverseGuide.width, h = reverseGuide.height;
  ctx.clearRect(0,0,w,h);
  const pitch = Math.atan(.25), focal = h / (2 * Math.tan(55 * Math.PI / 360));
  const sin = Math.sin(pitch), cos = Math.cos(pitch);
  const cameraHeight = .60;
  const curve = -Math.tan(steering / 40 * .50) / 2.95;
  function point(distance, side) {
    const turn = distance * curve;
    const bend = Math.abs(curve) > .0001 ? (1 - Math.cos(turn)) / curve : 0;
    const depth = Math.abs(curve) > .0001 ? Math.sin(turn) / curve : distance;
    const x = bend + side * Math.cos(turn);
    const z = depth - side * Math.sin(turn);
    const forward = cos * z + sin * cameraHeight;
    return [w / 2 + x * focal / forward, h / 2 - (sin * z - cos * cameraHeight) * focal / forward];
  }
  function stroke(side, start, end, color, width) {
    ctx.beginPath();
    for (let i = 0; i <= 20; i++) {
      const [x,y] = point(start + (end-start)*i/20,side);
      if (i === 0) ctx.moveTo(x,y); else ctx.lineTo(x,y);
    }
    ctx.strokeStyle = color;
    ctx.lineWidth = width;
    ctx.stroke();
  }
  ctx.lineCap = "round";
  ctx.shadowColor = "#091018a8";
  ctx.shadowBlur = 2;
  for (const side of [-1,1]) {
    stroke(side * .93, .99, 5.2, "#f5fbff", 2);
    stroke(side * .86, 1.06, 5.1, "#f5fbffbf", 1.15);
    stroke(side * .93, .99, 1.31, "#ff494e", 3);
  }
}
function drawParkingGuides() {
  const state = drive.parking;
  if (!state?.active) return;
  const gear = String(drive.gear || "").charAt(0).toUpperCase();
  const forward = /^[DMSBL]$/.test(gear);
  const reverse = gear === "R" || (!gear && drive.reverse);
  const side = reverse ? "rear" : forward ? "front" : "";
  const activeRanges = state.faults?.[side] ? [] : (sensorRanges[side] || []);
  const steer = Math.max(-1, Math.min(1, drive.steering || 0));
  const bend = Math.round(steer * 29) * (reverse ? -1 : 1);
  const key = JSON.stringify([side,bend,sensorRanges,state.faults,birdFrame.hidden]);
  if (guideKey === key) return;
  guideKey = key;
  const guide = guideCanvas.getContext("2d");
  guide.clearRect(0,0,240,326);
  const nearest = Math.min(250,...activeRanges);
  const origin = reverse ? 238 : 89;
  const end = reverse ? 326 : 0;
  const control = reverse ? 282 : 45;
  if (!birdFrame.hidden && side && !state.faults?.[side]) {
    guide.strokeStyle = "#f8fcff";
    guide.shadowColor = "#182126";
    guide.shadowBlur = 4;
    guide.lineWidth = 2.5;
    for (const x of [78,162]) {
      guide.beginPath();
      guide.moveTo(x,origin);
      guide.quadraticCurveTo(x,control,x+bend,end);
      guide.stroke();
    }
    guide.shadowBlur = 0;
    if (nearest < 250) {
      guide.strokeStyle = nearest < 45 ? "#ff6868" : nearest < 90 ? "#ffcb78" : "#7fe4d5";
      guide.lineWidth = 3;
      guide.beginPath();
      guide.ellipse(120,reverse ? 234 : 93,50,19,0,reverse ? .17 : Math.PI+.17, reverse ? Math.PI-.17 : 2*Math.PI-.17);
      guide.stroke();
      guide.font = "600 14px Segoe UI";
      guide.fillStyle = "#fff";
      guide.textAlign = "center";
      guide.fillText(nearest + " cm",120,reverse ? 313 : 19);
    }
  }

}
function parkingSensors(ranges) {
  if (!drive.parking?.active) return;
  sensorRanges = ranges || {};
  drawParkingGuides();
}
function parkingFrame(view, encoded, format) {
  const state = drive.parking;
  if (!drive.on || !state?.active || (view !== "bird" && (state.selected !== view || state.faults?.[view]))) return;
  const frame = view === "bird" ? birdFrame : detailFrame;
  frame.onload = () => {
    const current = drive.parking;
    if (!drive.on || !current?.active || (view !== "bird" && (current.selected !== view || current.faults?.[view]))) return;
    frame.hidden = false;
    updateParking(drive);
  };
  frame.classList.toggle("mirrored", view === "rear");
  frame.src = "data:image/" + (format === "jpeg" ? "jpeg" : "png") + ";base64," + encoded;
}
function highlightQuickTiles() {
  all(".quick-grid button").forEach(tile => {
    const selected = tile.dataset.action === controls.pressedTile;
    const active = tile.dataset.action === "lights" && drive.headlamps;
    tile.classList.toggle("selected", Boolean(selected || active));
    tile.setAttribute("aria-pressed", String(Boolean(selected || active)));
  });
}
const drawer=get("app-drawer");
const drawerDeck=get("app-deck");
const drawerPanels=all(".drawer-page");
const drawerIndicators=all("#app-pagination button");
const ambientPanel=get("ambient-settings");
let drawerPage=0, drawerDragFrame=0, drawerOffset=0;

function positionDrawer(offset=0) {
  drawerDeck.style.transform="translate3d(calc("+(-drawerPage*100)+"% + "+offset+"px),0,0)";
}
function selectDrawerPage(page) {
  drawerPage=Math.max(0,Math.min(drawerPanels.length-1,page));
  positionDrawer();
  drawerPanels.forEach((panel,index)=>{panel.inert=index!==drawerPage;});
  drawerIndicators.forEach((button,index)=>
    button.setAttribute("aria-current",String(index===drawerPage)));
}
function moveDrawer(offset) {
  drawerOffset=offset;
  if (drawerDragFrame) return;
  drawerDragFrame=requestAnimationFrame(()=>{
    drawerDragFrame=0;
    drawerDeck.classList.add("dragging");
    positionDrawer(drawerOffset);
  });
}
function clearDrawerDrag() {
  if (drawerDragFrame) cancelAnimationFrame(drawerDragFrame);
  drawerDragFrame=0;
  drawerDeck.classList.remove("dragging");
  positionDrawer();
}
function syncPanels() {
  const hide=!drive.on||Boolean(drive.parking?.active);
  const closeDrawer=hide||!controls.appsOpen;
  if (closeDrawer && !drawer.hidden && touch?.drawerSwipe) {
    touch.button?.classList.remove("is-pressed");
    touch=null;
    clearDrawerDrag();
  }
  get("quick").hidden=hide||!controls.quick;
  if (drawer.hidden!==closeDrawer) drawer.hidden=closeDrawer;
  ambientPanel.hidden=hide||!controls.ambientOpen;
  if (touch?.onMap && (hide||controls.page!=="map")) { navigationMap.endDrag(); touch=null; }
  navigationMap.setOpen(!hide&&controls.page==="map");
  const offlineApp=get("offline-app");
  const appName=offlineApps[controls.page];
  offlineApp.hidden=Boolean(hide||!appName||drive.offlineAppDriver===false||
    controls.appsOpen||controls.quick||controls.ambientOpen);
  if (!offlineApp.hidden) offlineApp.setAttribute("aria-label",appName);
  get("offline-app-code").hidden=Boolean(viewerApps[controls.page]);
  mediaRelay.setOpen(!offlineApp.hidden && viewerApps[controls.page] ? controls.page : "");
  if (!hide && controls.page==="media" && !steamProfileRequested) {
    steamProfileRequested=vehicleLua("controller.getControllerSafe('audie5Cockpit').requestSteamProfile(" + (++steamProfileRequest) + ")");
  }
}
function renderProfile(name) {
  get("profile-name").textContent=name || "Guest";
  get("profile-avatar").textContent=(name.match(/[\p{L}\p{N}]/u)?.[0] || "").toUpperCase();
}
function setSteamProfile(data) {
  if (drive.on && steamProfileRequested && data.request===steamProfileRequest) {
    renderProfile(typeof data.name==="string" ? data.name.trim() : "");
  }
}
function recolorCabin(presetIndex) {
  const cabin=get("ambient-cabin");
  const preset=ambientPresets[presetIndex-1];
  cabin.style.setProperty("--preview-dash",preset?.[1]||"#000");
  cabin.style.setProperty("--preview-trim",preset?.[2]||preset?.[1]||"#000");
}
let shownAmbient;
function showAmbient(preset) {
  if (preset===shownAmbient) return;
  shownAmbient=preset;
  all(".ambient-swatches button").forEach(button=>
    button.setAttribute("aria-pressed",String(Number(button.dataset.action.slice(8))===preset)));
  const toggle=get("ambient-power");
  toggle.textContent=preset===0 ? "Turn on" : "Turn off";
  toggle.setAttribute("aria-pressed",String(preset>0));
  recolorCabin(preset);
}

function updateControls(state) {
  const from = pages.indexOf(controls.page), to = pages.indexOf(state.page);
  if (from >= 0 && to >= 0 && from !== to && state.page!=="map") {
    pageSlide?.cancel();
    pageSlide = stage.animate(
      [{transform:"translate3d(" + (to > from ? 72 : -72) + "px,0,0)",opacity:.74},
       {transform:"translate3d(0,0,0)",opacity:1}],
      {duration:225,easing:"cubic-bezier(.2,.7,.24,1)"}
    );
    mapPausedUntil = performance.now() + 210;
    pageSlide.onfinish = scheduleMap;
  }
  controls = state;
  navigationMap.setTheme(state.theme,drive.dark);
  screen.dataset.page = state.page;
  screen.style.setProperty("--dimming", (3 - state.brightness) * 0.17);
  syncPanels();
  if (state.ambientOpen) showAmbient(state.ambientPreset);
  document.querySelector(".apps-key").setAttribute("aria-expanded", String(Boolean(state.appsOpen)));
  highlightQuickTiles();
  document.querySelector(".status").setAttribute("aria-expanded", String(state.quick));
  all(".tabs button,.rail button").forEach(button => {
    const action=button.dataset.action;
    button.classList.toggle("selected", action===state.page ||
      (action==="quick"&&state.quick) || (action==="app_drawer"&&state.appsOpen));
  });
  get("theme-name").textContent = "Map Â· " + state.theme[0].toUpperCase() + state.theme.slice(1);
  get("brightness-fill").style.width = Math.round(state.brightness / 3 * 100) + "%";
  get("volume-fill").style.width = Math.round(state.volume / 3 * 100) + "%";
  audio.volume = state.volume / 3;
  mediaRelay.volume(state.volume / 3);
  const [, , id] = tracks[state.track - 1] || tracks[0];
  if (audio.dataset.track !== id) {
    audio.dataset.track = id;
    audio.src = "art/track-" + id + ".wav";
  }
  renderTuner();
  syncPlayback();
  scheduleMap();
}
function renderTuner() {
  const current = controls.track - 1;
  const frequency = presets[current] || presets[0];
  const [title] = tracks[current] || tracks[0];
  const library = tunerSource === "music";
  get("radio-tunein").hidden=library;
  const saved = controls.favorites || [];
  const favorite = get("radio-favorite");
  const show = (name, active) => document.querySelector("[data-action='" + name + "']").setAttribute("aria-pressed", String(active));
  get("tuner-title").textContent = library ? "Music" : "FM Radio";
  get("radio-band-label").textContent = library ? "Music" : "FM";
  const mainFrequency = get("radio-frequency");
  mainFrequency.firstChild.nodeValue = library ? "Track " + (current + 1) + " " : frequency + " ";
  mainFrequency.querySelector("small").hidden = library;
  document.querySelector(".tuner-track").textContent = title;
  document.querySelector("[data-action=show_stations]").textContent = library ? "Tracks" : "Stations";
  favorite.textContent = saved[current] ? "â™¥" : "â™¡";
  favorite.setAttribute("aria-label", saved[current] ? "Remove from favorites" : "Add to favorites");
  favorite.setAttribute("aria-pressed", String(Boolean(saved[current])));
  show("show_stations", !favoriteList);
  show("show_favorites", favoriteList);
  let shown = 0;
  all(".radio-presets button").forEach((button,index) => {
    button.hidden = favoriteList && !saved[index];
    if (!button.hidden) shown++;
    button.querySelector("strong").textContent = library ? "Track " + (index+1) : presets[index] + " MHz";
    button.querySelector("small").textContent = tracks[index][0];
    button.setAttribute("aria-pressed", String(index === current));
  });
  get("no-favorites").hidden = shown > 0;
  all(".compact-frequency").forEach(label => label.textContent = frequency + " MHz");
  const playback = controls.playing ? "pause" : "play";
  all(".tuner-transport button[data-action='play']").forEach(button => {
    const glyph = button.querySelector("[data-icon]");
    if (glyph.dataset.icon !== playback) {
      glyph.dataset.icon = playback;
      icon(glyph, playback);
    }
    button.setAttribute("aria-label", controls.playing ? "Pause" : "Play");
  });
}
let lastPlaybackKey;
function syncPlayback() {
  const shouldPlay = controls.playing && drive.on && !viewerApps[controls.page];
  const playbackKey = audio.dataset.track + ":" + shouldPlay;
  if (lastPlaybackKey === playbackKey) return;
  lastPlaybackKey = playbackKey;
  if (!shouldPlay) audio.pause();
  else if (audio.paused && !audio.ended) audio.play().catch(() => {});
}
audio.loop = true;

function previewPress(action) {
  const next = {...controls};
  if (action === "ambient_settings") {
    next.ambientReturn=next.appsOpen;
    next.ambientOpen=true;
    next.appsOpen=next.quick=false;
  } else if (action === "close_ambient") {
    next.appsOpen=next.ambientReturn;
    next.ambientOpen=false;
  } else if (/^ambient_\d+$/.test(action) && next.ambientOpen) {
    const value=Number(action.slice(8));
    next.ambientPreset=value===0 && next.ambientPreset===0 ? (next.lastAmbientPreset||3) : value;
    if (next.ambientPreset>0) next.lastAmbientPreset=next.ambientPreset;
  } else if (action === "favorite") {
    next.favorites = [...(next.favorites || [false,false,false])];
    next.favorites[next.track-1] = !next.favorites[next.track-1];
  } else if (action === "launch_climate" || action === "launch_sound") {
    next.quick = true;
    next.appsOpen = false;
    next.pressedTile = {launch_climate:"panel_fan",launch_sound:"volume",launch_seat:"panel_seat"}[action];
  } else if (action === "self_park") {
    update({...drive,parking:{...drive.parking,maneuver:{status:"searching"}}});
  } else if (action === "stop_self_park") {
    update({...drive,parking:{...drive.parking,maneuver:undefined}});
  } else if (action === "panel_cameras" || action === "close_camera" || action.startsWith("cam_")) {
    const current = drive.parking || {active:false, selected:"rear", ready:false, faults:{}};
    const nextParking = {...current};
    if (action === "panel_cameras") {
      nextParking.active = !current.active;
      next.quick = next.appsOpen = false;
    } else if (action === "close_camera") nextParking.active = false;
    else if (!nextParking.faults?.[action.slice(4)]) nextParking.selected = action.slice(4);
    update({...drive,parking:nextParking});
  } else if (action === "swipe_next" || action === "swipe_previous") {
    const move = action === "swipe_next" ? 1 : -1;
    const index = swipePages.indexOf(next.page);
    if (index >= 0) next.page = swipePages[Math.max(0,Math.min(swipePages.length - 1,index + move))];
  } else if (action === "app_drawer") {
    next.appsOpen = !next.appsOpen;
    next.quick = next.ambientOpen = false;
  } else if (action === "close_apps") {
    next.appsOpen = false;
  } else if (action === "quick") {
    next.appsOpen = false;
    next.quick = !next.quick;
    next.ambientOpen = false;
    next.pressedTile = undefined;
  } else if (next.quick && document.querySelector(".quick-grid [data-action='" + action + "']")) {
    next.pressedTile = action;
  }
  if (pages.includes(action)) { next.page = action; next.quick = false; next.appsOpen = false; next.ambientOpen=false; }
  if (action === "theme") next.theme = {auto:"dark",dark:"light",light:"auto"}[next.theme];
  if (action === "brightness") next.brightness = next.brightness % 3 + 1;
  if (action === "volume") next.volume = (next.volume + 1) % 4;
  if (action === "play") next.playing = !next.playing;
  if (/^preset_[123]$/.test(action)) { next.track = Number(action.slice(-1)); next.playing = true; }
  if (action === "next" || action === "previous") next.track = (next.track - 1 + (action === "next" ? 1 : 2)) % 3 + 1;
  updateControls(next);
}
function vehicleLua(source) {
  if (typeof beamng !== "undefined" && beamng.sendActiveObjectLua) {
    beamng.sendActiveObjectLua(source);
    return true;
  }
  if (typeof bngApi !== "undefined" && bngApi.activeObjectLua) {
    bngApi.activeObjectLua(source);
    return true;
  }
  return false;
}
function press(action) {
  if (action.startsWith("media_")) {
    mediaRelay.key(action);
    return;
  }
  if (action.startsWith("map_") && navigationMap.handle(action)) return;
  if (action.startsWith("drawer_page_")) {
    selectDrawerPage(Number(action.slice(12)));
    return;
  }
  if (action==="app_drawer" && !controls.appsOpen) selectDrawerPage(0);
  if (action === "show_stations" || action === "show_favorites") {
    favoriteList = action === "show_favorites";
    renderTuner();
    return;
  }
  if (action === "launch_music" || action === "launch_radio") {
    tunerSource = action === "launch_music" ? "music" : "radio";
    favoriteList = false;
    renderTuner();
    action = "media";
  } else if (action === "launch_charge") {
    navigationMap.showChargers();
    action = "map";
  }
  if (!vehicleLua("controller.getControllerSafe('audie5Cockpit').press(" + JSON.stringify(action) + ")")) previewPress(action);
}
all("button[data-action]").forEach(button => button.addEventListener("click", () => press(button.dataset.action)));

var touch;
let pointerFrame=0, pointerX=0, pointerY=0;
function moveScreenPointer(x,y) {
  pointerX=x;
  pointerY=y;
  if (pointerFrame) return;
  pointerFrame=requestAnimationFrame(()=>{
    pointerFrame=0;
    screenPointer.style.transform="translate3d("+pointerX+"px,"+pointerY+"px,0)";
  });
}
function elementAt(x,y) {
  const area=touch?.area || screen.getBoundingClientRect();
  return document.elementFromPoint(area.left+x*area.width/1728,area.top+y*area.height/326);
}
function buttonAt(x,y) {
  return elementAt(x,y)?.closest("button[data-action]");
}
function pointer(kind,x,y) {
  if (kind === "hover" || kind === "leave") {
    const hidden=kind!=="hover" || !drive.on || !boot.hidden;
    if (screenPointer.hidden!==hidden) screenPointer.hidden=hidden;
    if (!hidden) moveScreenPointer(x,y);
    return;
  }
  if (!drive.on) kind = "cancel";
  if (kind === "cancel") {
    stage.style.removeProperty("--drag");
    clearDrawerDrag();
    if (touch?.onMap) navigationMap.endDrag();
    touch?.button?.classList.remove("is-pressed");
    touch = null;
    return;
  }
  if (kind === "down") {
    touch?.button?.classList.remove("is-pressed");
    if (!boot.hidden) boot.hidden = true;
    stage.style.removeProperty("--drag");
    const element = elementAt(x,y);
    const button = element?.closest("button[data-action]:enabled");
    const drawerSwipe=Boolean(!drawer.hidden && element?.closest("#app-pages"));
    const onMap=controls.page==="map" && element===navigationMap.canvas;
    const onMediaViewer=Boolean(viewerApps[controls.page]) && element===mediaRelay.image;
    const canSwipe = drawerSwipe || swipePages.includes(controls.page) && x > 78 && !controls.quick && !controls.appsOpen && !controls.ambientOpen && !drive.parking?.active;
    touch = {button,x,y,started:performance.now(),area:screen.getBoundingClientRect(),moved:false,canSwipe,drawerSwipe,onMap,onMediaViewer};
    if (onMediaViewer) touch.scrollY=y;
    if (onMap) navigationMap.beginDrag(x-78,y);
    button?.classList.add("is-pressed");
    return;
  }
  if (!touch) return;
  const hit = touch;
  if (hit.onMediaViewer) {
    if (kind==="move") {
      if (!hit.moved && Math.abs(y-hit.y)>8 && Math.abs(y-hit.y)>Math.abs(x-hit.x)) hit.moved=true;
      if (hit.moved && Math.abs(y-hit.scrollY)>=2) {
        mediaRelay.input("scroll",hit.x,hit.y,Math.max(-600,Math.min(600,(hit.scrollY-y)*1.5)));
        hit.scrollY=y;
      }
    }
    if (kind==="up" || kind==="up_outside") {
      touch=null;
      if (kind!=="up" || elementAt(x,y)!==mediaRelay.image) return;
      const dx=x-hit.x, dy=y-hit.y;
      if (hit.moved) mediaRelay.input("scroll",hit.x,hit.y,Math.max(-600,Math.min(600,(hit.scrollY-y)*1.5)));
      else if (Math.hypot(dx,dy)<=15) mediaRelay.input("click",x,y);
    }
    return;
  }
  if (hit.onMap) {
    if (kind==="move") navigationMap.moveDrag(x-78,y);
    if (kind==="up" || kind==="up_outside") {
      navigationMap.endDrag(x-78,y,kind==="up"&&elementAt(x,y)===navigationMap.canvas);
      touch=null;
    }
    return;
  }
  const moved = Math.hypot(x-hit.x,y-hit.y)>15;
  const dx = x - hit.x, dy = y - hit.y;
  const horizontal = hit.canSwipe && Math.abs(dx) > Math.abs(dy) * 1.25;
  if (kind === "move") {
    if (moved && !hit.moved) {
      hit.moved=true;
      hit.button?.classList.remove("is-pressed");
    }
    if (hit.drawerSwipe) {
      hit.horizontal ||= horizontal && moved;
      if (hit.horizontal) {
        const beyond=(dx>0 && drawerPage===0)||(dx<0 && drawerPage===drawerPanels.length-1);
        moveDrawer(beyond ? dx*.18 : dx);
      }
    } else if (horizontal && moved) {
      stage.style.setProperty("--drag", Math.max(-90,Math.min(90,dx * .35)) + "px");
    }
    return;
  }
  const outside = kind === "up_outside";
  if (kind !== "up" && !outside) return;
  touch = null;
  hit.button?.classList.remove("is-pressed");
  stage.style.removeProperty("--drag");
  if (hit.drawerSwipe) {
    const fastSwipe=performance.now()-hit.started<230;
    const turnPage=(hit.horizontal||horizontal) && Math.abs(dx)>=(fastSwipe?44:65);
    clearDrawerDrag();
    if (hit.horizontal||turnPage) {
      mapPausedUntil=performance.now()+240;
      if (turnPage) selectDrawerPage(drawerPage+(dx<0?1:-1));
      scheduleMap();
      return;
    }
  } else if (horizontal && Math.abs(dx)>=65) {
    press(dx<0?"swipe_next":"swipe_previous");
    return;
  }
  if (!hit.button || hit.button.disabled || !hit.button.isConnected) return;
  if (!outside && !hit.moved && !moved && buttonAt(x,y) === hit.button) {
    hit.button.click();
  } else if ((hit.moved || moved) && hit.button.classList.contains("slider") && controls.quick) {
    const area = screen.getBoundingClientRect();
    const slider = hit.button.getBoundingClientRect();
    const value = Math.max(0,Math.min(1,(area.left+x*area.width/1728-slider.left)/slider.width));
    const action = hit.button.dataset.action;
    if (!vehicleLua("controller.getControllerSafe('audie5Cockpit').setSlider(" + JSON.stringify(action) + "," + value.toFixed(4) + ")")) {
      const amount = Math.round(value*3);
      updateControls({...controls,[action]:action==="brightness"?Math.max(1,amount):amount,pressedTile:action});
    }
  }
}
screen.addEventListener("pointerdown", event => {
  if (event.pointerType !== "touch" && (typeof beamng !== "undefined" || typeof bngApi !== "undefined")) return;
  if (event.button !== 0) return;
  const area = screen.getBoundingClientRect();
  const dispatch = (kind, e) => pointer(kind, (e.clientX-area.left)*1728/area.width, (e.clientY-area.top)*326/area.height);
  const onMove = e => { if (e.pointerId === event.pointerId) dispatch("move",e); };
  const onEnd = e => {
    if (e.pointerId !== event.pointerId) return;
    removeEventListener("pointermove", onMove);
    removeEventListener("pointerup", onEnd);
    removeEventListener("pointercancel", onEnd);
    if (e.type === "pointercancel") dispatch("cancel",e);
    else if (touch?.moved || event.pointerType === "touch" || touch?.onMap || touch?.onMediaViewer) {
      dispatch("up",e);
      const suppress = click => { if (click.isTrusted) click.stopImmediatePropagation(); };
      screen.addEventListener("click", suppress, {once:true,capture:true});
      setTimeout(() => screen.removeEventListener("click", suppress, true), 30);
    } else dispatch("cancel",e);
  };
  dispatch("down",event);
  addEventListener("pointermove",onMove);
  addEventListener("pointerup",onEnd);
  addEventListener("pointercancel",onEnd);
});
selectDrawerPage(0);
window.cockpit = {setMap,update,controls:updateControls,pointer,parkingFrame,parkingSensors,setSteamProfile,
  setMediaFrame:mediaRelay.setFrame,
  setMapPlaces:navigationMap.setPlaces,setMapBuildings:navigationMap.setBuildings,
  setMapRoute:navigationMap.setRoute,setMapAssist:navigationMap.setAssist};
updateControls(controls);
