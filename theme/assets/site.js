// Portfolio theme script. No dependencies. Every feature checks that the
// markup it needs exists, so removing a block from site.yaml is safe.
(() => {
  const $ = (s, r = document) => r.querySelector(s);
  const $$ = (s, r = document) => [...r.querySelectorAll(s)];
  const root = document.documentElement;
  const calm = matchMedia("(prefers-reduced-motion: reduce)").matches;
  const use = (id, cls = "ic") => (id ? `<svg class="${cls}" aria-hidden="true"><use href="#${id}"/></svg>` : "");
  const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c]);

  // ---------------------------------------------------------------- toast
  const toastEl = $(".toast");
  let toastTimer;
  function toast(msg, icon = "i-ui-check") {
    if (!toastEl) return;
    toastEl.classList.remove("bad");
    toastEl.innerHTML = use(icon) + esc(msg);
    toastEl.classList.add("show");
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => toastEl.classList.remove("show"), 2200);
  }
  async function copy(text) {
    try {
      await navigator.clipboard.writeText(text);
      toast("Copied " + text);
    } catch {
      toast("Could not copy. The address is " + text);
    }
  }
  $$("[data-copy]").forEach((b) => b.addEventListener("click", () => copy(b.dataset.copy)));

  // ---------------------------------------------------------------- theme
  function setTheme(t) {
    root.dataset.theme = t;
    // Own key: other pages on the same address may have stored a "theme" of their own.
    try { localStorage.setItem("site-theme", t); } catch {}
    window.dispatchEvent(new Event("themechange"));
  }
  const flipTheme = () => setTheme(root.dataset.theme === "dark" ? "light" : "dark");
  $$("[data-theme-toggle]").forEach((b) => b.addEventListener("click", flipTheme));

  // ------------------------------------------------- header, menu, progress
  const top = $(".top");
  const navLinks = $$(".nav a");
  const targets = navLinks.map((a) => $(a.getAttribute("href"))).filter(Boolean);
  function onScroll() {
    const y = scrollY;
    top?.classList.toggle("scrolled", y > 8);
    const max = document.documentElement.scrollHeight - innerHeight;
    top?.style.setProperty("--p", max > 0 ? Math.min(1, y / max).toFixed(4) : 0);
    let current = null;
    const line = y + innerHeight * 0.35;
    for (const t of targets) if (t.offsetTop <= line) current = t;
    if (max > 0 && y >= max - 2 && targets.length) current = targets[targets.length - 1];
    navLinks.forEach((a) => a.classList.toggle("on", !!current && a.getAttribute("href") === "#" + current.id));
  }
  addEventListener("scroll", onScroll, { passive: true });
  addEventListener("resize", onScroll);
  onScroll();

  const menuBtn = $("[data-menu]");
  const closeMenu = () => { top?.classList.remove("menu-open"); menuBtn?.setAttribute("aria-expanded", "false"); };
  menuBtn?.addEventListener("click", () => {
    const open = top.classList.toggle("menu-open");
    menuBtn.setAttribute("aria-expanded", String(open));
  });
  navLinks.forEach((a) => a.addEventListener("click", closeMenu));

  // -------------------------------------------------------------- reveal
  const counted = new WeakSet();
  function countUp(el) {
    if (counted.has(el)) return;
    counted.add(el);
    const end = parseFloat(el.dataset.count);
    const decimals = (el.dataset.count.split(".")[1] || "").length;
    if (calm || !isFinite(end)) return;
    const t0 = performance.now(), dur = 1100;
    const tick = (now) => {
      const k = Math.min(1, (now - t0) / dur);
      el.textContent = (end * (1 - Math.pow(1 - k, 3))).toFixed(decimals);
      if (k < 1) requestAnimationFrame(tick); else el.textContent = el.dataset.count;
    };
    requestAnimationFrame(tick);
  }
  const seen = (el) => { el.classList.add("in"); $$("[data-count]", el).forEach(countUp); };
  if ("IntersectionObserver" in window && !calm) {
    const io = new IntersectionObserver((entries) => {
      for (const e of entries) if (e.isIntersecting) { seen(e.target); io.unobserve(e.target); }
    }, { rootMargin: "0px 0px -8% 0px", threshold: 0.08 });
    $$(".reveal").forEach((el) => io.observe(el));
  } else {
    $$(".reveal").forEach(seen);
  }

  // --------------------------------------------------------------- clock
  const clocks = $$("time[data-tz]");
  function tickClock() {
    for (const el of clocks) {
      try {
        const parts = new Intl.DateTimeFormat("en-GB", { timeZone: el.dataset.tz, hour: "2-digit", minute: "2-digit", timeZoneName: "short" }).formatToParts(new Date());
        const get = (t) => parts.find((p) => p.type === t)?.value || "";
        el.textContent = `${get("hour")}:${get("minute")} ${get("timeZoneName")}`;
      } catch { el.textContent = el.dataset.tz; }
    }
  }
  if (clocks.length) { tickClock(); setInterval(tickClock, 20000); }

  // ------------------------------------------------------------ terminal
  const term = $("[data-term]");
  if (term) {
    const body = $(".term-body", term);
    const steps = $$(".t-step", term).map((s) => {
      const typed = $(".t-typed", s);
      return { cmd: $(".t-cmd", s), typed, text: typed.textContent, outs: $$(".t-out", s) };
    });
    const idle = $(".t-idle", term);
    let run = 0;
    const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
    async function play() {
      const me = ++run;
      body.style.minHeight = body.offsetHeight + "px";
      for (const s of steps) { s.cmd.classList.add("t-hide"); s.typed.textContent = ""; s.outs.forEach((o) => o.classList.add("t-hide")); }
      idle.classList.add("t-hide");
      await sleep(450);
      for (const s of steps) {
        if (me !== run) return;
        s.cmd.classList.remove("t-hide");
        s.cmd.classList.add("t-typing");
        for (const ch of s.text) {
          if (me !== run) return;
          s.typed.textContent += ch;
          await sleep(ch === " " ? 46 : 16 + Math.random() * 30);
        }
        await sleep(260);
        s.cmd.classList.remove("t-typing");
        for (const o of s.outs) {
          if (me !== run) return;
          o.classList.remove("t-hide");
          await sleep(55);
        }
        await sleep(420);
      }
      idle.classList.remove("t-hide");
    }
    if (!calm) {
      const io = new IntersectionObserver((e) => { if (e[0].isIntersecting) { io.disconnect(); play(); } }, { threshold: 0.3 });
      io.observe(term);
      $("[data-term-replay]", term)?.addEventListener("click", play);
    }
  }

  // --------------------------------------------------- background canvas
  // Dots on a grid, with a few packets that travel along the grid lines.
  const cv = $(".hero-bg");
  if (cv && root.dataset.bg !== "none") {
    const ctx = cv.getContext("2d");
    const CELL = 34, TRAIL = 46;
    let W = 0, H = 0, cols = 0, rows = 0, accent = "#3ecf8e", dot = "#444", raf = 0, visible = true;
    const mouse = { x: -999, y: -999 };
    const packets = [];
    const dirs = [[1, 0], [-1, 0], [0, 1], [0, -1]];

    function readColors() {
      // A probe gives the resolved colour, whatever syntax the theme used.
      const probe = document.createElement("i");
      probe.style.cssText = "position:absolute;visibility:hidden";
      document.body.appendChild(probe);
      const read = (name, fallback) => {
        probe.style.color = `var(${name})`;
        return getComputedStyle(probe).color || fallback;
      };
      accent = read("--accent-text", accent);
      dot = read("--muted", dot);
      probe.remove();
    }
    function spawn(p = {}) {
      p.d = dirs[(Math.random() * 4) | 0];
      p.gx = (Math.random() * cols) | 0;
      p.gy = (Math.random() * rows) | 0;
      if (p.d[0] === 1) p.gx = 0; else if (p.d[0] === -1) p.gx = cols; else if (p.d[1] === 1) p.gy = 0; else p.gy = rows;
      p.t = 0;
      p.speed = 0.035 + Math.random() * 0.04;
      p.trail = [];
      return p;
    }
    function resize() {
      const dpr = Math.min(devicePixelRatio || 1, 2);
      W = cv.clientWidth; H = cv.clientHeight;
      cv.width = W * dpr; cv.height = H * dpr;
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      cols = Math.ceil(W / CELL); rows = Math.ceil(H / CELL);
      const want = root.dataset.bg === "packets" && !calm ? Math.max(6, Math.round((W * H) / 90000)) : 0;
      packets.length = Math.min(packets.length, want);
      while (packets.length < want) {
        const p = spawn();
        p.gx = (Math.random() * cols) | 0; p.gy = (Math.random() * rows) | 0;
        packets.push(p);
      }
      draw();
    }
    function draw() {
      ctx.clearRect(0, 0, W, H);
      ctx.fillStyle = dot;
      for (let gx = 0; gx <= cols; gx++) {
        for (let gy = 0; gy <= rows; gy++) {
          const x = gx * CELL, y = gy * CELL;
          const dist = Math.hypot(x - mouse.x, y - mouse.y);
          const near = Math.max(0, 1 - dist / 170);
          ctx.globalAlpha = 0.28 + near * 0.7;
          const r = 1 + near * 1.2;
          ctx.fillRect(x - r / 2, y - r / 2, r, r);
        }
      }
      ctx.lineCap = "round";
      for (const p of packets) {
        const tr = p.trail;
        for (let i = 1; i < tr.length; i++) {
          ctx.globalAlpha = (i / tr.length) * 0.5;
          ctx.strokeStyle = accent;
          ctx.lineWidth = 1.4;
          ctx.beginPath(); ctx.moveTo(tr[i - 1][0], tr[i - 1][1]); ctx.lineTo(tr[i][0], tr[i][1]); ctx.stroke();
        }
        if (tr.length) {
          const [x, y] = tr[tr.length - 1];
          ctx.globalAlpha = 1; ctx.fillStyle = accent;
          ctx.shadowColor = accent; ctx.shadowBlur = 10;
          ctx.fillRect(x - 1.6, y - 1.6, 3.2, 3.2);
          ctx.shadowBlur = 0;
        }
      }
      ctx.globalAlpha = 1;
    }
    function step() {
      for (const p of packets) {
        p.t += p.speed;
        if (p.t >= 1) {
          p.t -= 1; p.gx += p.d[0]; p.gy += p.d[1];
          if (p.gx < -1 || p.gy < -1 || p.gx > cols + 1 || p.gy > rows + 1) { spawn(p); continue; }
          if (Math.random() < 0.28) {
            const turn = p.d[0] ? [[0, 1], [0, -1]] : [[1, 0], [-1, 0]];
            p.d = turn[(Math.random() * 2) | 0];
          }
        }
        p.trail.push([(p.gx + p.d[0] * p.t) * CELL, (p.gy + p.d[1] * p.t) * CELL]);
        if (p.trail.length > TRAIL) p.trail.shift();
      }
      draw();
      raf = visible && packets.length ? requestAnimationFrame(step) : 0;
    }
    const start = () => { if (!raf && packets.length && visible) raf = requestAnimationFrame(step); };
    readColors(); resize(); start();
    addEventListener("resize", () => { resize(); start(); });
    addEventListener("themechange", () => { readColors(); draw(); });
    new IntersectionObserver((e) => { visible = e[0].isIntersecting && !document.hidden; start(); }).observe(cv);
    document.addEventListener("visibilitychange", () => { visible = !document.hidden; start(); });
    const hero = cv.parentElement;
    hero.addEventListener("pointermove", (e) => {
      const r = cv.getBoundingClientRect();
      mouse.x = e.clientX - r.left; mouse.y = e.clientY - r.top;
      if (!raf) draw();
    });
    hero.addEventListener("pointerleave", () => { mouse.x = mouse.y = -999; if (!raf) draw(); });
  }

  // ------------------------------------------------- pointer light on cards
  $$(".glow").forEach((el) => el.addEventListener("pointermove", (e) => {
    const r = el.getBoundingClientRect();
    el.style.setProperty("--mx", e.clientX - r.left + "px");
    el.style.setProperty("--my", e.clientY - r.top + "px");
  }));

  // -------------------------------------------------------------- dialogs
  $$("[data-modal]").forEach((b) => b.addEventListener("click", () => $("#" + b.dataset.modal)?.showModal()));
  $$("dialog").forEach((d) => d.addEventListener("click", (e) => { if (e.target === d) d.close(); }));

  // ----------------------------------------------------------------- tabs
  $$("[data-tabs]").forEach((box) => {
    const tabs = $$('[role="tab"]', box);
    const pick = (t, focus) => {
      tabs.forEach((x) => {
        const on = x === t;
        x.setAttribute("aria-selected", String(on));
        x.tabIndex = on ? 0 : -1;
        $("#" + x.getAttribute("aria-controls")).hidden = !on;
      });
      if (focus) t.focus();
    };
    tabs.forEach((t, i) => {
      t.addEventListener("click", () => pick(t));
      t.addEventListener("keydown", (e) => {
        const k = { ArrowRight: 1, ArrowLeft: -1 }[e.key];
        if (k) { e.preventDefault(); pick(tabs[(i + k + tabs.length) % tabs.length], true); }
      });
    });
  });

  // --------------------------------------------------------- GitHub stars
  $$("[data-stars]").forEach(async (el) => {
    const repo = el.dataset.stars, min = +el.dataset.min || 0, key = "stars:" + repo;
    let n = null;
    try {
      const c = JSON.parse(sessionStorage.getItem(key) || "null");
      if (c && Date.now() - c.t < 36e5) n = c.n;
    } catch {}
    if (n === null) {
      try {
        const r = await fetch("https://api.github.com/repos/" + repo, { headers: { Accept: "application/vnd.github+json" } });
        if (!r.ok) return;
        n = (await r.json()).stargazers_count;
        try { sessionStorage.setItem(key, JSON.stringify({ n, t: Date.now() })); } catch {}
      } catch { return; }
    }
    if (typeof n !== "number" || n < min) return;
    $("b", el).textContent = n >= 1000 ? (n / 1000).toFixed(1).replace(/\.0$/, "") + "k" : n;
    el.hidden = false;
  });

  // ------------------------------------------------------ command palette
  const pal = $("#palette");
  const dataEl = $("#palette-data");
  if (pal && dataEl) {
    let items = [];
    try { items = JSON.parse(dataEl.textContent) || []; } catch {}
    const input = $("input", pal), list = $(".pal-list", pal);
    let shown = [], active = 0;

    function render() {
      const q = input.value.trim().toLowerCase();
      shown = items.filter((it) => !q || (it.l + " " + (it.h || "") + " " + it.g).toLowerCase().includes(q));
      active = Math.min(active, Math.max(0, shown.length - 1));
      if (!shown.length) { list.innerHTML = `<li class="pal-empty">Nothing matches "${esc(input.value)}"</li>`; return; }
      let html = "", group = "";
      shown.forEach((it, i) => {
        if (it.g !== group) { group = it.g; html += `<li class="pal-group" role="presentation">${esc(group)}</li>`; }
        html += `<li class="pal-item" role="option" data-i="${i}" aria-selected="${i === active}">${use(it.i)}<span>${esc(it.l)}</span>${it.h ? `<small>${esc(it.h)}</small>` : ""}</li>`;
      });
      list.innerHTML = html;
      $('[aria-selected="true"]', list)?.scrollIntoView({ block: "nearest" });
    }
    function runItem(it) {
      if (!it) return;
      pal.close();
      if (it.a === "theme") flipTheme();
      else if (it.c) copy(it.c);
      else if (it.u?.startsWith("#")) $(it.u)?.scrollIntoView({ behavior: calm ? "auto" : "smooth" });
      else if (/^https?:/.test(it.u)) window.open(it.u, "_blank", "noopener");
      else if (it.u) location.href = it.u;
    }
    function open() {
      if (pal.open) return;
      input.value = ""; active = 0; render();
      pal.showModal(); input.focus();
    }
    input.addEventListener("input", () => { active = 0; render(); });
    input.addEventListener("keydown", (e) => {
      if (e.key === "ArrowDown" || e.key === "ArrowUp") {
        e.preventDefault();
        active = (active + (e.key === "ArrowDown" ? 1 : -1) + shown.length) % Math.max(1, shown.length);
        render();
      } else if (e.key === "Enter") { e.preventDefault(); runItem(shown[active]); }
    });
    list.addEventListener("click", (e) => { const li = e.target.closest(".pal-item"); if (li) runItem(shown[+li.dataset.i]); });
    list.addEventListener("pointermove", (e) => {
      const li = e.target.closest(".pal-item");
      if (li && +li.dataset.i !== active) { active = +li.dataset.i; $$(".pal-item", list).forEach((x) => x.setAttribute("aria-selected", String(+x.dataset.i === active))); }
    });
    $$("[data-palette-open]").forEach((b) => b.addEventListener("click", open));
    addEventListener("keydown", (e) => {
      const typing = /^(INPUT|TEXTAREA|SELECT)$/.test(document.activeElement?.tagName || "");
      if ((e.key === "k" && (e.metaKey || e.ctrlKey)) || (e.key === "/" && !typing)) { e.preventDefault(); open(); }
    });
    if (/Mac|iPhone|iPad/.test(navigator.platform)) $$("[data-palette-open] kbd").forEach((k) => (k.textContent = "⌘ K"));
  }
})();
