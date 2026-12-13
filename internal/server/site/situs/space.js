// The public site's one script (#136, design D of #138). Loaded in
// <head>, before anything is drawn: a visit to the landing that is meant
// for the web app goes on to it at once. The rest waits for the page:
// things arriving as they scroll in, the stories, the nav's Ace, Ctrl K,
// and in the docs, pages fetched behind a skeleton instead of reloaded.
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
  var rm = false;
  try { rm = matchMedia("(prefers-reduced-motion: reduce)").matches; } catch (e) {}
  root.classList.add("js");
  if (rm) root.classList.add("rm");
  d.addEventListener("DOMContentLoaded", start);

  function q(s, r) { return Array.prototype.slice.call((r || d).querySelectorAll(s)); }
  function clamp(v, a, b) { return v < a ? a : v > b ? b : v; }
  function topOf(el) { var y = 0; while (el) { y += el.offsetTop; el = el.offsetParent; } return y; }
  function mob() { return innerWidth <= 760; }
  function esc(s) { return String(s).replace(/[&<>"]/g, function (c) { return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]; }); }
  function later(fn, ms) { return setTimeout(fn, rm ? 0 : ms); }

  function start() {
    var docs = d.body.classList.contains("docs");
    var M = {}, reveals = [], pxs = [], stories = [], secs = [], big = [], rail = q(".rail a,.mrail a");
    var foot = d.getElementById("kaki"), comb = d.querySelector(".f1-comb"), combCells = [];
    var aceN = d.getElementById("ace-nav"), say = null, sayT = 0, lastSay = "";
    try { say = JSON.parse(aceN.getAttribute("data-say")); } catch (e) {}

    // What the page holds; again after the docs swap their article.
    function scan() {
      reveals = q("[data-r]").filter(function (el) { return !el._in; });
      pxs = q("[data-px]");
      stories = q("[data-story]");
      secs = q("[data-sec]").concat(q(".dcontent .prose h2[id]"));
      big = q(".bighex");
      big.forEach(function (b) {
        if (b._p) return;
        var p = b.querySelector("polygon"), L = p.getTotalLength ? p.getTotalLength() : 1400;
        p.style.strokeDasharray = L; p.style.strokeDashoffset = rm ? 0 : L; b._p = p; b._L = L;
      });
      q(".dcontent .prose h2[id]").forEach(function (h) {
        if (h.querySelector(".anchor")) return;
        var a = d.createElement("a"); a.className = "anchor"; a.href = "#" + h.id; a.setAttribute("data-to", h.id);
        a.setAttribute("aria-label", "Tautan ke bagian ini"); a.textContent = "#"; h.appendChild(a);
      });
    }
    function measure() {
      M.vh = innerHeight;
      M.r = reveals.map(topOf);
      M.px = pxs.map(function (el) { return topOf(el) + el.offsetHeight / 2; });
      M.s = stories.map(function (el) { return [topOf(el), el.offsetHeight]; });
      M.sec = secs.map(topOf);
      M.big = big.map(function (b) { return topOf(b) + b.getBoundingClientRect().height / 2; });
      M.max = d.documentElement.scrollHeight - M.vh;
      if (foot) { M.foot = topOf(foot); M.footH = foot.offsetHeight; }
      drawComb();
    }

    // F1: a band of cells behind the closing call, lit as the footer comes in.
    function drawComb() {
      if (!comb) return;
      var W = comb.clientWidth || comb.parentNode.clientWidth, H = comb.clientHeight || comb.parentNode.clientHeight, r = mob() ? 12 : 16, w = Math.sqrt(3) * r;
      if (!W || (comb._w === W && comb._h === H)) return;
      comb._w = W; comb._h = H;
      var rows = Math.floor(H / (1.5 * r)) + 2, cols = Math.floor(W / w) + 2, cells = [];
      for (var row = 0; row < rows; row++) for (var col = 0; col < cols; col++) {
        var x = col * w + (row % 2 ? w / 2 : 0), y = row * 1.5 * r;
        cells.push([(x / W) * 0.6 + (row / rows) * 0.15, x, y]);
      }
      cells.sort(function (a, b) { return a[0] - b[0]; });
      comb.setAttribute("viewBox", "0 0 " + W + " " + H);
      comb.innerHTML = cells.map(function (c) {
        var p = [];
        for (var k = 0; k < 6; k++) { var a = Math.PI / 180 * (60 * k - 90); p.push((c[1] + (r - 1.5) * Math.cos(a)).toFixed(1) + "," + (c[2] + (r - 1.5) * Math.sin(a)).toFixed(1)); }
        return '<polygon points="' + p.join(" ") + '"/>';
      }).join("");
      combCells = q("polygon", comb); frame.lit = -1;
    }

    // Ace in the nav says one short line when the section changes, then folds back to its eyes.
    function aceSay(k, hold) {
      if (!say || !say[k] || say[k] === lastSay) return;
      var m = aceN.querySelector(".ace-msg"); m.textContent = say[k]; lastSay = say[k];
      aceN.classList.add("talk"); clearTimeout(sayT);
      if (!hold) sayT = setTimeout(function () { aceN.classList.remove("talk"); }, 2800);
    }

    // Things that start when they arrive: counters, a list being ticked, the AI dialog, the bot.
    function arrived(el) {
      q("[data-count]", el).concat(el.hasAttribute("data-count") ? [el] : []).forEach(count);
      if (el.id === "hh" || el.querySelector("#hh")) tickList();
      if (el.hasAttribute("data-ai")) playAI();
      if (el.hasAttribute("data-wa")) playWA(el);
    }
    function count(el) {
      if (el._done) return; el._done = 1;
      var to = +el.getAttribute("data-count"), t0 = 0;
      if (rm) { el.textContent = to; return; }
      function step(t) { if (!t0) t0 = t; var k = clamp((t - t0) / 900, 0, 1); k = 1 - Math.pow(1 - k, 3); el.textContent = Math.round(to * k); if (k < 1) requestAnimationFrame(step); }
      el.textContent = 0; requestAnimationFrame(step);
    }
    function tickList() {
      q("#hh .hi:not(.ok)").forEach(function (it, i) {
        later(function () { it.classList.add("ok"); var n = d.getElementById("hh-n"); if (n) n.textContent = q("#hh .hi.ok").length; }, 500 + i * 650);
      });
    }
    function playWA(box) { q(".msg", box).forEach(function (m, i) { later(function () { m.classList.add("show"); }, 200 + i * 700); }); }

    // The Hubungkan AI dialog plays its own three steps once it is in view.
    var aiT = [];
    function playAI() {
      var g = d.getElementById("dlg"); if (!g) return;
      aiT.forEach(clearTimeout); aiT = [];
      function at(ms, fn) { aiT.push(setTimeout(fn, rm ? 0 : ms)); }
      var steps = q(".steps span", g), tiles = q(".ai", g), ok = g.querySelector(".iz-f .ok");
      function show(s) { g.setAttribute("data-s", s); steps.forEach(function (x, i) { x.className = i + 1 < s ? "done" : i + 1 === s ? "on" : ""; }); }
      tiles.forEach(function (t) { t.classList.remove("sel"); });
      if (rm) { show(3); tiles[0].classList.add("sel"); return; }
      show(1);
      at(700, function () { tiles[0].classList.add("sel"); });
      at(1500, function () { show(2); });
      at(2900, function () { if (ok) ok.classList.add("press"); });
      at(3150, function () { if (ok) ok.classList.remove("press"); show(3); });
    }

    // The story: progress through a tall section picks the panel.
    function onStep(s, i) {
      q("[data-step-i]", s).forEach(function (el) { el.classList.toggle("on", +el.getAttribute("data-step-i") === i); });
      q("[data-step-n]", s).forEach(function (n) { n.textContent = (i < 9 ? "0" : "") + (i + 1); });
      var views = (s.getAttribute("data-views") || "").split(","), panel = q("[data-step-i]", s)[i];
      q(".card.mv", s).forEach(function (c) { c.classList.remove("go"); });
      q(".tl.go", s).forEach(function (c) { c.classList.remove("done"); });
      if (!panel) return;
      if (views[i] === "board") q(".card.mv", panel).forEach(function (c) { later(function () { c.classList.add("go"); }, 700); });
      if (views[i] === "notulen") q(".tl.go", panel).forEach(function (c) { later(function () { c.classList.add("done"); }, 700); });
      if (views[i] === "wa") q(".v-wa", panel).forEach(function (w) { q(".msg", w).forEach(function (m) { m.classList.remove("show"); }); playWA(w); });
    }
    function story(s, p) {
      var tr = s.querySelector(".track"), view = s.querySelector(".track-view"); if (!tr) return;
      if (mob()) {
        var n = +s.getAttribute("data-story"), pn = tr.children[Math.min(n - 1, Math.floor(p * n))];
        tr.style.transform = "translate3d(" + -(pn ? pn.offsetLeft : 0) + "px,0,0)";
      } else tr.style.transform = "translate3d(" + (-p * (tr.scrollWidth - view.clientWidth)).toFixed(1) + "px,0,0)";
    }

    // Where the reader is: the nav's marker, the rail, the TOC, what Ace says.
    var ind = d.querySelector(".nl .ind");
    function spy(st) {
      var cur = "";
      secs.forEach(function (el, i) { if (M.sec[i] <= st + M.vh * 0.4) cur = el.getAttribute("data-sec") || el.id; });
      if (spy.cur === cur) return; spy.cur = cur;
      var on = null;
      q(".nl>a").forEach(function (a) { var hit = a.getAttribute("data-to") === cur; a.classList.toggle("on", hit); if (hit) on = a; });
      q(".nl .dd>button").forEach(function (b) { var hit = b.getAttribute("data-sec-of") === cur; b.classList.toggle("on", hit); if (hit) on = b; });
      if (ind) {
        if (on) { var box = on.closest(".dd") || on; ind.style.left = box.offsetLeft + "px"; ind.style.width = on.offsetWidth + "px"; ind.style.opacity = 1; }
        else ind.style.opacity = 0;
      }
      var hit = false;
      for (var i = rail.length - 1; i >= 0; i--) { var a = rail[i], o = a.getAttribute("data-to") === cur; if (o) hit = true; a.classList.toggle("on", o); a.classList.toggle("past", hit && !o); }
      q(".toc a,.mtoc a").forEach(function (a) { a.classList.toggle("on", a.getAttribute("data-to") === cur); });
      var ti = d.querySelector(".toc-ind"), ta = d.querySelector(".dtoc .toc a.on");
      if (ti) { if (ta) { ti.style.transform = "translateY(" + (ta.offsetTop + ta.offsetHeight / 2 - 6) + "px)"; ti.style.opacity = 1; } else ti.style.opacity = 0; }
      aceSay(cur);
    }

    var raf = 0;
    function frame() {
      raf = 0;
      var st = pageYOffset, vh = M.vh;
      reveals.forEach(function (el, i) {
        if (!el._in && M.r[i] < st + vh * 0.9) { el._in = 1; el.classList.add("in"); arrived(el); }
      });
      if (!rm) pxs.forEach(function (el, i) {
        var dd = (st + vh / 2 - M.px[i]) * +el.getAttribute("data-px");
        if (el.getAttribute("data-px-mode") === "tilt") { var t = clamp(dd / 40, 0, 10); el.style.transform = "perspective(1600px) rotateX(" + t.toFixed(2) + "deg) scale(" + (1 - t / 200).toFixed(4) + ")"; }
        else el.style.transform = mob() ? "" : "translate3d(0," + dd.toFixed(1) + "px,0)";
      });
      stories.forEach(function (s, i) {
        var p = clamp((st - M.s[i][0]) / Math.max(1, M.s[i][1] - vh), 0, 1), n = +s.getAttribute("data-story");
        s.style.setProperty("--p", p.toFixed(4));
        var idx = Math.min(n - 1, Math.floor(p * n));
        if (s._i !== idx) { s._i = idx; onStep(s, idx); }
        story(s, p);
      });
      if (!rm) big.forEach(function (b, i) {
        var k = (st + vh / 2 - M.big[i]) / vh, seen = clamp(1.25 - Math.abs(k) * 1.1, 0, 1);
        b._p.style.strokeDashoffset = (b._L * (1 - seen)).toFixed(1); b.style.transform = "rotate(" + (k * 10).toFixed(2) + "deg)";
      });
      root.style.setProperty("--prog", M.max > 0 ? (st / M.max).toFixed(4) : 0);
      spy(st);
      if (foot) {
        var fp = rm ? 1 : clamp((st + vh - M.foot) / Math.max(1, Math.min(vh * 0.8, M.footH)), 0, 1), n = Math.round(fp * combCells.length);
        if (n !== frame.lit) { frame.lit = n; combCells.forEach(function (c, i) { c.setAttribute("class", i < n ? (i % 7 === 3 ? "l h" : "l") : ""); }); }
      }
    }
    function kick() {
      if (!raf) raf = requestAnimationFrame(frame);
      if (aceN && !rm) {
        var dy = pageYOffset - (kick.l || 0); kick.l = pageYOffset;
        aceN.style.setProperty("--ey", (dy > 0 ? 1.5 : -1.5) + "px");
        clearTimeout(kick.t); kick.t = setTimeout(function () { aceN.style.setProperty("--ey", "0px"); }, 350);
      }
    }
    addEventListener("scroll", kick, { passive: true });

    // Links to a part of this page scroll to it, under the nav.
    function go(id) {
      var el = d.getElementById(id); if (!el) return;
      var off = !mob() ? 96 : docs ? 140 : 108;
      scrollTo({ top: Math.max(0, topOf(el) - off), behavior: rm ? "auto" : "smooth" });
      if (history.replaceState && id !== "top" && id !== "dtop") history.replaceState(history.state, "", "#" + id);
    }
    function closeAll(except) {
      q(".dd.open").forEach(function (x) { if (x !== except) { x.classList.remove("open"); x.querySelector("button").setAttribute("aria-expanded", "false"); } });
      if (!except) q(".sheet.open").forEach(function (s) { s.classList.remove("open"); var b = d.querySelector("[aria-controls=" + s.id + "]"); if (b) b.setAttribute("aria-expanded", "false"); });
    }
    function pickRole(r) {
      q(".rtab").forEach(function (t) { var on = t.getAttribute("data-role") === r; t.setAttribute("aria-selected", String(on)); t.tabIndex = on ? 0 : -1; });
      q(".rpanel").forEach(function (p) { p.hidden = p.getAttribute("data-role") !== r; });
    }

    d.addEventListener("click", function (e) {
      var t = e.target;
      var dd = t.closest(".dd>button");
      if (dd) { e.stopPropagation(); var box = dd.parentNode, open = !box.classList.contains("open"); closeAll(box); box.classList.toggle("open", open); dd.setAttribute("aria-expanded", String(open)); return; }
      var sh = t.closest("[data-sheet]");
      if (sh) { var s = d.getElementById(sh.getAttribute("aria-controls")), o = !s.classList.contains("open"); closeAll(); s.classList.toggle("open", o); sh.setAttribute("aria-expanded", String(o)); return; }
      if (t.closest("[data-palette]")) { e.preventDefault(); openPal(); return; }
      if (aceN && t.closest("#ace-nav")) { var g = aceN.getAttribute("data-go"); if (g === "palette") openPal(); else go(g); return; }
      var to = t.closest("[data-to]");
      if (to && d.getElementById(to.getAttribute("data-to"))) { e.preventDefault(); closeAll(); go(to.getAttribute("data-to")); var r = to.getAttribute("data-role"); if (r) pickRole(r); return; }
      var rt = t.closest(".rtab"); if (rt) { pickRole(rt.getAttribute("data-role")); return; }
      if (t.closest("[data-replay]")) { playAI(); return; }
      var tile = t.closest("#dlg .ai"); if (tile) { q("#dlg .ai").forEach(function (x) { x.classList.toggle("sel", x === tile); }); return; }
      if (docs && follow(e)) return;
      if (!t.closest(".ddm,.sheet")) closeAll();
    });
    d.addEventListener("keydown", function (e) {
      if (e.key === "Escape") closeAll();
      var rt = e.target.closest && e.target.closest(".rtab");
      if (rt) {
        var k = e.key === "ArrowDown" || e.key === "ArrowRight" ? 1 : e.key === "ArrowUp" || e.key === "ArrowLeft" ? -1 : 0;
        if (!k) return; e.preventDefault();
        var all = q(".rtab"), n = all[(all.indexOf(rt) + k + all.length) % all.length]; n.focus(); pickRole(n.getAttribute("data-role"));
      }
    });

    // Pulau Ace: the island you can open, and its tabs.
    q("[data-island]").forEach(function (isl) {
      var btn = isl.querySelector(".isl-btn");
      btn.addEventListener("click", function () { var o = !isl.classList.contains("open"); isl.classList.toggle("open", o); btn.setAttribute("aria-expanded", String(o)); });
      q(".isl-tabs button", isl).forEach(function (b) {
        b.addEventListener("click", function () {
          q(".isl-tabs button", isl).forEach(function (x) { x.setAttribute("aria-selected", String(x === b)); });
          q(".isl-w", isl).forEach(function (w) { w.hidden = w.getAttribute("data-w") !== b.getAttribute("data-w"); });
        });
      });
    });

    // The logos: the caption names the cell you point at.
    function showLogo(b) {
      var cap = b.closest(".lgs").querySelector(".lgcap");
      cap.innerHTML = "<b>" + esc(b.getAttribute("data-name")) + "</b><span>" + esc(b.getAttribute("data-desc")) + "</span>";
      q(".lgc").forEach(function (x) { x.classList.toggle("sel", x === b); });
    }
    q(".lgc").forEach(function (b) {
      b.addEventListener("mouseenter", function () { showLogo(b); });
      b.addEventListener("focus", function () { showLogo(b); });
      b.addEventListener("click", function () { showLogo(b); });
    });

    if (aceN) {
      aceN.addEventListener("mouseenter", function () { if (lastSay) { clearTimeout(sayT); aceN.classList.add("talk"); } });
      aceN.addEventListener("mouseleave", function () { clearTimeout(sayT); sayT = setTimeout(function () { aceN.classList.remove("talk"); }, 900); });
      setTimeout(function () { if (!lastSay) aceSay("hai"); }, 500);
    }

    // Ctrl K: search the docs (and, in the docs, this page's sections).
    var pal = d.getElementById("pal"), openPal = function () {};
    if (pal) (function () {
      var inp = pal.querySelector("input"), list = pal.querySelector(".pal-list"), items = [], sel = 0, shown = [], back = null;
      function render() {
        var v = inp.value.trim().toLowerCase(), html = "", g = null;
        // Titles that match come first: a page named "Medhum" before pages that only mention it.
        function rank(it) { var t = it.t.toLowerCase(); return t === v ? 0 : t.indexOf(v) === 0 ? 1 : t.indexOf(v) >= 0 ? 2 : 3; }
        shown = items.filter(function (it) { return !v || (it.t + " " + it.g + " " + (it.k || "")).toLowerCase().indexOf(v) >= 0; }); sel = 0;
        if (v) shown = shown.map(function (it, i) { return [rank(it), i, it]; }).sort(function (a, b) { return a[0] - b[0] || a[1] - b[1]; }).map(function (x) { return x[2]; });
        shown.forEach(function (it, i) {
          if (it.g !== g) { g = it.g; html += "<h6>" + esc(g) + "</h6>"; }
          var t = esc(it.t), k = v ? it.t.toLowerCase().indexOf(v) : -1;
          if (k >= 0) t = esc(it.t.slice(0, k)) + "<mark>" + esc(it.t.slice(k, k + v.length)) + "</mark>" + esc(it.t.slice(k + v.length));
          html += '<div class="pal-it" role="option" id="po-' + i + '" data-i="' + i + '" aria-selected="false"><i></i><span>' + t + "</span><small>" + (it.h.charAt(0) === "#" ? "di halaman ini" : esc(it.h)) + "</small></div>";
        });
        list.innerHTML = html || '<div class="pal-empty">Tidak ada yang cocok. Coba kata lain, misalnya "Pengingat".</div>';
        mark();
      }
      function mark() {
        inp.removeAttribute("aria-activedescendant");
        q(".pal-it", list).forEach(function (el) {
          var on = +el.getAttribute("data-i") === sel; el.setAttribute("aria-selected", String(on));
          if (!on) return;
          inp.setAttribute("aria-activedescendant", el.id);
          var t = el.offsetTop, b = t + el.offsetHeight;
          if (t < list.scrollTop) list.scrollTop = t - 30; else if (b > list.scrollTop + list.clientHeight) list.scrollTop = b - list.clientHeight + 6;
        });
      }
      function close() { pal.hidden = true; root.style.overflow = ""; if (back && back.focus) back.focus(); }
      function pick(i) {
        var it = shown[i]; if (!it) return; close();
        if (it.h.charAt(0) === "#") go(it.h.slice(1));
        else if (docs) open(it.h, true, it.t);
        else l.href = it.h;
      }
      openPal = function () {
        try { items = JSON.parse(pal.getAttribute("data-items")) || []; } catch (e) { items = []; }
        back = d.activeElement; closeAll(); pal.hidden = false; root.style.overflow = "hidden"; inp.value = ""; render(); inp.focus();
      };
      inp.addEventListener("input", render);
      inp.addEventListener("keydown", function (e) {
        if (e.key === "ArrowDown" || e.key === "ArrowUp") { e.preventDefault(); if (shown.length) { sel = (sel + (e.key === "ArrowDown" ? 1 : -1) + shown.length) % shown.length; mark(); } }
        else if (e.key === "Enter") { e.preventDefault(); pick(sel); }
        else if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); close(); }
        else if (e.key === "Tab") e.preventDefault();
      });
      list.addEventListener("click", function (e) { var it = e.target.closest(".pal-it"); if (it) pick(+it.getAttribute("data-i")); });
      list.addEventListener("mousemove", function (e) { var it = e.target.closest(".pal-it"); if (it && +it.getAttribute("data-i") !== sel) { sel = +it.getAttribute("data-i"); mark(); } });
      q("[data-pal-close]", pal).forEach(function (b) { b.addEventListener("click", close); });
      d.addEventListener("keydown", function (e) {
        if ((e.ctrlKey || e.metaKey) && (e.key === "k" || e.key === "K")) { e.preventDefault(); if (pal.hidden) openPal(); else close(); }
      });
    })();

    // Docs: another page is fetched while a skeleton stands in for it,
    // then the article, its TOC and the side list are swapped in place.
    var main = d.querySelector(".dmain"), live = d.getElementById("dlive"), here = l.pathname, busy = 0;
    function follow(e) {
      if (e.defaultPrevented || e.button || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return false;
      var a = e.target.closest("a[href]"); if (!a || a.target || a.hasAttribute("download")) return false;
      var u = new URL(a.href, l.href);
      if (u.origin !== l.origin || !/^\/docs(\/[^/]*)?$/.test(u.pathname)) return false;
      e.preventDefault(); closeAll();
      if (u.pathname === here) { if (u.hash) go(u.hash.slice(1)); else scrollTo({ top: 0 }); return true; }
      open(u.pathname + u.hash, true, a.textContent);
      return true;
    }
    function open(href, push, name) {
      var u = new URL(href, l.href);
      if (!main || !window.fetch || !window.DOMParser) { l.href = u.href; return; }
      var n = ++busy, t0 = Date.now(), toc = d.querySelector(".dtoc");
      name = (name || "").trim() || "halaman";
      main.classList.add("dm-load"); main.setAttribute("aria-busy", "true");
      if (toc) toc.classList.add("dm-swap");
      live.textContent = "Memuat " + name + "…";
      q(".dg a").forEach(function (x) { var on = x.getAttribute("href") === u.pathname; x.classList.toggle("on", on); if (on) x.setAttribute("aria-current", "page"); else x.removeAttribute("aria-current"); });
      scrollTo({ top: 0 });
      fetch(u.pathname, { headers: { Accept: "text/html" }, credentials: "same-origin" }).then(function (r) {
        if (!r.ok && r.status !== 404) throw new Error(r.status);
        return r.text();
      }).then(function (html) {
        // A skeleton that shows for a few milliseconds reads as a flicker: it stays a little.
        setTimeout(function () { if (n === busy) swap(new DOMParser().parseFromString(html, "text/html"), u, push); }, Math.max(0, 180 - (Date.now() - t0)));
      }).catch(function () { l.href = u.href; });
    }
    function swap(doc, u, push) {
      function take(sel, prop) { var a = d.querySelector(sel), b = doc.querySelector(sel); if (a && b) a[prop || "innerHTML"] = b[prop || "innerHTML"]; }
      take(".dcontent"); take(".dtoc"); take(".mtoc"); take(".dside nav"); take(".dsheet"); take(".dbar-t", "textContent");
      var pa = doc.getElementById("pal"); if (pal && pa) pal.setAttribute("data-items", pa.getAttribute("data-items"));
      d.title = doc.title;
      ["meta[name=description]", "link[rel=canonical]", "meta[property='og:title']", "meta[property='og:description']", "meta[property='og:url']"].forEach(function (s) {
        var a = d.head.querySelector(s), b = doc.head.querySelector(s); if (!a || !b) return;
        var at = a.hasAttribute("href") ? "href" : "content"; a.setAttribute(at, b.getAttribute(at));
      });
      if (push) history.pushState({ docs: 1 }, "", u.pathname + u.hash);
      here = u.pathname;
      main.classList.remove("dm-load"); main.removeAttribute("aria-busy");
      var toc = d.querySelector(".dtoc"); if (toc) toc.classList.remove("dm-swap");
      live.textContent = d.title.split(" · ")[0] + " dimuat.";
      spy.cur = null; lastSay = "";
      scan(); measure(); frame();
      if (u.hash) go(u.hash.slice(1)); else scrollTo({ top: 0 });
      var h1 = d.querySelector(".dcontent h1"); if (h1) { h1.tabIndex = -1; h1.focus({ preventScroll: true }); }
    }
    if (docs) addEventListener("popstate", function () { if (l.pathname !== here) open(l.pathname + l.hash, false, ""); });

    function all() { scan(); measure(); frame(); }
    addEventListener("resize", function () { if (comb) comb._w = 0; all(); });
    if (d.fonts && d.fonts.ready) d.fonts.ready.then(all);
    addEventListener("load", all);
    all();
  }
})();
