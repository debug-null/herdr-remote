const e = new URL(window.__HERDR_ENTRY__ || "/builds/0.28.0-582-cf242076ead17c3c/index.html", location);
  e.search = location.search;
  e.hash = location.hash;
  location.replace(e);
