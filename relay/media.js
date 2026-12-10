(() => {
  if (window !== window.top) return;
  document.addEventListener("DOMContentLoaded", () => {
    document.documentElement.style.zoom = "0.8";
  }, {once:true});

  const textBox = field => Boolean(field instanceof HTMLElement &&
    (field.isContentEditable || field.matches("textarea,input:not([type]),input[type=text],input[type=search],input[type=url]")) &&
    !field.readOnly && !field.disabled);
  const reportFocus = () => window.audie5TextFocus(textBox(document.activeElement) ? "1" : "0");
  document.addEventListener("focusin", reportFocus, true);
  document.addEventListener("focusout", () => queueMicrotask(reportFocus), true);
  document.addEventListener("click", event => {
    if (textBox(event.target)) reportFocus();
  }, true);

  let context, source, sampler, gate, active;
  function disconnect() {
    source?.disconnect();
    sampler?.disconnect();
    gate?.disconnect();
    if (sampler) sampler.onaudioprocess = null;
    source = sampler = gate = active = null;
  }
  async function capture(video) {
    if (!(video instanceof HTMLMediaElement) || typeof video.captureStream !== "function") return;
    if (active === video) return;
    const stream = video.captureStream();
    if (!stream.getAudioTracks().length) {
      stream.addEventListener("addtrack", event => {
        if (event.track.kind === "audio" && !video.paused) void capture(video).catch(() => {});
      }, {once:true});
      return;
    }

    disconnect();
    context ||= new AudioContext({sampleRate:24000});
    if (context.sampleRate !== 24000) return;
    void context.resume().catch(() => {});
    source = context.createMediaStreamSource(stream);
    sampler = context.createScriptProcessor(1024, 1, 1);
    gate = context.createGain();
    gate.gain.value = 0;
    active = video;
    sampler.onaudioprocess = event => {
      if (video.paused || video.ended || video.muted || video.volume === 0) return;
      const samples = event.inputBuffer.getChannelData(0);
      let bytes = "";
      let peak = 0;
      for (const sample of samples) {
        const pcm = Math.round(Math.max(-1, Math.min(1, sample)) * 32767);
        peak = Math.max(peak, Math.abs(pcm));
        bytes += String.fromCharCode(pcm & 255, (pcm >> 8) & 255);
      }
      if (peak) window.audie5VideoAudio(btoa(bytes));
    };
    source.connect(sampler);
    sampler.connect(gate);
    gate.connect(context.destination);
  }
  document.addEventListener("playing", event => { void capture(event.target).catch(() => {}); }, true);
  document.addEventListener("ended", event => { if (event.target === active) disconnect(); }, true);
  document.addEventListener("pointerdown", () => { if (context?.state === "suspended") void context.resume(); }, true);
})();
