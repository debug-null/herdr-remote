const e = new URL(window.__HERDR_ENTRY__ || "/builds/0.28.0-571-7f44332b5b1d20a2/index.html", location);
  e.search = location.search;
  e.hash = location.hash;
  location.replace(e);
