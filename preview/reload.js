(() => {
  const tag = document.currentScript;
  const frame = tag.dataset.shell === undefined ? null : tag.previousElementSibling;
  // Only the outermost page connects; it reads what its frames show.
  if (!frame && parent !== window) return;
  if (frame) frame.src = location.href;
  let stream = null, sent = '', loading = false;
  const collect = (w, seen) => {
    try {
      const entries = [...w.performance.getEntriesByType('navigation'), ...w.performance.getEntriesByType('resource')];
      for (const e of entries)
        for (const t of e.serverTiming || [])
          if (t.name === 'preview') seen.set(t.description.split('/')[0], t.description);
      for (let i = 0; i < w.frames.length; i++) collect(w.frames[i], seen);
    } catch {}
  };
  const drop = () => {
    if (stream) stream.close();
    stream = null;
    sent = '';
  };
  const reload = () => {
    drop();
    loading = true;
    if (!frame) return location.reload();
    performance.clearResourceTimings();
    frame.addEventListener('load', () => { loading = false; }, { once: true });
    // Reloading the frame keeps the page a link led to; a viewer of the browser allows only a new src.
    if (frame.contentDocument) frame.contentWindow.location.reload();
    else frame.src = frame.src;
  };
  setInterval(() => {
    // A browser opens few connections per host, so a hidden tab gives its one back.
    if (loading || document.hidden) return drop();
    const seen = new Map();
    collect(window, seen);
    // The server refuses more than 256 files and long request lines.
    let query = '', count = 0;
    for (const d of seen.values()) {
      const part = (query ? '&' : '?') + 'f=' + encodeURIComponent(d);
      if (++count > 256 || query.length + part.length > 16000) break;
      query += part;
    }
    if (!query || query === sent) return;
    drop();
    sent = query;
    stream = new EventSource(location.origin + '/.preview/events' + query);
    stream.onmessage = reload;
    stream.onerror = drop;
  }, 500);
})();
