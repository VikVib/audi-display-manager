function createMediaRelay(send) {
  const image=document.getElementById("media-frame");
  const status=document.getElementById("offline-app-status");
  const toolbar=document.getElementById("media-toolbar");
  const addressControls=toolbar.querySelectorAll("[data-web-control]");
  const submit=document.getElementById("media-submit");
  const keyboard=document.getElementById("media-keyboard");
  const inputLabel=document.getElementById("media-query");
  let open="";
  let query="";
  let shift=false;
  let editingPage=false;

  const keys=document.getElementById("media-keys");
  const rows=[
    Array.from("1234567890"), Array.from("qwertyuiop"), Array.from("asdfghjkl"),
    ["shift",...Array.from("zxcvbnm"),"delete"],
    [".","/","-","@",":","?","&","space","enter"]
  ];
  const labels={shift:"Shift",space:"Space",delete:"⌫",enter:"Enter"};
  const letters=[];
  let shiftKey;

  for (const [index,row] of rows.entries()) {
    const line=document.createElement("div");
    line.className="keyboard-row keyboard-row-"+index;
    for (const value of row) {
      const button=document.createElement("button");
      button.type="button";
      button.dataset.action="media_key_"+value;
      button.dataset.key=value;
      button.textContent=labels[value] || value;
      if (value==="delete") button.setAttribute("aria-label","Backspace");
      if (value==="shift") shiftKey=button;
      if (/^[a-z]$/.test(value)) letters.push(button);
      line.append(button);
    }
    keys.append(line);
  }

  function setShift(active) {
    shift=active;
    shiftKey.setAttribute("aria-pressed",String(active));
    for (const button of letters) {
      const letter=button.dataset.key;
      button.textContent=active ? letter.toUpperCase() : letter;
    }
  }

  function closeKeyboard() {
    query="";
    editingPage=false;
    keyboard.hidden=true;
    inputLabel.textContent="";
    if (shift) setShift(false);
  }

  function showKeyboard(forPage) {
    editingPage=forPage;
    keyboard.hidden=false;
    submit.hidden=forPage;
    inputLabel.textContent=forPage ? "Website input" : query || "Address or search";
  }

  function showError(message) {
    image.hidden=true;
    toolbar.hidden=true;
    closeKeyboard();
    status.hidden=false;
    status.textContent=message;
  }

  function setOpen(active) {
    if (open===active) return;
    if (open) send('mediaOpen("")');
    open=active;
    image.removeAttribute("src");
    image.hidden=true;
    toolbar.hidden=true;
    addressControls.forEach(control=>{control.hidden=active!=="browser";});
    closeKeyboard();
    status.hidden=true;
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
    if (typeof data.edit==="string") {
      if (data.focused && (keyboard.hidden || editingPage)) showKeyboard(true);
      else if (!data.focused && editingPage) closeKeyboard();
    }
    if (typeof data.jpeg!=="string" || data.jpeg.length>175000 || !/^[A-Za-z0-9+/]+={0,2}$/.test(data.jpeg)) return;
    image.src="data:image/jpeg;base64,"+data.jpeg;
    image.hidden=false;
    toolbar.hidden=open!=="browser";
    status.hidden=true;
  }

  function input(type,x,y,delta=0) {
    if (!open || image.hidden || x<78 || x>=864 || y<0 || y>=326 || (type==="scroll" && Math.abs(delta)<1)) return;
    send("mediaInput("+JSON.stringify(type)+","+(x-78).toFixed(2)+","+y.toFixed(2)+","+delta.toFixed(2)+")");
  }

  function key(action) {
    if (!open || open==="music") return;
    if (action==="media_close_keyboard") {
      closeKeyboard();
      return;
    }
    if (open==="browser" && ["media_back","media_reload","media_home"].includes(action)) {
      closeKeyboard();
      send("mediaInput("+JSON.stringify(action.slice(6))+",0,0,0)");
      return;
    }
    if (action==="media_address" && open==="browser") {
      if (!keyboard.hidden && !editingPage) closeKeyboard();
      else showKeyboard(false);
      return;
    }
    if (keyboard.hidden) return;
    const value=action.startsWith("media_key_") ? action.slice(10) : action==="media_submit" ? "enter" : "";
    if (!value) return;
    if (value==="shift") {
      setShift(!shift);
      return;
    }
    const text=value==="space" ? " " : shift ? value.toUpperCase() : value;
    if (editingPage) {
      if (value==="enter") {
        send('mediaKey("enter","")');
        closeKeyboard();
      } else if (value==="delete") {
        send('mediaKey("backspace","")');
      } else {
        send('mediaKey("type",'+JSON.stringify(text)+')');
      }
    } else if (value==="enter") {
      if (query.trim() && send("mediaNavigate("+JSON.stringify(query.trim())+",false)")) closeKeyboard();
    } else {
      if (value==="delete") query=query.slice(0,-1);
      else if (query.length<256) query+=text;
      inputLabel.textContent=query || "Address or search";
    }
    if (shift && value.length===1) setShift(false);
  }

  return {image,setOpen,setFrame,input,key};
}
