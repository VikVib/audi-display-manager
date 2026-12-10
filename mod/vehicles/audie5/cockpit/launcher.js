const drawerApps = [
  [
    ["Map", "navigation", "map", "nav"],
    ["USB Music", "usb", null, "media"],
    ["Bluetooth Music", "bluetooth", null, "media"],
    ["Radio", "radio", "launch_radio", "media"],
    ["Vehicle", "car-front", "apps", "vehicle"],
    ["Audi Park Assist", "square-letter-p", "panel_cameras", "vehicle"],
    ["Audi Phone Link", "smartphone", null, "connect"],
    ["User Center", "circle-user-round", null, "utility"],
    ["Bluetooth Phone", "phone", null, "connect"],
    ["Screen Cast", "cast", null, "connect"],
    ["Scene Modes", "layers", null, "vehicle"],
    ["App Store", "shopping-bag", null, "utility"]
  ],
  [
    ["TuneIn", "tunein", "tunein", "brand", "png"],
    ["Browser", "browser", "browser", "connect"],
    ["YouTube", "youtube", "youtube", "brand", "png"],
    ["Bilibili", "bilibili", "bilibili", "brand"],
    ["Display Manager", "display-manager", "music", "media"],
    ["Settings", "settings", "ambient_settings", "utility"],
    ["Themes & Wallpapers", "palette", null, "utility"],
    ["Camera", "camera", "panel_cameras", "vehicle"],
    ["Photo Album", "images", null, "utility"],
    ["Calendar", "calendar-days", null, "utility"],
    ["Owner’s Manual", "book-open", null, "utility"]
  ],
  [
    ["Book Service", "wrench", null, "vehicle"],
    ["Child Seat", "armchair", null, "vehicle"],
    ["QQ Music", "qq-music", null, "brand"],
    ["Xiaoyuzhou Podcasts", "xiaoyuzhou", null, "brand"],
    ["Ximalaya", "ximalaya", null, "brand"],
    ["iQIYI", "iqiyi", null, "brand"]
  ]
];

function buildLauncher() {
  const deck=document.getElementById("app-deck");
  const pagination=document.getElementById("app-pagination");
  drawerApps.forEach((apps,index)=>{
    const page=document.createElement("div");
    page.className="drawer-page";
    apps.forEach(([label,icon,action,style,format=style==="brand"?"webp":"png"])=>{
      const button=document.createElement("button");
      button.type="button";
      if (action) button.dataset.action=action;
      else button.disabled=true;
      const tile=document.createElement("span");
      tile.className="drawer-icon drawer-icon-"+style;
      const artwork=new Image();
      artwork.src="art/apps/tiles/"+icon+"."+format;
      artwork.alt="";
      artwork.draggable=false;
      tile.append(artwork);
      const text=document.createElement("span");
      text.textContent=label;
      button.append(tile,text);
      page.append(button);
    });
    deck.append(page);
    const indicator=document.createElement("button");
    indicator.type="button";
    indicator.dataset.action="drawer_page_"+index;
    indicator.setAttribute("aria-label","App page "+(index+1));
    pagination.append(indicator);
  });
}

function buildAmbientPalettes() {
  const palettes=document.getElementById("ambient-palettes");
  let preset=0;
  for (const [label,colors] of ambientGroups) {
    const group=document.createElement("section");
    const title=document.createElement("h3");
    title.textContent=label;
    group.append(title);
    const grid=document.createElement("div");
    grid.className="ambient-swatches";
    for (const [name,dash,trim=dash] of colors) {
      const button=document.createElement("button");
      button.dataset.action="ambient_"+(++preset);
      const color=document.createElement("span");
      color.className="ambient-chip";
      color.style.background=dash===trim ? dash : "linear-gradient(180deg,"+dash+" 41%,"+trim+" 67%)";
      const caption=document.createElement("span");
      caption.textContent=name;
      button.append(color,caption);
      grid.append(button);
    }
    group.append(grid);
    palettes.append(group);
  }
}

buildLauncher();
buildAmbientPalettes();
