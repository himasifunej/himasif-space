// The public site's one script (#136). Loaded in <head>, before anything
// is drawn: a visit to the landing that is meant for the web app goes on
// to it at once, and the chosen theme is set before the first paint.
(function () {
  var l = location, d = document, root = d.documentElement;
  if (l.pathname === "/") {
    // Links into the app keep their page in the fragment, which the
    // server never sees: /t/… and /r/… (as "/#/tugas/…"), invitations
    // and password recovery from email ("/#/undangan?token=…"), old
    // bookmarks. /app is the same web app; it signs in when it must.
    if (/^#\//.test(l.hash)) { l.replace("/app" + l.search + l.hash); return; }
    try {
      // Space installed on a phone's home screen opens "/": without a
      // session, that is the sign-in, as it always was.
      if (matchMedia("(display-mode: standalone)").matches) { l.replace("/masuk"); return; }
    } catch (e) {}
  }
  var key = "space.site-theme";
  try { var t = localStorage.getItem(key); if (t === "light" || t === "dark") root.dataset.theme = t; } catch (e) {}

  function dark() {
    var t = root.dataset.theme;
    return t ? t === "dark" : matchMedia("(prefers-color-scheme: dark)").matches;
  }

  d.addEventListener("click", function (e) {
    var b = e.target.closest && e.target.closest("[data-theme-toggle]");
    if (!b) return;
    var next = dark() ? "light" : "dark";
    root.dataset.theme = next;
    try { localStorage.setItem(key, next); } catch (e2) {}
    labelTheme();
  });

  function labelTheme() {
    d.querySelectorAll("[data-theme-toggle]").forEach(function (b) {
      b.setAttribute("aria-label", dark() ? "Pakai tema terang" : "Pakai tema gelap");
    });
  }

  d.addEventListener("DOMContentLoaded", function () {
    labelTheme();
    cycle();
    palette();
  });

  // Ace's island in the hero says one line after another.
  function cycle() {
    var spans = d.querySelectorAll(".cyc span");
    if (!spans.length) return;
    var i = 0;
    spans[0].classList.add("on");
    if (matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    setInterval(function () {
      spans[i].classList.remove("on");
      i = (i + 1) % spans.length;
      spans[i].classList.add("on");
    }, 3200);
  }

  // The docs' palette: Ctrl K (or /), type, arrows, Enter.
  function palette() {
    var dlg = d.getElementById("pal");
    if (!dlg || !dlg.showModal) return;
    var q = dlg.querySelector("input"), items = [].slice.call(dlg.querySelectorAll(".pal-list a")),
      empty = dlg.querySelector(".pal-empty"), sel = -1;
    var list = dlg.querySelector(".pal-list");
    function shown() { return [].slice.call(list.querySelectorAll("li:not([hidden]) a")); }
    // Titles that match rank first: a page named "Medhum" before pages that only mention it.
    function rank(a, q) {
      var t = a.firstChild.nodeValue.toLowerCase();
      return t === q ? 0 : t.indexOf(q) === 0 ? 1 : t.indexOf(q) > -1 ? 2 : 3;
    }
    function pick(n) {
      var s = shown();
      items.forEach(function (a) { a.classList.remove("sel"); a.removeAttribute("aria-selected"); });
      if (!s.length) { sel = -1; return; }
      sel = (n + s.length) % s.length;
      s[sel].classList.add("sel");
      s[sel].setAttribute("aria-selected", "true");
      s[sel].scrollIntoView({ block: "nearest" });
    }
    function open(e) {
      if (e) e.preventDefault();
      q.value = "";
      filter();
      dlg.showModal();
      q.focus();
    }
    function filter() {
      var words = q.value.toLowerCase().split(/\s+/).filter(Boolean), n = 0;
      items.forEach(function (a) {
        var k = a.getAttribute("data-k");
        var hit = words.every(function (w) { return k.indexOf(w) > -1; });
        a.parentNode.hidden = !hit;
        if (hit) n++;
      });
      var whole = words.join(" ");
      items.slice().sort(function (a, b) {
        return whole ? rank(a, whole) - rank(b, whole) || items.indexOf(a) - items.indexOf(b) : items.indexOf(a) - items.indexOf(b);
      }).forEach(function (a) { list.appendChild(a.parentNode); });
      empty.hidden = n > 0;
      pick(0);
    }
    q.addEventListener("input", filter);
    q.addEventListener("keydown", function (e) {
      if (e.key === "ArrowDown") { e.preventDefault(); pick(sel + 1); }
      else if (e.key === "ArrowUp") { e.preventDefault(); pick(sel - 1); }
      else if (e.key === "Enter") { var s = shown()[sel]; if (s) { e.preventDefault(); l.href = s.href; } }
    });
    dlg.addEventListener("click", function (e) { if (e.target === dlg) dlg.close(); });
    d.querySelectorAll("[data-pal]").forEach(function (a) { a.addEventListener("click", open); });
    d.addEventListener("keydown", function (e) {
      var typing = /INPUT|TEXTAREA|SELECT/.test((e.target.tagName || "")) || e.target.isContentEditable;
      if (((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k") || (e.key === "/" && !typing)) {
        if (!dlg.open) open(e); else { e.preventDefault(); dlg.close(); }
      }
    });
  }
})();
