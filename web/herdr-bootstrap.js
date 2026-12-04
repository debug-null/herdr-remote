const e = new URL(window.__HERDR_ENTRY__ || "/builds/0.28.0-570-44244d4d06f0285d/index.html", location);
  e.search = location.search;
  e.hash = location.hash;
  location.replace(e);
