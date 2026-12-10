function createMediaRelay(send) {
  const image=document.getElementById("media-frame");
  const status=document.getElementById("offline-app-status");
  const search=document.getElementById("media-search-toggle");
  const toolbar=document.getElementById("media-toolbar");
  const addressControls=toolbar.querySelectorAll("[data-web-control]");
  const submit=document.getElementById("media-submit");
  const keyboard=document.getElementById("media-keyboard");
  const inputLabel=document.getElementById("media-query");
  let open="";
  let query="";
  let shift=false;
  let editingPage=false;
  let audioContext,gain,audioTime=0;
  let cabinVolume=1;

  const keys=document.getElementById("media-keys");
  for (const [action,label] of [
    ...Array.from("1234567890qwertyuiopasdfghjklzxcvbnm-./:?&=_#%@+",key=>[key,key]),
    ["shift","Shift"],["space","Space"],["delete","⌫"]
  ]) {
    const key=document.createElement("button");
    key.type="button";
    key.dataset.action="media_key_"+action;
    key.textContent=label;
    if (action==="delete") key.setAttribute("aria-label","Backspace");
    keys.append(key);
  }

  function closeKeyboard() {
    query="";
    editingPage=false;
    keyboard.hidden=true;
    inputLabel.textContent="";
  }

  function showError(message) {
    image.hidden=true;
    toolbar.hidden=true;
    closeKeyboard();
    status.hidden=false;
    status.textContent=message;
    stopAudio();
  }

  function stopAudio() {
    if (audioContext) void audioContext.close().catch(()=>{});
    audioContext=gain=null;
    audioTime=0;
  }

  function volume(value) {
    cabinVolume=Math.max(0,Math.min(1,value));
    if (gain) gain.gain.value=cabinVolume;
  }

  function playAudio(encoded) {
    if (typeof encoded!=="string" || encoded.length>12000 || typeof AudioContext!=="function") return;
    try {
      const bytes=atob(encoded);
      if (!bytes.length || bytes.length%2) return;
      if (!audioContext) {
        audioContext=new AudioContext();
        gain=audioContext.createGain();
        gain.gain.value=cabinVolume;
        gain.connect(audioContext.destination);
      }
      if (audioContext.state==="suspended") void audioContext.resume().catch(()=>{});
      if (audioContext.state!=="running" || audioTime-audioContext.currentTime>.18) return;
      const buffer=audioContext.createBuffer(1,bytes.length/2,24000);
      const samples=buffer.getChannelData(0);
      for (let i=0;i<samples.length;i++) {
        const pcm=bytes.charCodeAt(2*i) | (bytes.charCodeAt(2*i+1)<<8);
        samples[i]=((pcm<<16)>>16)/32768;
      }
      const source=audioContext.createBufferSource();
      source.buffer=buffer;
      source.connect(gain);
      audioTime=Math.max(audioTime,audioContext.currentTime+.045);
      source.start(audioTime);
      audioTime+=buffer.duration;
    } catch {
      // Malformed audio should never interrupt video.
    }
  }

  function setOpen(active) {
    if (open===active) return;
    if (open) send('mediaOpen("")');
    open=active;
    image.removeAttribute("src");
    image.hidden=true;
    toolbar.hidden=true;
    search.textContent=active==="browser" ? "Address" : "Search";
    submit.textContent=active==="browser" ? "Go" : "Search";
    addressControls.forEach(control=>{control.hidden=active!=="browser";});
    closeKeyboard();
    status.hidden=true;
    stopAudio();
    if (open) {
      showError("Connecting to Audi Display Manager…");
      if (!send("mediaOpen("+JSON.stringify(open)+")")) showError("This viewer connects from inside BeamNG.");
    }
  }

  function setFrame(data) {
    if (!open || data.site!==open) return;
    if (typeof data.error==="string") {
      showError(data.error);
      return;
    }
    playAudio(data.pcm);
    if (typeof data.jpeg!=="string" || data.jpeg.length>175000 || !/^[A-Za-z0-9+/]+={0,2}$/.test(data.jpeg)) return;
    image.src="data:image/jpeg;base64,"+data.jpeg;
    image.hidden=false;
    toolbar.hidden=open==="music";
    status.hidden=true;
  }

  function input(type,x,y,delta=0) {
    if (!open || image.hidden || x<78 || x>=864 || y<0 || y>=326 || (type==="scroll" && Math.abs(delta)<1)) return;
    send("mediaInput("+JSON.stringify(type)+","+(x-78).toFixed(2)+","+y.toFixed(2)+","+delta.toFixed(2)+")");
  }

  function key(action) {
    if (!open || toolbar.hidden) return;
    if (open==="browser" && ["media_back","media_reload","media_home"].includes(action)) {
      closeKeyboard();
      send("mediaInput("+JSON.stringify(action.slice(6))+",0,0,0)");
      return;
    }
    if (action==="media_keyboard" || action==="media_type") {
      const typing=action==="media_type";
      if (!keyboard.hidden && editingPage!==typing) closeKeyboard();
      if (keyboard.hidden) {
        editingPage=typing;
        submit.textContent=typing ? "Insert" : open==="browser" ? "Go" : "Search";
        keyboard.hidden=false;
        inputLabel.textContent=keyboardHint();
      } else {
        closeKeyboard();
      }
    } else if (!keyboard.hidden && action==="media_submit") {
      const words=query.trim();
      if (words && send("mediaNavigate("+JSON.stringify(words)+","+String(editingPage)+")")) closeKeyboard();
    } else if (!keyboard.hidden && action.startsWith("media_key_")) {
      const value=action.slice("media_key_".length);
      if (value==="delete") query=query.slice(0,-1);
      else if (value==="shift") {
        shift=!shift;
        const key=keys.querySelector("[data-action='media_key_shift']");
        key.setAttribute("aria-pressed",String(shift));
      } else if (query.length<256 && (value==="space" || value.length===1)) {
        query+=value==="space" ? " " : shift ? value.toUpperCase() : value;
      }
      inputLabel.textContent=query || keyboardHint();
    }
  }

  function keyboardHint() {
    if (editingPage) return "Text for selected field";
    return {browser:"Address or search",youtube:"Search YouTube",bilibili:"Search Bilibili"}[open];
  }

  return {image,setOpen,setFrame,input,key,volume};
}
