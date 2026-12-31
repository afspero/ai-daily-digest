(() => {
  // 主题注册表：新增主题只需在 themes.css 加块并在此登记一行即可
  const THEME_GROUPS = [
    {
      group: "简洁风格（推荐）",
      items: [
        { id: "minimal", label: "☁️ 极简纯白" },
        { id: "mist", label: "🌫️ 雾灰极简" },
        { id: "ink", label: "📜 墨水屏极简" },
        { id: "graphite", label: "🌙 静谧暗灰" },
      ],
    },
    {
      group: "特色风格",
      items: [
        { id: "sage", label: "🌿 抹茶青瓷" },
        { id: "editorial", label: "📰 学术报刊" },
        { id: "swiss", label: "🎨 瑞士极简" },
        { id: "slate", label: "🌅 莫兰迪暮蓝" },
        { id: "linear", label: "⚡ Linear 深空" },
        { id: "vermilion", label: "🏮 朱砂宣纸" },
        { id: "sakura", label: "🌸 樱花日和" },
        { id: "terminal", label: "💻 琥珀终端" },
      ],
    },
  ];
  const VALID_THEMES = new Set(THEME_GROUPS.flatMap((g) => g.items.map((i) => i.id)));
  const DEFAULT_THEME = "minimal";
  const state = {
    manifest: null,
    meta: null,
    searchIndex: null,
    currentDate: null,
    currentDigest: null,
    track: "all",          // all | papers | industry | engineering | periodic
    periodKind: "weekly",  // weekly | monthly
    periodID: "",
    currentPeriod: null,
    paperParent: "ALL",    // 5 大一级主域
    paperSub: "ALL",       // 二级细分方向
    paperSignal: "ALL",    // ALL | resonance | code | must
    paperQuery: "",
    industryCat: "ALL",
    industrySource: "ALL", // ALL | resonance | builders | official | opensource | cn_media | global_sec
    industryQuery: "",
    showSources: false,

    // 默认不全部展开全量论文、全量情报与周期列表
    papersListOpen: false,
    industryListOpen: false,
    perPapersOpen: false,
    perIndOpen: false,
    expandedItems: new Set(), // 单独展开的条目 ID 集合
  };

  const $ = (sel) => document.querySelector(sel);
  const esc = (s) =>
    String(s ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");

  function initThemeSelector() {
    const sel = $("#theme-select");
    if (!sel) return;
    sel.innerHTML = THEME_GROUPS.map(
      (g) =>
        `<optgroup label="${esc(g.group)}">${g.items
          .map((t) => `<option value="${esc(t.id)}">${esc(t.label)}</option>`)
          .join("")}</optgroup>`
    ).join("");
    sel.addEventListener("change", (e) => applyTheme(e.target.value));
  }

  function applyTheme(theme) {
    if (!VALID_THEMES.has(theme)) theme = DEFAULT_THEME;
    document.documentElement.setAttribute("data-theme", theme);
    localStorage.setItem("digest-theme-v4", theme);
    const sel = $("#theme-select");
    if (sel) sel.value = theme;
  }

  async function fetchJSON(url) {
    const r = await fetch(url);
    if (!r.ok) throw new Error(`HTTP ${r.status}`);
    return r.json();
  }

  function isEngineeringItem(it) {
    return (
      it.tier === "opensource" ||
      it.tier === "official" ||
      it.tier === "builders" ||
      it.tier === "releases" ||
      it.tier === "security" ||
      it.category === "开源工具" ||
      it.category === "技术突破"
    );
  }

  async function initPresence() {
    const pill = $("#online-pill");
    const numEl = $("#online-count");
    if (!pill || !numEl) return;
    let sid = sessionStorage.getItem("dd_sid");
    if (!sid) {
      sid = Math.random().toString(36).slice(2) + Date.now().toString(36);
      sessionStorage.setItem("dd_sid", sid);
    }
    const beat = async () => {
      try {
        const resp = await fetch(`/api/online?sid=${encodeURIComponent(sid)}`, { cache: "no-store" });
        if (!resp.ok) return false;
        const data = await resp.json();
        if (typeof data.online === "number" && data.online > 0) {
          numEl.textContent = String(data.online);
          pill.classList.remove("hidden");
          return true;
        }
      } catch {
        return false;
      }
      return false;
    };
    if (await beat()) {
      setInterval(beat, 25000);
    }
  }

  function initGoatCounter(rawCode) {
    const code = String(rawCode || "")
      .trim()
      .replace(/^https?:\/\//, "")
      .replace(/\.goatcounter\.com.*$/i, "");
    if (!code || !/^[a-z0-9-]+$/i.test(code)) return;

    // 跳过本地调试地址，避免污染线上统计
    const host = location.hostname;
    const isLocal =
      location.protocol === "file:" ||
      /^(localhost|127\.|10\.|172\.(1[6-9]|2[0-9]|3[0-1])\.|192\.168\.|0\.0\.0\.0)/.test(host);

    if (!isLocal) {
      // 静默上报 GoatCounter 独立项目后台（来源、地区、每日趋势报表）
      const params = new URLSearchParams({
        p: location.pathname || "/",
        t: document.title || "",
        s: String(window.screen?.width || 0),
        rnd: Math.random().toString(36).slice(2, 8),
      });
      if (document.referrer) params.set("r", document.referrer);
      const img = new Image(1, 1);
      img.src = `https://${code}.goatcounter.com/count?${params.toString()}`;
    }
  }

  function showToast(msg) {
    const el = $("#toast-bar");
    if (!el) return;
    el.textContent = msg;
    el.classList.add("show");
    clearTimeout(window.__ddToastTimer);
    window.__ddToastTimer = setTimeout(() => el.classList.remove("show"), 2200);
  }

  async function switchTrack(track) {
    state.track = track;
    document.querySelectorAll(".tab-btn, .mobile-nav-btn").forEach((b) => {
      b.classList.toggle("active", b.dataset.track === track);
    });
    if (track === "periodic") {
      await ensurePeriodLoaded();
    }
    renderDigest();
    if (window.innerWidth <= 680) {
      window.scrollTo({ top: 0, behavior: "smooth" });
    }
  }

  let scrollTicking = false;
  function updateScrollProgressAndSpy() {
    const doc = document.documentElement;
    const max = doc.scrollHeight - doc.clientHeight;
    const pct = max > 0 ? Math.min(100, Math.max(0, (window.scrollY / max) * 100)) : 0;
    const bar = $("#read-progress-bar");
    if (bar) bar.style.width = `${pct.toFixed(1)}%`;

    const topBtn = $("#back-top-btn");
    if (topBtn) topBtn.classList.toggle("hidden", window.scrollY < 360);

    const links = Array.from(document.querySelectorAll("#toc-rail .toc-link"));
    if (!links.length) return;
    let activeHref = links[0].getAttribute("href");
    for (const a of links) {
      const id = (a.getAttribute("href") || "").slice(1);
      const sec = id ? document.getElementById(id) : null;
      if (sec && sec.getBoundingClientRect().top <= 125) {
        activeHref = `#${id}`;
      }
    }
    for (const a of links) {
      a.classList.toggle("active", a.getAttribute("href") === activeHref);
    }
  }

  function initScrollAndMobileControls() {
    window.addEventListener("scroll", () => {
      if (scrollTicking) return;
      scrollTicking = true;
      requestAnimationFrame(() => {
        updateScrollProgressAndSpy();
        scrollTicking = false;
      });
    }, { passive: true });

    $("#back-top-btn")?.addEventListener("click", () => {
      window.scrollTo({ top: 0, behavior: "smooth" });
    });

    $("#mobile-search-toggle")?.addEventListener("click", () => {
      const bar = $(".sticky-bar");
      if (!bar) return;
      bar.classList.toggle("mobile-search-open");
      if (bar.classList.contains("mobile-search-open")) {
        $("#search-input")?.focus();
      }
    });

    document.querySelectorAll(".mobile-nav-btn").forEach((btn) => {
      btn.addEventListener("click", () => switchTrack(btn.dataset.track));
    });
  }

  // ==================== 方案 E：3:4 竖版分享卡片生成器 ====================
  const SHARE_PRESETS = [
    { id: "auto", label: "🎨 跟随主题" },
    { id: "cloud", label: "☁️ 极简云白", bg1: "#f7f9fc", bg2: "#eef3ff", card: "#ffffff", text: "#1e293b", muted: "#526071", accent: "#3b6ef5", soft: "#eef3ff", border: "rgba(15,23,42,0.09)" },
    { id: "dark", label: "🌙 静谧暗灰", bg1: "#14171c", bg2: "#1d222c", card: "#1e222a", text: "#eef1f6", muted: "#9aa4b4", accent: "#82aaff", soft: "rgba(130,170,255,0.16)", border: "rgba(255,255,255,0.12)" },
    { id: "sage", label: "🌿 抹茶青瓷", bg1: "#edf4ef", bg2: "#e1efe6", card: "#fcfefd", text: "#1b2e23", muted: "#496354", accent: "#226b50", soft: "#e5f3eb", border: "rgba(34,107,80,0.14)" },
    { id: "sakura", label: "🌸 樱花日和", bg1: "#fdf4f6", bg2: "#fbe8ee", card: "#ffffff", text: "#2e1f27", muted: "#6c5260", accent: "#c53064", soft: "#fde8ef", border: "rgba(197,48,100,0.14)" },
  ];
  let shareState = { payload: null, preset: "auto" };

  function resolveSharePalette(presetId, isIndustry) {
    if (presetId !== "auto") {
      return SHARE_PRESETS.find((p) => p.id === presetId) || SHARE_PRESETS[1];
    }
    const cs = getComputedStyle(document.documentElement);
    const get = (k, fb) => (cs.getPropertyValue(k) || "").trim() || fb;
    const accent = isIndustry ? get("--ind-accent", "#d96b38") : get("--paper-accent", "#3b6ef5");
    const soft = isIndustry ? get("--ind-soft", "#fff2eb") : get("--paper-soft", "#eef3ff");
    const bg = get("--bg", "#f8f9fb");
    const card = get("--surface", "#ffffff");
    return {
      bg1: bg,
      bg2: soft.startsWith("#") ? soft : bg,
      card: card.startsWith("rgba") ? bg : card,
      text: get("--text", "#1e293b"),
      muted: get("--muted", "#526071"),
      accent,
      soft,
      border: get("--border", "rgba(15,23,42,0.1)"),
    };
  }

  function wrapCanvasLines(ctx, text, maxW) {
    const lines = [];
    for (const para of String(text || "").split(/\r?\n/)) {
      let line = "";
      for (const ch of para) {
        if (ctx.measureText(line + ch).width > maxW && line) {
          lines.push(line);
          line = ch;
        } else {
          line += ch;
        }
      }
      if (line) lines.push(line);
    }
    return lines;
  }

  function drawRoundedBox(ctx, x, y, w, h, r) {
    ctx.beginPath();
    ctx.moveTo(x + r, y);
    ctx.arcTo(x + w, y, x + w, y + h, r);
    ctx.arcTo(x + w, y + h, x, y + h, r);
    ctx.arcTo(x, y + h, x, y, r);
    ctx.arcTo(x, y, x + w, y, r);
    ctx.closePath();
  }

  function drawShareCardCanvas() {
    const canvas = $("#share-canvas");
    const p = shareState.payload;
    if (!canvas || !p) return;
    const ctx = canvas.getContext("2d");
    const W = canvas.width;
    const H = canvas.height;
    const st = resolveSharePalette(shareState.preset, p.isIndustry);

    const grad = ctx.createLinearGradient(0, 0, W, H);
    grad.addColorStop(0, st.bg1);
    grad.addColorStop(1, st.bg2);
    ctx.fillStyle = grad;
    ctx.fillRect(0, 0, W, H);

    ctx.save();
    drawRoundedBox(ctx, 44, 50, W - 88, H - 100, 34);
    ctx.fillStyle = st.card;
    ctx.shadowColor = "rgba(15,23,42,0.10)";
    ctx.shadowBlur = 30;
    ctx.shadowOffsetY = 12;
    ctx.fill();
    ctx.restore();

    drawRoundedBox(ctx, 44, 50, W - 88, H - 100, 34);
    ctx.strokeStyle = st.border;
    ctx.lineWidth = 2;
    ctx.stroke();

    const fontSans = "-apple-system, 'PingFang SC', 'Microsoft YaHei', sans-serif";
    ctx.font = `600 21px ${fontSans}`;
    const pillText = `${(state.meta?.badge || "AI DAILY DIGEST")} · ${p.date || ""}`;
    const pw = Math.min(W - 180, ctx.measureText(pillText).width + 40);
    drawRoundedBox(ctx, 86, 102, pw, 44, 22);
    ctx.fillStyle = st.soft;
    ctx.fill();
    ctx.fillStyle = st.accent;
    ctx.fillText(pillText, 106, 132);

    ctx.font = `600 23px ${fontSans}`;
    ctx.fillStyle = st.muted;
    ctx.fillText(p.kicker || "", 86, 196);

    ctx.font = `700 40px ${fontSans}`;
    ctx.fillStyle = st.text;
    let y = 264;
    for (const line of wrapCanvasLines(ctx, p.title, W - 172).slice(0, 4)) {
      ctx.fillText(line, 86, y);
      y += 56;
    }

    if (p.body) {
      y += 14;
      ctx.font = `400 26px ${fontSans}`;
      ctx.fillStyle = st.muted;
      for (const line of wrapCanvasLines(ctx, p.body, W - 172).slice(0, 6)) {
        ctx.fillText(line, 86, y);
        y += 42;
      }
    }

    if (p.note) {
      y += 22;
      ctx.font = `500 24px ${fontSans}`;
      const noteLines = wrapCanvasLines(ctx, p.note, W - 216).slice(0, 4);
      const boxH = noteLines.length * 40 + 42;
      if (y + boxH < H - 176) {
        drawRoundedBox(ctx, 86, y, W - 172, boxH, 20);
        ctx.fillStyle = st.soft;
        ctx.fill();
        ctx.fillStyle = st.text;
        let ny = y + 44;
        for (const line of noteLines) {
          ctx.fillText(line, 108, ny);
          ny += 40;
        }
      }
    }

    ctx.beginPath();
    ctx.moveTo(86, H - 148);
    ctx.lineTo(W - 86, H - 148);
    ctx.strokeStyle = st.border;
    ctx.lineWidth = 2;
    ctx.stroke();

    ctx.font = `600 23px ${fontSans}`;
    ctx.fillStyle = st.text;
    ctx.fillText(`${state.meta?.title || "每日 AI 论文与行业日报"}`, 86, H - 104);

    const displayURL = location.hostname && !/^(localhost|127\.)/.test(location.hostname)
      ? `${location.host}${location.pathname}`
      : "afspero.github.io/ai-daily-digest/";
    ctx.font = "500 20px ui-monospace, Menlo, Consolas, monospace";
    ctx.fillStyle = st.accent;
    ctx.fillText(displayURL, 86, H - 72);
  }

  function renderShareStyleButtons() {
    const row = $("#share-styles-row");
    if (!row) return;
    row.innerHTML = SHARE_PRESETS.map(
      (s) => `<button class="pill sub ${shareState.preset === s.id ? "active" : ""}" data-share-preset="${s.id}">${esc(s.label)}</button>`
    ).join("");
    row.querySelectorAll("[data-share-preset]").forEach((btn) => {
      btn.addEventListener("click", () => {
        shareState.preset = btn.dataset.sharePreset;
        renderShareStyleButtons();
        drawShareCardCanvas();
      });
    });
  }

  function openShareModal(payload) {
    shareState.payload = payload;
    const modal = $("#share-modal");
    if (!modal) return;
    modal.classList.remove("hidden");
    renderShareStyleButtons();
    drawShareCardCanvas();
  }

  function closeShareModal() {
    $("#share-modal")?.classList.add("hidden");
  }

  function initShareModal() {
    $("#share-close-btn")?.addEventListener("click", closeShareModal);
    $("#share-modal")?.addEventListener("click", (e) => {
      if (e.target.id === "share-modal") closeShareModal();
    });
    $("#share-download-btn")?.addEventListener("click", () => {
      const canvas = $("#share-canvas");
      if (!canvas) return;
      const a = document.createElement("a");
      a.download = `ai-daily-${shareState.payload?.id || "card"}-${shareState.payload?.date || "digest"}.png`;
      a.href = canvas.toDataURL("image/png");
      a.click();
      showToast("📸 已下载高清 3:4 分享卡片 PNG");
    });
    window.addEventListener("keydown", (e) => {
      if (e.key === "Escape") closeShareModal();
    });
  }

  function copyDailyMarkdown() {
    const d = state.currentDigest;
    if (!d) return;
    const lines = [
      `# ${state.meta?.title || "每日 AI 论文与行业日报"}（${d.date} ${d.weekday || ""}）`,
      "",
    ];
    if (d.paper_overview) lines.push("## 📚 今日论文主线", d.paper_overview, "");
    if (d.industry_take) lines.push("## ⚡ 30 秒行业主线", d.industry_take, "");
    if ((d.paper_must_reads || []).length) {
      lines.push("## 🌟 今日必读论文");
      for (const p of d.paper_must_reads.slice(0, 5)) {
        lines.push(`- **[${p.id}] ${p.title_zh || p.title}**（${p.sub_direction || p.direction}）：${p.takeaway || p.method || ""}`);
      }
      lines.push("");
    }
    if ((d.industry_top_picks || []).length) {
      lines.push("## 🏆 今日重磅情报");
      for (const it of d.industry_top_picks.slice(0, 5)) {
        lines.push(`- **[${it.id}] ${it.headline}**（${it.category}）：${it.editor_note || it.one_liner || ""}`);
      }
      lines.push("");
    }
    const url = location.href.split("#")[0];
    lines.push(`在线阅读：${url}`);
    navigator.clipboard?.writeText(lines.join("\n")).then(
      () => showToast("📋 已复制今日精华 Markdown"),
      () => showToast("复制失败，请手动选中复制")
    );
  }

  async function init() {
    initThemeSelector();
    applyTheme(localStorage.getItem("digest-theme-v4") || DEFAULT_THEME);
    initPresence();
    initScrollAndMobileControls();
    initShareModal();

    document.querySelectorAll(".tab-btn").forEach((btn) => {
      btn.addEventListener("click", () => switchTrack(btn.dataset.track));
    });

    $("#toggle-sources-btn").addEventListener("click", () => {
      state.showSources = !state.showSources;
      renderSourcesPanel();
    });

    $("#date-select").addEventListener("change", (e) => {
      location.hash = `#/${e.target.value}`;
    });

    $("#search-input").addEventListener("input", onSearchInput);
    window.addEventListener("hashchange", onHashChange);
    window.addEventListener("keydown", (e) => {
      if (e.key === "/" && !["INPUT", "TEXTAREA", "SELECT"].includes(document.activeElement?.tagName)) {
        const target = $("#ind-inline-search") || $("#paper-inline-search") || $("#search-input");
        if (target) {
          e.preventDefault();
          target.focus();
        }
      }
    });

    try {
      const [meta, manifest] = await Promise.all([
        fetchJSON("data/site_meta.json"),
        fetchJSON("data/manifest.json"),
      ]);
      state.meta = meta;
      state.manifest = manifest;

      $("#site-badge").textContent = meta.badge || "AI DAILY DIGEST";
      $("#site-title").textContent = meta.title || "每日 AI 论文与行业日报";
      $("#site-subtitle").textContent = meta.subtitle || "";
      document.title = meta.title || document.title;
      if (meta.author_url) {
        const repoBtn = $("#repo-link-btn");
        if (repoBtn) repoBtn.href = meta.author_url;
        const footerRepo = $("#footer-repo-link");
        if (footerRepo) {
          footerRepo.href = meta.author_url;
          footerRepo.textContent = `开源仓库：${meta.author_url.replace(/^https?:\/\//, "")} ↗`;
        }
      }
      initGoatCounter(meta.goatcounter_code);

      $("#date-select").innerHTML = (manifest.days || [])
        .map((d) => `<option value="${esc(d.date)}">${esc(d.date)} ${esc(d.weekday)} (论${d.paper_count}/行${d.industry_count})</option>`)
        .join("");

      const hashPeriod = parseHashPeriodic();
      if (hashPeriod) {
        state.track = "periodic";
        state.periodKind = hashPeriod.kind;
        state.periodID = hashPeriod.id;
        document.querySelectorAll(".tab-btn, .mobile-nav-btn").forEach((b) => b.classList.toggle("active", b.dataset.track === "periodic"));
        await ensurePeriodLoaded();
      }
      const targetDate = parseHashDate() || manifest.latest_date;
      if (targetDate) await loadDay(targetDate);
      else $("#digest-root").innerHTML = `<div class="loading">暂无日报数据，请先运行采集与构建命令。</div>`;
    } catch (err) {
      $("#digest-root").innerHTML = `<div class="loading">加载失败：${esc(err.message)}</div>`;
    }
  }

  function parseHashDate() {
    const m = location.hash.match(/^#\/(\d{4}-\d{2}-\d{2})/);
    return m ? m[1] : null;
  }

  function parseHashPeriodic() {
    const m = location.hash.match(/^#\/periodic\/(weekly|monthly)\/([^/?#]+)/);
    return m ? { kind: m[1], id: m[2] } : null;
  }

  async function ensurePeriodLoaded() {
    const list = (state.periodKind === "monthly" ? state.manifest?.monthly : state.manifest?.weekly) || [];
    if (!list.length) {
      // 如果当前类型没有存档，自动切到另一种有存档的类型
      const altKind = state.periodKind === "monthly" ? "weekly" : "monthly";
      const altList = (altKind === "monthly" ? state.manifest?.monthly : state.manifest?.weekly) || [];
      if (altList.length) {
        state.periodKind = altKind;
        state.periodID = altList[0].period_id;
      } else {
        state.currentPeriod = null;
        return;
      }
    } else if (!list.some((x) => x.period_id === state.periodID)) {
      state.periodID = list[0].period_id;
    }
    try {
      state.currentPeriod = await fetchJSON(`data/${state.periodKind}/${state.periodID}.json`);
    } catch {
      state.currentPeriod = null;
    }
  }

  async function onHashChange() {
    const hp = parseHashPeriodic();
    if (hp) {
      state.track = "periodic";
      state.periodKind = hp.kind;
      state.periodID = hp.id;
      document.querySelectorAll(".tab-btn, .mobile-nav-btn").forEach((b) => b.classList.toggle("active", b.dataset.track === "periodic"));
      await ensurePeriodLoaded();
      renderDigest();
      return;
    }
    const d = parseHashDate();
    if (d && d !== state.currentDate) await loadDay(d);
  }

  async function loadDay(date) {
    state.currentDate = date;
    state.paperParent = "ALL";
    state.paperSub = "ALL";
    state.paperSignal = "ALL";
    state.paperQuery = "";
    state.industryCat = "ALL";
    state.industrySource = "ALL";
    state.industryQuery = "";
    state.papersListOpen = false;
    state.industryListOpen = false;
    state.expandedItems = new Set();
    $("#date-select").value = date;
    $("#digest-root").innerHTML = `<div class="loading">正在加载 ${esc(date)} 双轨日报…</div>`;
    try {
      state.currentDigest = await fetchJSON(`data/daily/${date}.json`);
      renderSourcesPanel();
      renderDigest();
    } catch (err) {
      $("#digest-root").innerHTML = `<div class="loading">无法加载 ${esc(date)}：${esc(err.message)}</div>`;
    }
  }

  function renderSourcesPanel() {
    const panel = $("#sources-panel");
    const btn = $("#toggle-sources-btn");
    btn.classList.toggle("active", state.showSources);
    if (!state.showSources || !state.currentDigest) {
      panel.classList.add("hidden");
      return;
    }
    const list = state.currentDigest.sources_telemetry || [];
    const papers = list.filter((s) => s.track === "paper");
    const ind = list.filter((s) => s.track !== "paper");

    const renderGroup = (title, arr) => `
      <div style="font-size:12.5px;font-weight:700;margin:12px 0 4px;">${title} (${arr.length})</div>
      <div class="sources-grid">
        ${arr
          .map((s) => {
            const dotCls = s.status === "ok" ? "ok" : s.status === "error" ? "error" : "cached";
            return `<div class="source-pill" title="${esc(s.note || s.status)}">
              <span><span class="dot ${dotCls}"></span>${esc(s.source_name)}</span>
              <span class="id-chip">${s.status === "error" ? "异常" : `${s.article_count}条`}</span>
            </div>`;
          })
          .join("")}
      </div>
    `;

    panel.classList.remove("hidden");
    panel.innerHTML = `
      <div style="display:flex;justify-content:space-between;align-items:center;gap:10px;">
        <strong>📡 本期信息来源与实时连通（${state.currentDigest.ok_sources}/${state.currentDigest.total_sources}）</strong>
        <button class="ctrl-btn" id="close-sources-btn">收起</button>
      </div>
      ${renderGroup("📚 论文轨信源", papers)}
      ${renderGroup("⚡ 行业与工程轨信源", ind)}
    `;
    $("#close-sources-btn").addEventListener("click", () => {
      state.showSources = false;
      renderSourcesPanel();
    });
  }

  function renderTOC() {
    const rail = $("#toc-rail");
    if (!rail || !state.currentDigest) return;
    const links = [];
    if (state.track === "all") links.push({ id: "sec-briefing", text: "今日双轨主线" });
    if (state.track === "all" || state.track === "papers") {
      links.push({ id: "sec-papers", text: "📚 论文日报" });
      links.push({ id: "sec-paper-must", text: "· 必读论文" });
      links.push({ id: "sec-paper-trends", text: "· 学术趋势" });
      links.push({ id: "sec-paper-all", text: "· 全量论文按需展开" });
    }
    if (state.track === "all" || state.track === "industry") {
      links.push({ id: "sec-industry", text: "⚡ 行业日报", ind: true });
      links.push({ id: "sec-ind-top", text: "· 重磅 Top Picks", ind: true });
      links.push({ id: "sec-ind-trends", text: "· 行业趋势", ind: true });
      links.push({ id: "sec-ind-all", text: "· 全量情报按需展开", ind: true });
    }
    if (state.track === "engineering") links.push({ id: "sec-eng", text: "🛠️ 工程与开源" });
    if (state.track === "periodic") {
      links.push({ id: "sec-periodic", text: "🗓️ 周期复盘总评" });
      links.push({ id: "sec-per-trends", text: "· 宏观趋势复盘" });
      links.push({ id: "sec-per-papers", text: "· 周期 Top 论文" });
      links.push({ id: "sec-per-ind", text: "· 周期关键行业", ind: true });
    }
    rail.innerHTML = `
      <div class="toc-title">本期导航</div>
      ${links.map((l) => `<a class="toc-link ${l.ind ? "ind" : ""}" href="#${l.id}">${esc(l.text)}</a>`).join("")}
    `;
  }

  function renderDigest() {
    const d = state.currentDigest;
    if (!d) return;

    $("#edition-pill").textContent = `${d.date} ${d.weekday || ""} · ${d.curated_by || ""}`;

    const readMins = Math.max(2, Math.round((d.papers || []).length * 0.1 + (d.industry_items || []).length * 0.05));
    const parts = [];
    parts.push(`
      <div class="stats-inline">
        <span>⏱️ 约 <strong>${readMins}</strong> 分钟速览</span>
        <span>·</span>
        <span>📚 精选论文 <strong>${(d.papers || []).length}</strong> / 原始 ${d.paper_stats?.raw_articles || 0}（共振 ${d.paper_stats?.multi_source_clusters || 0}）</span>
        <span>·</span>
        <span>⚡ 行业情报 <strong>${(d.industry_items || []).length}</strong> / 原始 ${d.industry_stats?.raw_articles || 0}（共振 ${d.industry_stats?.multi_source_clusters || 0}）</span>
        <span>·</span>
        <span class="stats-link" id="inline-sources-trigger">📡 连通 <strong>${d.ok_sources}/${d.total_sources}</strong> 源</span>
        <div class="briefing-actions">
          <button class="share-chip-btn" id="copy-daily-md-btn" title="复制今日双轨精华 Markdown">📋 复制摘要</button>
          <button class="share-chip-btn" data-share-mainline="1" title="生成今日主线 3:4 分享图">📸 分享图</button>
        </div>
      </div>
    `);

    if (state.track === "all" && (d.paper_overview || d.industry_take)) {
      parts.push(`
        <section class="briefing-grid" id="sec-briefing" aria-label="今日双轨主线速览">
          ${d.paper_overview ? `
            <div class="briefing-card">
              <div class="briefing-kicker-row">
                <div class="briefing-kicker">📚 PAPER DAILY · 今日论文主线</div>
              </div>
              <p class="briefing-text">${esc(d.paper_overview)}</p>
            </div>
          ` : ""}
          ${d.industry_take ? `
            <div class="briefing-card industry">
              <div class="briefing-kicker-row">
                <div class="briefing-kicker">⚡ INDUSTRY DAILY · 30 秒行业主线</div>
              </div>
              <p class="briefing-text">${esc(d.industry_take)}</p>
            </div>
          ` : ""}
        </section>
      `);
    }

    if (state.track === "all" || state.track === "papers") {
      parts.push(renderPapersSection(d, state.track === "papers"));
    }
    if (state.track === "all" || state.track === "industry") {
      parts.push(renderIndustrySection(d, state.track === "industry"));
    }
    if (state.track === "engineering") {
      parts.push(renderEngineeringSection(d));
    }
    if (state.track === "periodic") {
      parts.push(renderPeriodicSection());
    }

    $("#digest-root").innerHTML = parts.join("");
    $("#footer-meta").textContent = `更新时间：${d.update_time || ""} · 共存档 ${state.manifest?.total_days || 0} 期 · 引擎：${d.curated_by || ""}`;
    renderTOC();
    bindInteractiveEvents();
    requestAnimationFrame(updateScrollProgressAndSpy);
  }

  function matchIndustrySourceGroup(it, group) {
    if (group === "ALL") return true;
    if (group === "resonance") return (it.resonance_count || 1) >= 2;
    const sources = it.sources && it.sources.length ? it.sources : [{ source_id: "", tier: it.tier || "", name: it.primary_source || "" }];
    const hasTier = (tiers) => sources.some((s) => tiers.includes(s.tier));
    const hasIDPrefix = (prefixes) => sources.some((s) => prefixes.some((pf) => (s.source_id || "").startsWith(pf)));
    switch (group) {
      case "builders":
        return hasTier(["builders"]) || hasIDPrefix(["builders-", "rss-simonw", "rss-raschka", "rss-interconnects", "rss-lilianweng"]);
      case "official":
        return hasTier(["official", "papers"]) || hasIDPrefix(["rss-openai", "rss-deepmind", "rss-google", "rss-ms-", "rss-bair", "rss-pytorch", "rss-nvidia", "rss-github-blog", "rss-hf-blog", "ainav-baai"]);
      case "opensource":
        return hasTier(["opensource", "releases"]) || hasIDPrefix(["hot-github", "hot-hn", "ainav-hellogithub", "rss-lobsters", "rel-"]);
      case "cn_media":
        return hasIDPrefix(["ainav-", "rss-qbitai", "rss-36kr", "rss-ithome", "rss-geekpark", "rss-infoq", "rss-sspai", "rss-oschina"]);
      case "global_sec":
        return hasTier(["security"]) || hasIDPrefix(["sec-", "news-"]);
      default:
        return true;
    }
  }

  function renderPapersSection(d, showOverview) {
    const papers = d.papers || [];
    const parentOrder = ["ALL", ...(d.paper_directions || [])].filter(
      (dir) => dir === "ALL" || papers.some((p) => p.direction === dir)
    );
    const parentFiltered = state.paperParent === "ALL" ? papers : papers.filter((p) => p.direction === state.paperParent);
    const subSet = new Set();
    for (const p of parentFiltered) {
      if (p.sub_direction) subSet.add(p.sub_direction);
    }
    const subList = Array.from(subSet);
    const pq = state.paperQuery.trim().toLowerCase();
    const finalPapers = parentFiltered.filter((p) => {
      if (state.paperSub !== "ALL" && p.sub_direction !== state.paperSub) return false;
      if (state.paperSignal === "resonance" && (p.resonance_count || 1) < 2) return false;
      if (state.paperSignal === "code" && !p.code_url) return false;
      if (state.paperSignal === "must" && (p.rating || 0) < 5 && !p.is_must_read) return false;
      if (pq && !`${p.id} ${p.title} ${p.title_zh} ${p.direction} ${p.sub_direction} ${p.problem} ${p.method} ${p.primary_source}`.toLowerCase().includes(pq)) return false;
      return true;
    });

    const titleMap = {};
    for (const p of papers) titleMap[p.id] = p.title_zh || p.title;

    const signalButtons = [
      { id: "ALL", label: "全部来源" },
      { id: "resonance", label: "🔥 多源共振" },
      { id: "code", label: "💻 含开源代码" },
      { id: "must", label: "🌟 5★必读" },
    ];

    return `
      <section class="section-block" id="sec-papers">
        <div class="section-head">
          <h2>📚 论文日报 · Paper Daily</h2>
          <span class="section-count">${papers.length} PAPERS</span>
        </div>
        ${showOverview && d.paper_overview ? `
          <div class="briefing-card" style="margin-bottom:18px;">
            <div class="briefing-kicker">今日论文主线</div>
            <p class="briefing-text">${esc(d.paper_overview)}</p>
          </div>
        ` : ""}

        ${(d.paper_must_reads || []).length ? `
          <div class="subhead" id="sec-paper-must">🌟 今日必读论文（Must-Read）</div>
          <div class="grid-2">${d.paper_must_reads.map((p) => renderPaperCard(p, true)).join("")}</div>
        ` : ""}

        ${(d.paper_trends || []).length ? `
          <div class="subhead" id="sec-paper-trends">🔬 学术趋势观察</div>
          <div class="insight-grid">${d.paper_trends.map((t, i) => renderInsight(t, i, false, titleMap)).join("")}</div>
        ` : ""}

        <div class="subhead-row" id="sec-paper-all">
          <div class="subhead">📄 全量分类论文账本</div>
          <span class="subhead-count">当前匹配 ${finalPapers.length} / ${papers.length} 篇</span>
        </div>
        <div class="domain-filter-box">
          <div class="filter-row">
            ${parentOrder
              .map((dir) => {
                const cnt = dir === "ALL" ? papers.length : papers.filter((p) => p.direction === dir).length;
                const isActive = state.paperParent === dir;
                return `<button class="pill ${isActive ? "active" : ""}" data-paper-parent="${esc(dir)}">${dir === "ALL" ? `全部 (${cnt})` : `${esc(dir)} (${cnt})`}</button>`;
              })
              .join("")}
          </div>
          ${subList.length > 0 ? `
            <div class="sub-filter-row">
              <span class="filter-label">细分方向</span>
              <button class="pill sub ${state.paperSub === "ALL" ? "active" : ""}" data-paper-sub="ALL">全部细分 (${parentFiltered.length})</button>
              ${subList
                .map((sub) => {
                  const cnt = parentFiltered.filter((p) => p.sub_direction === sub).length;
                  return `<button class="pill sub ${state.paperSub === sub ? "active" : ""}" data-paper-sub="${esc(sub)}">${esc(sub)} (${cnt})</button>`;
                })
                .join("")}
            </div>
          ` : ""}
          <div class="sub-filter-row">
            ${signalButtons
              .map((sb) => `<button class="pill sub ${state.paperSignal === sb.id ? "active" : ""}" data-paper-signal="${esc(sb.id)}">${esc(sb.label)}</button>`)
              .join("")}
            <input id="paper-inline-search" class="inline-filter-input" type="search" value="${esc(state.paperQuery)}" placeholder="筛选当日论文标题、方法、方向…" />
          </div>
        </div>

        ${
          !state.papersListOpen
            ? `<div class="collapse-banner" id="open-papers-list">
                <span>📚 已收起 <strong>${finalPapers.length}</strong> 篇论文 —— 点击此处展开目录，或点击上方任意领域/信源标签直接浏览</span>
                <span class="mini-action-btn">展开目录 ▾</span>
              </div>`
            : `
              <div class="list-actions-bar">
                <span>当前显示 <strong>${finalPapers.length}</strong> 篇论文（点击任意标题展开完整痛点/方法/结论）</span>
                <div style="display:flex;gap:6px;">
                  <button class="mini-action-btn" id="expand-all-papers">全部展开详情</button>
                  <button class="mini-action-btn" id="collapse-all-papers">收起详情</button>
                  <button class="mini-action-btn" id="hide-papers-list">收起列表 ▴</button>
                </div>
              </div>
              <div class="acc-list">
                ${finalPapers.length ? finalPapers.map(renderPaperAccordionRow).join("") : `<div style="padding:18px;color:var(--subtle);font-size:13px;">当前筛选条件下无匹配论文。</div>`}
              </div>
            `
        }
      </section>
    `;
  }

  function renderPaperAccordionRow(p) {
    const isOpen = state.expandedItems.has(p.id);
    const stars = "★".repeat(Math.max(1, Math.min(5, p.rating || 4)));
    return `
      <article class="acc-row ${isOpen ? "open" : ""}" id="item-${esc(p.id)}">
        <div class="acc-summary" data-toggle-item="${esc(p.id)}">
          <div class="acc-left">
            <span class="tag">${esc(p.direction)}</span>
            ${p.sub_direction ? `<span class="tag sub">${esc(p.sub_direction)}</span>` : ""}
            <span class="id-chip">[${esc(p.id)}]</span>
            ${p.digest_date ? `<span class="id-chip">${esc(p.digest_date)}</span>` : ""}
            <span class="acc-title">${esc(p.title_zh || p.title)}</span>
            <span class="stars">${stars}</span>
            ${p.resonance_count > 1 ? `<span class="tag hot">🔥${p.resonance_count}源</span>` : ""}
            ${p.code_url ? `<span class="tag code">Code</span>` : ""}
          </div>
          <span class="acc-chevron">▾</span>
        </div>
        ${
          isOpen
            ? `<div class="acc-body">
                ${p.title && p.title !== p.title_zh ? `<div class="card-orig" style="margin-top:10px;">${esc(p.title)}</div>` : ""}
                <div class="paper-matrix">
                  ${p.problem ? `<div class="matrix-cell"><div class="matrix-label">核心痛点</div>${esc(p.problem)}</div>` : ""}
                  ${p.method ? `<div class="matrix-cell"><div class="matrix-label">方法创新</div>${esc(p.method)}</div>` : ""}
                  ${p.key_result ? `<div class="matrix-cell" style="grid-column:1 / -1;"><div class="matrix-label">关键实验结论</div>${esc(p.key_result)}</div>` : ""}
                  ${p.takeaway ? `<div class="matrix-cell takeaway"><div class="matrix-label">💡 研究与工程启发</div>${esc(p.takeaway)}</div>` : ""}
                </div>
                <div class="card-meta" style="margin-top:10px;margin-bottom:0;">
                  <a class="tag" href="${esc(p.primary_url)}" target="_blank" rel="noopener">📄 阅读 arXiv 原文 ↗</a>
                  ${p.code_url ? `<a class="tag code" href="${esc(p.code_url)}" target="_blank" rel="noopener">💻 开源代码 ↗</a>` : ""}
                  <button class="share-chip-btn" data-share-paper="${esc(p.id)}" title="生成论文 3:4 分享图">📸 分享图</button>
                  ${(p.authors || []).length ? `<span>作者：${esc(p.authors.join(", "))}</span>` : ""}
                </div>
              </div>`
            : ""
        }
      </article>
    `;
  }

  function renderPaperCard(p, isHighlight) {
    const stars = "★".repeat(Math.max(1, Math.min(5, p.rating || 4)));
    return `
      <article class="card ${isHighlight ? "must-read" : ""}">
        <div class="card-meta-row">
          <div class="card-meta">
            <span class="tag">${esc(p.direction)}</span>
            ${p.sub_direction ? `<span class="tag sub">${esc(p.sub_direction)}</span>` : ""}
            <span class="stars">${stars}</span>
            ${p.resonance_count > 1 ? `<span class="tag hot">🔥${p.resonance_count}源</span>` : ""}
          </div>
          <button class="share-chip-btn" data-share-paper="${esc(p.id)}" title="生成论文 3:4 分享图">📸</button>
        </div>
        <h3 class="card-title"><a href="${esc(p.primary_url)}" target="_blank" rel="noopener">${esc(p.title_zh || p.title)}</a></h3>
        ${p.title && p.title !== p.title_zh ? `<div class="card-orig">${esc(p.title)}</div>` : ""}
        <div class="paper-matrix">
          ${p.problem ? `<div class="matrix-cell"><div class="matrix-label">核心痛点</div>${esc(p.problem)}</div>` : ""}
          ${p.method ? `<div class="matrix-cell"><div class="matrix-label">方法创新</div>${esc(p.method)}</div>` : ""}
          ${p.key_result ? `<div class="matrix-cell" style="grid-column:1 / -1;"><div class="matrix-label">关键实验结论</div>${esc(p.key_result)}</div>` : ""}
          ${p.takeaway ? `<div class="matrix-cell takeaway"><div class="matrix-label">💡 研究与工程启发</div>${esc(p.takeaway)}</div>` : ""}
        </div>
        <div class="card-footer-meta">
          <span>[${esc(p.id)}]${(p.authors || []).length ? ` · ${esc(p.authors.slice(0, 2).join(", "))}` : ""}</span>
          <div class="card-footer-links">
            ${p.code_url ? `<a class="tag code" href="${esc(p.code_url)}" target="_blank" rel="noopener">💻 Code ↗</a>` : ""}
            <a class="tag" href="${esc(p.primary_url)}" target="_blank" rel="noopener">阅读原文 ↗</a>
          </div>
        </div>
      </article>
    `;
  }

  function renderIndustrySection(d, showTake) {
    const items = d.industry_items || [];
    const cats = ["ALL", ...(d.industry_categories || [])].filter(
      (cat) => cat === "ALL" || items.some((it) => it.category === cat)
    );
    const iq = state.industryQuery.trim().toLowerCase();
    const filtered = items.filter((it) => {
      if (state.industryCat !== "ALL" && it.category !== state.industryCat) return false;
      if (!matchIndustrySourceGroup(it, state.industrySource)) return false;
      if (iq && !`${it.id} ${it.headline} ${it.one_liner} ${it.editor_note} ${it.category} ${it.primary_source}`.toLowerCase().includes(iq)) return false;
      return true;
    });
    const titleMap = {};
    for (const it of items) titleMap[it.id] = it.headline;

    const sourceGroups = [
      { id: "ALL", label: "全部信源" },
      { id: "resonance", label: "🔥 多源共振" },
      { id: "builders", label: "👨‍💻 X建设者·专栏" },
      { id: "official", label: "🏛️ 实验室·官方" },
      { id: "opensource", label: "💻 GitHub·HN开源" },
      { id: "cn_media", label: "📰 中文科技媒体" },
      { id: "global_sec", label: "🛡️ 安全·海外媒体" },
    ];

    return `
      <section class="section-block" id="sec-industry">
        <div class="section-head industry">
          <h2>⚡ 行业日报 · Industry Daily</h2>
          <span class="section-count">${items.length} ITEMS</span>
        </div>
        ${showTake && d.industry_take ? `
          <div class="briefing-card industry" style="margin-bottom:18px;">
            <div class="briefing-kicker">30 秒行业主线判断</div>
            <p class="briefing-text">${esc(d.industry_take)}</p>
          </div>
        ` : ""}

        ${(d.industry_top_picks || []).length ? `
          <div class="subhead" id="sec-ind-top">🏆 今日重磅 Top Picks</div>
          <div class="grid-2">${d.industry_top_picks.map(renderTopPickCard).join("")}</div>
        ` : ""}

        ${(d.industry_insights || []).length ? `
          <div class="subhead" id="sec-ind-trends">🔭 行业趋势判断</div>
          <div class="insight-grid">${d.industry_insights.map((t, i) => renderInsight(t, i, true, titleMap)).join("")}</div>
        ` : ""}

        <div class="subhead-row" id="sec-ind-all">
          <div class="subhead">🗞️ 全量分类情报账本</div>
          <span class="subhead-count">当前匹配 ${filtered.length} / ${items.length} 条</span>
        </div>
        <div class="domain-filter-box">
          <div class="filter-row">
            ${cats
              .map((cat) => {
                const cnt = cat === "ALL" ? items.length : items.filter((it) => it.category === cat).length;
                const isActive = state.industryCat === cat;
                return `<button class="pill industry ${isActive ? "active" : ""}" data-ind-cat="${esc(cat)}">${cat === "ALL" ? `全部 (${cnt})` : `${esc(cat)} (${cnt})`}</button>`;
              })
              .join("")}
          </div>
          <div class="sub-filter-row">
            ${sourceGroups
              .map((sg) => {
                const cnt = sg.id === "ALL" ? items.length : items.filter((it) => matchIndustrySourceGroup(it, sg.id)).length;
                if (sg.id !== "ALL" && cnt === 0) return "";
                const label = sg.id === "ALL" ? sg.label : `${sg.label} (${cnt})`;
                return `<button class="pill src ${state.industrySource === sg.id ? "active" : ""}" data-ind-src="${esc(sg.id)}">${esc(label)}</button>`;
              })
              .join("")}
            <input id="ind-inline-search" class="inline-filter-input" type="search" value="${esc(state.industryQuery)}" placeholder="筛选当日模型、框架、公司、关键词（按 / 聚焦）…" />
          </div>
        </div>

        ${
          !state.industryListOpen
            ? `<div class="collapse-banner" id="open-industry-list">
                <span>🗞️ 已收起 <strong>${filtered.length}</strong> 条行业情报 —— 点击此处展开目录，或点击上方任意分类/信源标签直接浏览</span>
                <span class="mini-action-btn">展开目录 ▾</span>
              </div>`
            : `
              <div class="list-actions-bar">
                <span>当前显示 <strong>${filtered.length}</strong> 条情报（点击任意标题展开摘要与短评）</span>
                <div style="display:flex;gap:6px;">
                  <button class="mini-action-btn" id="expand-all-ind">全部展开详情</button>
                  <button class="mini-action-btn" id="collapse-all-ind">收起详情</button>
                  <button class="mini-action-btn" id="hide-industry-list">收起列表 ▴</button>
                </div>
              </div>
              <div class="acc-list">
                ${filtered.length ? filtered.map(renderIndustryAccordionRow).join("") : `<div style="padding:18px;color:var(--subtle);font-size:13px;">当前筛选条件下无匹配情报。</div>`}
              </div>
            `
        }
      </section>
    `;
  }

  function renderIndustryAccordionRow(it) {
    const isOpen = state.expandedItems.has(it.id);
    const sourcesHtml = (it.sources || [])
      .slice(0, 4)
      .map((s) => `<a class="tag industry" href="${esc(s.url)}" target="_blank" rel="noopener">${esc(s.name)} ↗</a>`)
      .join(" ");
    return `
      <article class="acc-row ${isOpen ? "open" : ""}" id="item-${esc(it.id)}">
        <div class="acc-summary" data-toggle-item="${esc(it.id)}">
          <div class="acc-left">
            <span class="tag industry">${esc(it.category)}</span>
            <span class="id-chip">[${esc(it.id)}]</span>
            ${it.digest_date ? `<span class="id-chip">${esc(it.digest_date)}</span>` : ""}
            <span class="acc-title">${esc(it.headline)}</span>
            ${it.resonance_count > 1 ? `<span class="tag hot">🔥${it.resonance_count}源</span>` : ""}
            ${it.heat_badge ? `<span class="tag hot">${esc(it.heat_badge)}</span>` : ""}
            <span class="id-chip">· ${esc(it.primary_source)}</span>
          </div>
          <span class="acc-chevron">▾</span>
        </div>
        ${
          isOpen
            ? `<div class="acc-body">
                ${it.one_liner ? `<div class="mag-summary" style="margin-top:10px;">${esc(it.one_liner)}</div>` : ""}
                ${it.editor_note ? `<div class="note-box">💡 <strong>一线短评：</strong>${esc(it.editor_note)}</div>` : ""}
                <div class="card-meta" style="margin-top:10px;margin-bottom:0;">
                  <a class="tag industry" href="${esc(it.primary_url)}" target="_blank" rel="noopener">🔗 访问原文 ↗</a>
                  ${sourcesHtml}
                  <button class="share-chip-btn" data-share-ind="${esc(it.id)}" title="生成情报 3:4 分享图">📸 分享图</button>
                </div>
              </div>`
            : ""
        }
      </article>
    `;
  }

  function renderTopPickCard(it) {
    const sourcesHtml = (it.sources || [])
      .slice(0, 3)
      .map((s) => `<a href="${esc(s.url)}" target="_blank" rel="noopener">${esc(s.name)}</a>`)
      .join(" / ");
    return `
      <article class="card top-pick">
        <div class="card-meta-row">
          <div class="card-meta">
            <span class="tag industry">${esc(it.category)}</span>
            ${it.resonance_count > 1 ? `<span class="tag hot">🔥 ${it.resonance_count}源共振</span>` : ""}
            ${it.heat_badge ? `<span class="tag hot">${esc(it.heat_badge)}</span>` : ""}
          </div>
          <button class="share-chip-btn" data-share-ind="${esc(it.id)}" title="生成情报 3:4 分享图">📸</button>
        </div>
        <h3 class="card-title"><a href="${esc(it.primary_url)}" target="_blank" rel="noopener">${esc(it.headline)}</a></h3>
        <div class="mag-summary">${esc(it.one_liner)}</div>
        ${it.editor_note ? `<div class="note-box">💡 <strong>一线短评：</strong>${esc(it.editor_note)}</div>` : ""}
        <div class="card-footer-meta">
          <span>[${esc(it.id)}] · ${sourcesHtml || esc(it.primary_source)}</span>
          <a class="tag industry" href="${esc(it.primary_url)}" target="_blank" rel="noopener">访问原文 ↗</a>
        </div>
      </article>
    `;
  }

  function renderPeriodicSection() {
    const weeklyList = state.manifest?.weekly || [];
    const monthlyList = state.manifest?.monthly || [];
    const activeList = state.periodKind === "monthly" ? monthlyList : weeklyList;
    const rep = state.currentPeriod;

    const switcher = `
      <div class="domain-filter-box" style="margin-top:0;">
        <div class="filter-row">
          <button class="pill ${state.periodKind === "weekly" ? "active" : ""}" data-per-kind="weekly">📅 周报存档 (${weeklyList.length})</button>
          <button class="pill ${state.periodKind === "monthly" ? "active" : ""}" data-per-kind="monthly">📆 月报存档 (${monthlyList.length})</button>
          ${
            activeList.length
              ? `<select id="period-select" class="ctrl-select" style="margin-left:auto;">
                  ${activeList
                    .map((m) => `<option value="${esc(m.period_id)}" ${m.period_id === state.periodID ? "selected" : ""}>${esc(m.period_id)} · ${esc(m.start_date)} ~ ${esc(m.end_date)}</option>`)
                    .join("")}
                </select>`
              : ""
          }
        </div>
      </div>
    `;

    if (!rep) {
      return `
        <section class="section-block" id="sec-periodic">
          <div class="section-head">
            <h2>🗓️ 周报与月报复盘</h2>
            <span class="section-count">WEEKLY · MONTHLY</span>
          </div>
          ${switcher}
          <div class="panel-box">暂无该类型周期报告。系统会在每周日自动生成周报、月末最后一天自动生成月报，也可随时运行 <code>daily-digest periodic --kind both</code> 手动生成。</div>
        </section>
      `;
    }

    const titleMap = {};
    for (const p of rep.top_papers || []) titleMap[p.id] = p.title_zh || p.title;
    for (const it of rep.top_industry || []) titleMap[it.id] = it.headline;

    return `
      <section class="section-block" id="sec-periodic">
        <div class="section-head ${rep.kind === "monthly" ? "industry" : ""}">
          <h2>${rep.kind === "monthly" ? "📆" : "📅"} ${esc(rep.title)}</h2>
          <span class="section-count">${esc(rep.start_date)} ~ ${esc(rep.end_date)}</span>
        </div>
        ${switcher}

        <div class="stats-inline">
          <span>🗓️ 覆盖 <strong>${rep.stats?.days_covered || 0}</strong> 天历史日报</span>
          <span>·</span>
          <span>📚 论文二次精选 <strong>${(rep.top_papers || []).length}</strong> / ${rep.stats?.total_pool_papers || 0} 篇</span>
          <span>·</span>
          <span>⚡ 行业二次精选 <strong>${(rep.top_industry || []).length}</strong> / ${rep.stats?.total_pool_industry || 0} 条</span>
          <span>·</span>
          <span>🤖 ${esc(rep.curated_by || "")}</span>
        </div>

        ${rep.executive_summary ? `
          <div class="briefing-card ${rep.kind === "monthly" ? "industry" : ""}" style="margin-bottom:22px;">
            <div class="briefing-kicker">${rep.kind === "monthly" ? "MONTHLY EXECUTIVE SUMMARY · 本月复盘总评" : "WEEKLY EXECUTIVE SUMMARY · 本周复盘总评"}</div>
            <p class="briefing-text">${esc(rep.executive_summary)}</p>
          </div>
        ` : ""}

        ${(rep.macro_trends || []).length ? `
          <div class="subhead" id="sec-per-trends">🔭 跨日宏观趋势复盘</div>
          <div class="insight-grid">${rep.macro_trends.map((t, i) => renderInsight(t, i, rep.kind === "monthly", titleMap)).join("")}</div>
        ` : ""}

        <div class="subhead-row" id="sec-per-papers">
          <div class="subhead">📚 周期 Top 精选论文 (${(rep.top_papers || []).length})</div>
          ${state.perPapersOpen ? `
            <div style="display:flex;gap:6px;">
              <button class="mini-action-btn" id="expand-per-papers">全部展开详情</button>
              <button class="mini-action-btn" id="collapse-per-papers">收起详情</button>
              <button class="mini-action-btn" id="hide-per-papers">收起列表 ▴</button>
            </div>
          ` : ""}
        </div>
        ${
          !state.perPapersOpen
            ? `<div class="collapse-banner" id="open-per-papers">
                <span>📚 已收起本期精选 <strong>${(rep.top_papers || []).length}</strong> 篇论文 —— 点击展开标题目录</span>
                <span class="mini-action-btn">展开目录 ▾</span>
              </div>`
            : `<div class="acc-list">${(rep.top_papers || []).map(renderPaperAccordionRow).join("")}</div>`
        }

        <div class="subhead-row" id="sec-per-ind">
          <div class="subhead">⚡ 周期关键行业事件 (${(rep.top_industry || []).length})</div>
          ${state.perIndOpen ? `
            <div style="display:flex;gap:6px;">
              <button class="mini-action-btn" id="expand-per-ind">全部展开详情</button>
              <button class="mini-action-btn" id="collapse-per-ind">收起详情</button>
              <button class="mini-action-btn" id="hide-per-ind">收起列表 ▴</button>
            </div>
          ` : ""}
        </div>
        ${
          !state.perIndOpen
            ? `<div class="collapse-banner" id="open-per-ind">
                <span>⚡ 已收起本期关键 <strong>${(rep.top_industry || []).length}</strong> 条行业事件 —— 点击展开标题目录</span>
                <span class="mini-action-btn">展开目录 ▾</span>
              </div>`
            : `<div class="acc-list">${(rep.top_industry || []).map(renderIndustryAccordionRow).join("")}</div>`
        }
      </section>
    `;
  }

  function renderEngineeringSection(d) {
    const items = (d.industry_items || []).filter(isEngineeringItem);
    const papersWithCode = (d.papers || []).filter((p) => p.code_url);
    return `
      <section class="section-block" id="sec-eng">
        <div class="section-head">
          <h2>🛠️ 工程与开源 Radar</h2>
          <span class="section-count">${items.length} ITEMS · ${papersWithCode.length} CODE PAPERS</span>
        </div>
        ${papersWithCode.length ? `
          <div class="subhead">💻 附带开源代码的今日论文 (${papersWithCode.length})</div>
          <div class="acc-list">${papersWithCode.map(renderPaperAccordionRow).join("")}</div>
        ` : ""}
        <div class="subhead">⚙️ 官方实验室博客 / 硬核工程师专栏 / 开源项目与安全 (${items.length})</div>
        <div class="acc-list">${items.length ? items.map(renderIndustryAccordionRow).join("") : `<div class="magazine-row">本期暂无工程与开源条目。</div>`}</div>
      </section>
    `;
  }

  function renderInsight(ins, idx, isIndustry, titleMap) {
    const num = String(idx + 1).padStart(2, "0");
    const cls = isIndustry ? "ev-link industry" : "ev-link";
    const evs = (ins.evidence_ids || [])
      .map((id) => `<span class="${cls}" data-jump="${esc(id)}" title="${esc(titleMap[id] || id)}">[${esc(id)}]</span>`)
      .join("");
    return `
      <div class="insight-card ${isIndustry ? "industry" : ""}">
        <div class="insight-num">${num}</div>
        <div>
          <div class="insight-title">${esc(ins.title)}</div>
          <div class="insight-body">${esc(ins.body)}</div>
          ${evs ? `<div class="ev-row">${evs}</div>` : ""}
        </div>
      </div>
    `;
  }

  function bindInteractiveEvents() {
    $("#inline-sources-trigger")?.addEventListener("click", () => {
      state.showSources = !state.showSources;
      renderSourcesPanel();
    });
    $("#copy-daily-md-btn")?.addEventListener("click", copyDailyMarkdown);
    document.querySelectorAll("[data-share-mainline]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const d = state.currentDigest;
        if (!d) return;
        openShareModal({
          id: "mainline",
          date: d.date,
          isIndustry: false,
          kicker: `双轨每日主线 · 论文 ${(d.papers || []).length} 篇 / 情报 ${(d.industry_items || []).length} 条`,
          title: `${d.date} ${d.weekday || ""} · 今日 AI 论文与行业精华`,
          body: d.industry_take || d.paper_overview || "",
          note: d.paper_overview ? `📚 论文主线：${d.paper_overview}` : "",
        });
      });
    });
    document.querySelectorAll("[data-share-paper]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const d = state.currentDigest;
        const p = (d?.papers || []).find((x) => x.id === btn.dataset.sharePaper) ||
                  (d?.paper_must_reads || []).find((x) => x.id === btn.dataset.sharePaper);
        if (!p) return;
        openShareModal({
          id: p.id,
          date: d.date,
          isIndustry: false,
          kicker: `${p.direction}${p.sub_direction ? " · " + p.sub_direction : ""}   ${"★".repeat(Math.max(1, Math.min(5, p.rating || 4)))}`,
          title: p.title_zh || p.title,
          body: p.method || p.problem || p.key_result || "",
          note: p.takeaway ? `💡 ${p.takeaway}` : (p.key_result ? `📊 ${p.key_result}` : ""),
        });
      });
    });
    document.querySelectorAll("[data-share-ind]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const d = state.currentDigest;
        const it = (d?.industry_items || []).find((x) => x.id === btn.dataset.shareInd) ||
                   (d?.industry_top_picks || []).find((x) => x.id === btn.dataset.shareInd);
        if (!it) return;
        openShareModal({
          id: it.id,
          date: d.date,
          isIndustry: true,
          kicker: `${it.category}${it.resonance_count > 1 ? ` · 🔥${it.resonance_count}源共振` : ""} · ${it.primary_source || ""}`,
          title: it.headline,
          body: it.one_liner || "",
          note: it.editor_note ? `💡 一线短评：${it.editor_note}` : "",
        });
      });
    });

    $("#open-papers-list")?.addEventListener("click", () => {
      state.papersListOpen = true;
      renderDigest();
    });
    $("#hide-papers-list")?.addEventListener("click", () => {
      state.papersListOpen = false;
      renderDigest();
    });
    $("#expand-all-papers")?.addEventListener("click", () => {
      for (const p of state.currentDigest.papers || []) state.expandedItems.add(p.id);
      renderDigest();
    });
    $("#collapse-all-papers")?.addEventListener("click", () => {
      for (const p of state.currentDigest.papers || []) state.expandedItems.delete(p.id);
      renderDigest();
    });

    $("#open-industry-list")?.addEventListener("click", () => {
      state.industryListOpen = true;
      renderDigest();
    });
    $("#hide-industry-list")?.addEventListener("click", () => {
      state.industryListOpen = false;
      renderDigest();
    });
    $("#expand-all-ind")?.addEventListener("click", () => {
      for (const it of state.currentDigest.industry_items || []) state.expandedItems.add(it.id);
      renderDigest();
    });
    $("#collapse-all-ind")?.addEventListener("click", () => {
      for (const it of state.currentDigest.industry_items || []) state.expandedItems.delete(it.id);
      renderDigest();
    });

    document.querySelectorAll("[data-toggle-item]").forEach((row) => {
      row.addEventListener("click", () => {
        const id = row.dataset.toggleItem;
        if (state.expandedItems.has(id)) state.expandedItems.delete(id);
        else state.expandedItems.add(id);
        renderDigest();
      });
    });

    document.querySelectorAll("[data-paper-parent]").forEach((btn) => {
      btn.addEventListener("click", () => {
        state.paperParent = btn.dataset.paperParent;
        state.paperSub = "ALL";
        renderDigest();
      });
    });
    document.querySelectorAll("[data-paper-sub]").forEach((btn) => {
      btn.addEventListener("click", () => {
        state.paperSub = btn.dataset.paperSub;
        renderDigest();
      });
    });
    document.querySelectorAll("[data-paper-signal]").forEach((btn) => {
      btn.addEventListener("click", () => {
        state.paperSignal = btn.dataset.paperSignal;
        renderDigest();
      });
    });
    document.querySelectorAll("[data-ind-cat]").forEach((btn) => {
      btn.addEventListener("click", () => {
        state.industryCat = btn.dataset.indCat;
        renderDigest();
      });
    });
    document.querySelectorAll("[data-ind-src]").forEach((btn) => {
      btn.addEventListener("click", () => {
        state.industrySource = btn.dataset.indSrc;
        renderDigest();
      });
    });

    const pSearch = $("#paper-inline-search");
    if (pSearch) {
      pSearch.addEventListener("input", (e) => {
        state.paperQuery = e.target.value;
        const pos = e.target.selectionStart;
        renderDigest();
        const next = $("#paper-inline-search");
        if (next) {
          next.focus();
          next.setSelectionRange(pos, pos);
        }
      });
    }
    const iSearch = $("#ind-inline-search");
    if (iSearch) {
      iSearch.addEventListener("input", (e) => {
        state.industryQuery = e.target.value;
        const pos = e.target.selectionStart;
        renderDigest();
        const next = $("#ind-inline-search");
        if (next) {
          next.focus();
          next.setSelectionRange(pos, pos);
        }
      });
    }

    document.querySelectorAll("[data-per-kind]").forEach((btn) => {
      btn.addEventListener("click", async () => {
        state.periodKind = btn.dataset.perKind;
        state.periodID = "";
        state.perPapersOpen = false;
        state.perIndOpen = false;
        await ensurePeriodLoaded();
        renderDigest();
      });
    });
    $("#period-select")?.addEventListener("change", async (e) => {
      state.periodID = e.target.value;
      state.perPapersOpen = false;
      state.perIndOpen = false;
      await ensurePeriodLoaded();
      renderDigest();
    });
    $("#open-per-papers")?.addEventListener("click", () => {
      state.perPapersOpen = true;
      renderDigest();
    });
    $("#hide-per-papers")?.addEventListener("click", () => {
      state.perPapersOpen = false;
      renderDigest();
    });
    $("#open-per-ind")?.addEventListener("click", () => {
      state.perIndOpen = true;
      renderDigest();
    });
    $("#hide-per-ind")?.addEventListener("click", () => {
      state.perIndOpen = false;
      renderDigest();
    });
    $("#expand-per-papers")?.addEventListener("click", () => {
      for (const p of state.currentPeriod?.top_papers || []) state.expandedItems.add(p.id);
      renderDigest();
    });
    $("#collapse-per-papers")?.addEventListener("click", () => {
      for (const p of state.currentPeriod?.top_papers || []) state.expandedItems.delete(p.id);
      renderDigest();
    });
    $("#expand-per-ind")?.addEventListener("click", () => {
      for (const it of state.currentPeriod?.top_industry || []) state.expandedItems.add(it.id);
      renderDigest();
    });
    $("#collapse-per-ind")?.addEventListener("click", () => {
      for (const it of state.currentPeriod?.top_industry || []) state.expandedItems.delete(it.id);
      renderDigest();
    });

    document.querySelectorAll("[data-jump]").forEach((el) => {
      el.addEventListener("click", () => {
        const jumpId = el.dataset.jump;
        if (jumpId.startsWith("WP")) {
          state.perPapersOpen = true;
        } else if (jumpId.startsWith("WN")) {
          state.perIndOpen = true;
        } else if (jumpId.startsWith("P")) {
          state.papersListOpen = true;
          state.paperParent = "ALL";
          state.paperSub = "ALL";
          state.paperSignal = "ALL";
          state.paperQuery = "";
        } else if (jumpId.startsWith("N")) {
          state.industryListOpen = true;
          state.industryCat = "ALL";
          state.industrySource = "ALL";
          state.industryQuery = "";
        }
        state.expandedItems.add(jumpId);
        renderDigest();
        const target = document.getElementById(`item-${jumpId}`);
        if (!target) return;
        target.scrollIntoView({ behavior: "smooth", block: "center" });
        target.classList.add("flash");
        setTimeout(() => target.classList.remove("flash"), 1800);
      });
    });
  }

  async function onSearchInput(e) {
    const q = e.target.value.trim().toLowerCase();
    const panel = $("#search-panel");
    if (!q) {
      panel.classList.add("hidden");
      panel.innerHTML = "";
      return;
    }
    if (!state.searchIndex) {
      try {
        const data = await fetchJSON("data/search.json");
        state.searchIndex = data.items || [];
      } catch {
        state.searchIndex = [];
      }
    }
    const hits = state.searchIndex
      .filter((x) => `${x.title} ${x.summary} ${x.category} ${x.source} ${x.date}`.toLowerCase().includes(q))
      .slice(0, 25);

    panel.classList.remove("hidden");
    if (!hits.length) {
      panel.innerHTML = `<div class="mag-summary">未找到包含「${esc(q)}」的历史记录。</div>`;
      return;
    }
    panel.innerHTML = `
      <div class="subhead" style="margin-top:0;">🔍 全库检索结果（显示前 ${hits.length} 条）</div>
      <div style="display:grid;gap:8px;">
        ${hits
          .map(
            (h) => `
          <div style="font-size:13px;">
            <span class="tag ${h.track === "industry" ? "industry" : ""}">${esc(h.date)} · ${esc(h.category)}</span>
            <a href="${esc(h.url)}" target="${h.url.startsWith("#") ? "_self" : "_blank"}" rel="noopener"><strong>${esc(h.title)}</strong></a>
            <span style="color:var(--subtle)">(${esc(h.source)})</span>
          </div>`
          )
          .join("")}
      </div>
    `;
  }

  init();
})();
