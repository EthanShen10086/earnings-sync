import { createClient } from "../../packages/api-client/index.js";

const MAX_FILE_BYTES = 20 * 1024 * 1024;
const ALLOWED_EXT = ["csv", "xlsx", "pdf", "txt", "htm", "html"];

const I18N = {
  zh: {
    title: "earnings-sync",
    subtitle: "上传财报文件或手动同步最新财报，查看、筛选并导出已整理的财务数据。",
    themeDark: "深色",
    themeLight: "浅色",
    refreshStatus: "刷新状态",
    connChecking: "正在连接服务…",
    connOk: "服务已连接",
    connFail: "无法连接服务",
    connHint: (base) =>
      `请确认 earnings-sync 服务已启动（默认 ${base}），并在下方「连接设置」中检查服务地址。`,
    authDemo: "本地演示模式 · 无需登录",
    authSigned: (name) => `已登录：${name}`,
    authNeedToken: "需要访问令牌",
    authHintToken: "服务已开启访问鉴权，请在「连接设置」中填写访问令牌。",
    authUnknown: "登录状态未知",
    storageSheets: "保存到 Google 表格",
    storageSheetsDemo: "本地演示存储（未连接 Google 表格）",
    storageDb: "保存到数据库",
    storageBoth: "同时保存到 Google 表格和数据库",
    storageDemo: "本地演示存储",
    storageUnknown: "存储状态未知",
    uploadTitle: "上传财报文件",
    uploadDesc: "支持 CSV、Excel（.xlsx）、PDF、HTML、TXT，单个文件不超过 20 MB。导入成功后下方数据会自动刷新。",
    dropMain: "把文件拖到这里，或点击选择文件",
    dropHint: "也可以直接把文件拖进页面",
    filePicked: (name, size) => `已选择：${name}（${size}）`,
    uploadTicker: "公司代码",
    uploadDry: "仅预览，不写入表格",
    uploadBtn: "上传并导入",
    uploading: (pct) => (pct == null ? "正在上传…" : `正在上传… ${pct}%`),
    processing: "上传完成，正在解析并写入…",
    needFile: "请先选择要上传的文件。",
    needTicker: "请填写公司代码，例如 AAPL。",
    badType: (ext) => `不支持的文件类型${ext ? " ." + ext : ""}，请上传 CSV、Excel（.xlsx）、PDF、HTML 或 TXT。`,
    tooBig: (size) => `文件太大（${size}），请上传不超过 20 MB 的文件。`,
    emptyFile: "文件是空的，请检查后重新选择。",
    uploadOk: (tk, n) => `${tk} 导入成功${n ? "，写入 " + n + " 个单元格" : ""}。`,
    uploadDryOk: (tk) => `${tk} 预览完成，未写入表格。`,
    uploadFail: (msg) => `导入失败：${msg}`,
    syncTitle: "手动同步",
    syncDesc: "从已配置的公开来源（如 SEC 公告）拉取最新财报。留空公司代码会同步全部已配置公司。",
    syncTicker: "公司代码（留空 = 全部已配置公司）",
    syncDry: "仅检查，不写入表格",
    syncBtn: "立即同步",
    syncing: "正在同步，可能需要一点时间…",
    syncOk: (ok, fail) => `同步完成：成功 ${ok} 项${fail ? "，失败 " + fail + " 项" : ""}。`,
    syncNone: "没有找到可同步的新财报。请确认该公司已在配置中登记了公开来源，或改为直接上传文件。",
    syncFail: (msg) => `同步失败：${msg}`,
    jobLine: (tk, status) => `${tk || "—"}：${status}`,
    statusSucceeded: "成功",
    statusFailed: "失败",
    statusRunning: "处理中",
    sheetLink: "打开表格",
    warnings: "提示",
    factsTitle: "财务数据",
    ticker: "公司代码",
    filter: "筛选科目",
    load: "加载",
    exportCsv: "导出 CSV",
    colPeriod: "期间",
    colItem: "科目",
    colValue: "数值",
    colUnit: "单位",
    colActions: "操作",
    copy: "复制",
    idle: "输入公司代码后点击「加载」。",
    loading: "加载中…",
    emptyTitle: (tk) => `${tk || "该公司"} 还没有数据`,
    emptySteps: [
      "在上方「上传财报文件」中选择一份财报并导入；或",
      "点击「立即同步」从公开来源拉取最新财报；或",
      "换一个公司代码再试，例如 AAPL。",
    ],
    noMatch: "没有符合筛选条件的科目，试试清空筛选。",
    loaded: (n) => `共 ${n} 条`,
    loadFail: (msg) => `加载失败：${msg}`,
    copied: "已复制这一行",
    exported: (n) => `已导出 ${n} 行 CSV`,
    settingsTitle: "连接设置",
    api: "服务地址",
    token: "访问令牌（开启鉴权时填写）",
    settingsHelp: "默认连接本机 127.0.0.1:8090。本地演示模式不需要令牌；令牌只保存在当前页面，不会写入浏览器存储。",
    guideTitle: "第一次使用？按这几步开始",
    guide: [
      "启动服务：在项目根目录运行 go run ./cmd/server -conf trpc_go.yaml。",
      "启动页面：运行 make web，然后打开 http://127.0.0.1:5173/apps/web/ 。",
      "先体验：上传 testdata/aapl_2026q4.csv（公司代码 AAPL），下方表格会自动出现数据。",
      "连接 Google 表格：按 docs/google-sheets-setup.md 准备服务账号，或按 docs/connect.md 第 4 节使用自己的 Google 账号授权；配置好后运行 go run ./cmd/doctor 检查。",
      "没有配置 Google 时，数据只保存在本地演示存储中，重启服务后需要重新导入。",
    ],
    networkErr: "无法连接服务，请检查服务是否已启动",
    unauthorized: "没有访问权限，请在「连接设置」中填写正确的访问令牌",
  },
  en: {
    title: "earnings-sync",
    subtitle: "Upload earnings files or sync the latest filings, then review, filter and export the organized financial data.",
    themeDark: "Dark",
    themeLight: "Light",
    refreshStatus: "Refresh status",
    connChecking: "Connecting…",
    connOk: "Service connected",
    connFail: "Cannot reach service",
    connHint: (base) =>
      `Make sure the earnings-sync service is running (default ${base}) and check the address under "Connection settings".`,
    authDemo: "Local demo mode · no sign-in needed",
    authSigned: (name) => `Signed in as ${name}`,
    authNeedToken: "Access token required",
    authHintToken: "The service requires authentication. Enter your access token under Connection settings.",
    authUnknown: "Sign-in status unknown",
    storageSheets: "Saving to Google Sheets",
    storageSheetsDemo: "Local demo storage (Google Sheets not connected)",
    storageDb: "Saving to database",
    storageBoth: "Saving to Google Sheets and database",
    storageDemo: "Local demo storage",
    storageUnknown: "Storage status unknown",
    uploadTitle: "Upload earnings file",
    uploadDesc: "CSV, Excel (.xlsx), PDF, HTML or TXT, up to 20 MB. The table below refreshes automatically after a successful import.",
    dropMain: "Drop a file here, or click to choose one",
    dropHint: "You can also drop a file anywhere on the page",
    filePicked: (name, size) => `Selected: ${name} (${size})`,
    uploadTicker: "Ticker",
    uploadDry: "Preview only, don't write to sheets",
    uploadBtn: "Upload & import",
    uploading: (pct) => (pct == null ? "Uploading…" : `Uploading… ${pct}%`),
    processing: "Upload complete, parsing and writing…",
    needFile: "Choose a file to upload first.",
    needTicker: "Enter a ticker, e.g. AAPL.",
    badType: (ext) => `Unsupported file type${ext ? " ." + ext : ""}. Upload CSV, Excel (.xlsx), PDF, HTML or TXT.`,
    tooBig: (size) => `File is too large (${size}). Upload a file up to 20 MB.`,
    emptyFile: "The file is empty. Check it and choose again.",
    uploadOk: (tk, n) => `${tk} imported${n ? ", " + n + " cells written" : ""}.`,
    uploadDryOk: (tk) => `${tk} preview finished; nothing was written.`,
    uploadFail: (msg) => `Import failed: ${msg}`,
    syncTitle: "Manual sync",
    syncDesc: "Fetch the latest filings from configured public sources (e.g. SEC). Leave the ticker empty to sync every configured company.",
    syncTicker: "Ticker (empty = all configured companies)",
    syncDry: "Check only, don't write to sheets",
    syncBtn: "Sync now",
    syncing: "Syncing, this may take a moment…",
    syncOk: (ok, fail) => `Sync finished: ${ok} succeeded${fail ? ", " + fail + " failed" : ""}.`,
    syncNone: "No filings to sync. Make sure the company has a public source configured, or upload a file instead.",
    syncFail: (msg) => `Sync failed: ${msg}`,
    jobLine: (tk, status) => `${tk || "—"}: ${status}`,
    statusSucceeded: "succeeded",
    statusFailed: "failed",
    statusRunning: "running",
    sheetLink: "Open sheet",
    warnings: "Notes",
    factsTitle: "Financial data",
    ticker: "Ticker",
    filter: "Filter line item",
    load: "Load",
    exportCsv: "Export CSV",
    colPeriod: "Period",
    colItem: "Line item",
    colValue: "Value",
    colUnit: "Unit",
    colActions: "Actions",
    copy: "Copy",
    idle: "Enter a ticker and click Load.",
    loading: "Loading…",
    emptyTitle: (tk) => `No data yet for ${tk || "this company"}`,
    emptySteps: [
      "Upload an earnings file in \"Upload earnings file\" above; or",
      "Click \"Sync now\" to fetch the latest filings; or",
      "Try another ticker, e.g. AAPL.",
    ],
    noMatch: "No line items match the filter. Try clearing it.",
    loaded: (n) => `${n} rows`,
    loadFail: (msg) => `Load failed: ${msg}`,
    copied: "Row copied",
    exported: (n) => `Exported ${n} CSV rows`,
    settingsTitle: "Connection settings",
    api: "Service address",
    token: "Access token (only if authentication is enabled)",
    settingsHelp: "Connects to 127.0.0.1:8090 by default. Local demo mode needs no token; the token stays on this page and is never stored.",
    guideTitle: "First time here? Start with these steps",
    guide: [
      "Start the service: run go run ./cmd/server -conf trpc_go.yaml in the project root.",
      "Start the page: run make web, then open http://127.0.0.1:5173/apps/web/ .",
      "Try it: upload testdata/aapl_2026q4.csv (ticker AAPL); the table below fills in automatically.",
      "Connect Google Sheets: follow docs/google-sheets-setup.md for a service account, or docs/connect.md section 4 to authorize your own Google account; then run go run ./cmd/doctor to check.",
      "Without Google configured, data stays in local demo storage and must be imported again after a restart.",
    ],
    networkErr: "Cannot reach the service. Check that it is running",
    unauthorized: "Access denied. Enter a valid access token under Connection settings",
  },
};

const state = {
  lang: localStorage.getItem("es.lang") || "zh",
  theme: localStorage.getItem("es.theme") || "dark",
  facts: [],
  loadedTicker: "",
  hasLoaded: false,
  sortKey: "period",
  sortDir: "asc",
  file: null,
  connected: null,
};

const $ = (id) => document.getElementById(id);
const el = {
  title: $("title"),
  subtitle: $("subtitle"),
  ticker: $("ticker"),
  api: $("api"),
  filter: $("filter"),
  token: $("token"),
  load: $("load"),
  exportCsv: $("exportCsv"),
  status: $("status"),
  rows: $("rows"),
  empty: $("empty"),
  thPeriod: $("th-period"),
  thItem: $("th-item"),
  thValue: $("th-value"),
  thUnit: $("th-unit"),
  thActions: $("th-actions"),
  lblTicker: $("lbl-ticker"),
  lblApi: $("lbl-api"),
  lblFilter: $("lbl-filter"),
  lblToken: $("lbl-token"),
  themeDark: $("theme-dark"),
  themeLight: $("theme-light"),
  langZh: $("lang-zh"),
  langEn: $("lang-en"),
  connBadge: $("conn-badge"),
  authBadge: $("auth-badge"),
  storageBadge: $("storage-badge"),
  connHint: $("conn-hint"),
  refreshStatus: $("refreshStatus"),
  dropzone: $("dropzone"),
  file: $("file"),
  dropMain: $("drop-main"),
  dropHint: $("drop-hint"),
  filePicked: $("file-picked"),
  uploadTitle: $("upload-title"),
  uploadDesc: $("upload-desc"),
  uploadTicker: $("upload-ticker"),
  uploadDry: $("upload-dry"),
  uploadBtn: $("upload-btn"),
  lblUploadTicker: $("lbl-upload-ticker"),
  lblUploadDry: $("lbl-upload-dry"),
  uploadProgress: $("upload-progress"),
  uploadProgressBar: $("upload-progress-bar"),
  uploadResult: $("upload-result"),
  syncTitle: $("sync-title"),
  syncDesc: $("sync-desc"),
  syncTicker: $("sync-ticker"),
  syncDry: $("sync-dry"),
  syncBtn: $("sync-btn"),
  lblSyncTicker: $("lbl-sync-ticker"),
  lblSyncDry: $("lbl-sync-dry"),
  syncResult: $("sync-result"),
  factsTitle: $("facts-title"),
  settingsTitle: $("settings-title"),
  settingsHelp: $("settings-help"),
  guideTitle: $("guide-title"),
  guideList: $("guide-list"),
  toasts: $("toasts"),
};

function t() {
  return I18N[state.lang] || I18N.zh;
}

function client() {
  return createClient({
    baseURL: el.api.value.trim() || "http://127.0.0.1:8090",
    getToken: () => el.token.value.trim(),
  });
}

function friendlyError(e) {
  const dict = t();
  if (!e) return "";
  if (e.status === 0 || /failed to fetch|network error|load failed/i.test(String(e.message || ""))) return dict.networkErr;
  if (e.status === 401 || e.status === 403) return dict.unauthorized;
  return String(e.message || e);
}

function setBadge(node, text, kind) {
  node.textContent = text;
  node.dataset.state = kind;
}

function toast(msg, kind) {
  const node = document.createElement("div");
  node.className = "toast" + (kind ? " " + kind : "");
  node.setAttribute("role", kind === "err" ? "alert" : "status");
  node.textContent = msg;
  el.toasts.appendChild(node);
  setTimeout(() => node.classList.add("hide"), 4200);
  setTimeout(() => node.remove(), 4800);
}

function applyChrome() {
  const dict = t();
  document.documentElement.lang = state.lang === "zh" ? "zh-CN" : "en";
  document.documentElement.setAttribute("data-theme", state.theme);
  document.title = dict.title;
  el.title.textContent = dict.title;
  el.subtitle.textContent = dict.subtitle;
  el.lblTicker.textContent = dict.ticker;
  el.lblApi.textContent = dict.api;
  el.lblFilter.textContent = dict.filter;
  el.lblToken.textContent = dict.token;
  el.load.textContent = dict.load;
  el.exportCsv.textContent = dict.exportCsv;
  el.themeDark.textContent = dict.themeDark;
  el.themeLight.textContent = dict.themeLight;
  el.refreshStatus.textContent = dict.refreshStatus;
  el.uploadTitle.textContent = dict.uploadTitle;
  el.uploadDesc.textContent = dict.uploadDesc;
  el.dropMain.textContent = dict.dropMain;
  el.dropHint.textContent = dict.dropHint;
  el.lblUploadTicker.textContent = dict.uploadTicker;
  el.lblUploadDry.textContent = dict.uploadDry;
  el.uploadBtn.textContent = dict.uploadBtn;
  el.syncTitle.textContent = dict.syncTitle;
  el.syncDesc.textContent = dict.syncDesc;
  el.lblSyncTicker.textContent = dict.syncTicker;
  el.lblSyncDry.textContent = dict.syncDry;
  el.syncBtn.textContent = dict.syncBtn;
  el.factsTitle.textContent = dict.factsTitle;
  el.settingsTitle.textContent = dict.settingsTitle;
  el.settingsHelp.textContent = dict.settingsHelp;
  el.guideTitle.textContent = dict.guideTitle;
  el.guideList.innerHTML = "";
  for (const step of dict.guide) {
    const li = document.createElement("li");
    li.textContent = step;
    el.guideList.appendChild(li);
  }
  el.thPeriod.textContent = dict.colPeriod;
  el.thItem.textContent = dict.colItem;
  el.thValue.textContent = dict.colValue;
  el.thUnit.textContent = dict.colUnit;
  el.thActions.textContent = dict.colActions;
  el.themeDark.setAttribute("aria-pressed", String(state.theme === "dark"));
  el.themeLight.setAttribute("aria-pressed", String(state.theme === "light"));
  el.langZh.setAttribute("aria-pressed", String(state.lang === "zh"));
  el.langEn.setAttribute("aria-pressed", String(state.lang === "en"));
  renderPicked();
  if (!state.hasLoaded) setStatus(dict.idle, "");
  renderTable();
  refreshStatus();
}

function setStatus(msg, kind) {
  el.status.className = "status" + (kind ? " " + kind : "");
  el.status.textContent = msg;
}

function storageLabel(s) {
  const dict = t();
  const mode = String(s.mode || "");
  const sheetsLive = s.sheets_kind === "google";
  if (mode === "dual") return sheetsLive ? dict.storageBoth : dict.storageSheetsDemo;
  if (mode === "pg-only") return dict.storageDb;
  if (mode === "sheets-only") return sheetsLive ? dict.storageSheets : dict.storageSheetsDemo;
  if (mode === "memory") return dict.storageDemo;
  return dict.storageUnknown;
}

async function refreshStatus() {
  const dict = t();
  setBadge(el.connBadge, dict.connChecking, "pending");
  const c = client();
  let meta = null;
  try {
    meta = await c.meta();
    state.connected = true;
    setBadge(el.connBadge, dict.connOk, "ok");
    el.connHint.hidden = true;
  } catch (_) {
    state.connected = false;
    setBadge(el.connBadge, dict.connFail, "err");
    setBadge(el.authBadge, dict.authUnknown, "pending");
    setBadge(el.storageBadge, dict.storageUnknown, "pending");
    el.connHint.hidden = false;
    el.connHint.textContent = dict.connHint(el.api.value.trim() || "http://127.0.0.1:8090");
    return;
  }

  try {
    const me = await c.authMe();
    const p = me.principal || {};
    if (p.source === "bypass" || (meta.capabilities && meta.capabilities.auth_bypass)) {
      setBadge(el.authBadge, dict.authDemo, "info");
    } else {
      setBadge(el.authBadge, dict.authSigned(p.name || p.email || p.sub || ""), "ok");
    }
  } catch (e) {
    if (e && (e.status === 401 || e.status === 403)) {
      setBadge(el.authBadge, dict.authNeedToken, "warn");
      el.connHint.hidden = false;
      el.connHint.textContent = dict.authHintToken;
      $("settings").open = true;
    } else {
      setBadge(el.authBadge, dict.authUnknown, "pending");
    }
  }

  try {
    const status = await c.platformStatus();
    const s = status.storage || meta.storage || {};
    setBadge(el.storageBadge, storageLabel(s), "info");
  } catch (_) {
    setBadge(el.storageBadge, storageLabel(meta.storage || {}), "info");
  }
}

// ---------- upload ----------

function fmtSize(n) {
  if (n < 1024) return n + " B";
  if (n < 1024 * 1024) return (n / 1024).toFixed(1) + " KB";
  return (n / 1024 / 1024).toFixed(1) + " MB";
}

function extOf(name) {
  const m = /\.([a-z0-9]+)$/i.exec(String(name || ""));
  return m ? m[1].toLowerCase() : "";
}

function validateFile(file) {
  const dict = t();
  if (!file) return dict.needFile;
  const ext = extOf(file.name);
  if (!ALLOWED_EXT.includes(ext)) return dict.badType(ext);
  if (file.size === 0) return dict.emptyFile;
  if (file.size > MAX_FILE_BYTES) return dict.tooBig(fmtSize(file.size));
  return "";
}

function renderPicked() {
  if (state.file) {
    el.filePicked.hidden = false;
    el.filePicked.textContent = t().filePicked(state.file.name, fmtSize(state.file.size));
    el.dropzone.classList.add("has-file");
  } else {
    el.filePicked.hidden = true;
    el.dropzone.classList.remove("has-file");
  }
  el.uploadBtn.disabled = !state.file;
}

function showResult(node, kind, lines, extra) {
  node.hidden = false;
  node.className = "result " + kind;
  node.innerHTML = "";
  for (const line of lines) {
    const p = document.createElement("p");
    p.textContent = line;
    node.appendChild(p);
  }
  if (extra) extra(node);
}

function pickFile(file) {
  const err = validateFile(file);
  if (err) {
    state.file = null;
    renderPicked();
    showResult(el.uploadResult, "err", [err]);
    toast(err, "err");
    return;
  }
  state.file = file;
  el.uploadResult.hidden = true;
  renderPicked();
  if (!el.uploadTicker.value.trim()) {
    const guess = /^([a-z]{1,6})[_-]/i.exec(file.name);
    if (guess) el.uploadTicker.value = guess[1].toUpperCase();
  }
}

function setProgress(ratio) {
  el.uploadProgress.hidden = false;
  const pct = ratio == null ? null : Math.round(ratio * 100);
  el.uploadProgressBar.style.width = (pct == null ? 30 : pct) + "%";
  el.uploadProgress.classList.toggle("indeterminate", pct == null);
}

function jobDetails(node, job) {
  const dict = t();
  if (job.sheet_url) {
    const a = document.createElement("a");
    a.href = job.sheet_url;
    a.target = "_blank";
    a.rel = "noopener noreferrer";
    a.textContent = dict.sheetLink;
    node.appendChild(a);
  }
  if (Array.isArray(job.warnings) && job.warnings.length) {
    const ul = document.createElement("ul");
    for (const w of job.warnings) {
      const li = document.createElement("li");
      li.textContent = w;
      ul.appendChild(li);
    }
    node.appendChild(ul);
  }
}

async function uploadFile() {
  const dict = t();
  const err = validateFile(state.file);
  if (err) {
    showResult(el.uploadResult, "err", [err]);
    toast(err, "err");
    return;
  }
  const ticker = el.uploadTicker.value.trim().toUpperCase();
  if (!ticker) {
    showResult(el.uploadResult, "err", [dict.needTicker]);
    toast(dict.needTicker, "err");
    return;
  }
  const dryRun = el.uploadDry.checked;
  el.uploadBtn.disabled = true;
  el.uploadResult.hidden = true;
  setProgress(0);
  showResult(el.uploadResult, "info", [dict.uploading(0)]);
  try {
    const res = await client().ingestFile({
      ticker,
      file: state.file,
      filename: state.file.name,
      dryRun,
      onProgress: (r) => {
        if (r >= 1) {
          setProgress(null);
          showResult(el.uploadResult, "info", [dict.processing]);
        } else {
          setProgress(r);
          showResult(el.uploadResult, "info", [dict.uploading(Math.round(r * 100))]);
        }
      },
    });
    const job = res.job || {};
    if (res.status === 422 || job.status === "failed" || res.error) {
      const msg = dict.uploadFail(job.error || res.error || "");
      showResult(el.uploadResult, "err", [msg]);
      toast(msg, "err");
      return;
    }
    const msg = dryRun ? dict.uploadDryOk(ticker) : dict.uploadOk(ticker, job.cells_written);
    showResult(el.uploadResult, "ok", [msg], (node) => jobDetails(node, job));
    toast(msg, "ok");
    state.file = null;
    el.file.value = "";
    renderPicked();
    if (!dryRun) {
      el.ticker.value = ticker;
      await loadFacts();
    }
  } catch (e) {
    const msg = dict.uploadFail(friendlyError(e));
    showResult(el.uploadResult, "err", [msg]);
    toast(msg, "err");
    if (e && e.status === 0) refreshStatus();
  } finally {
    el.uploadProgress.hidden = true;
    el.uploadBtn.disabled = !state.file;
  }
}

// ---------- manual sync ----------

function statusText(s) {
  const dict = t();
  if (s === "succeeded") return dict.statusSucceeded;
  if (s === "failed") return dict.statusFailed;
  if (s === "running") return dict.statusRunning;
  return s || "";
}

async function manualSync() {
  const dict = t();
  const ticker = el.syncTicker.value.trim().toUpperCase();
  const dryRun = el.syncDry.checked;
  el.syncBtn.disabled = true;
  el.syncBtn.textContent = dict.syncing;
  showResult(el.syncResult, "info", [dict.syncing]);
  try {
    const res = await client().sync({ ticker, dryRun });
    const jobs = Array.isArray(res.jobs) ? res.jobs : [];
    if (!jobs.length) {
      showResult(el.syncResult, "warn", [dict.syncNone]);
      toast(dict.syncNone, "warn");
      return;
    }
    const ok = jobs.filter((j) => j.status === "succeeded").length;
    const fail = jobs.filter((j) => j.status === "failed").length;
    const msg = dict.syncOk(ok, fail);
    showResult(el.syncResult, fail && !ok ? "err" : fail ? "warn" : "ok", [msg], (node) => {
      const ul = document.createElement("ul");
      for (const j of jobs) {
        const li = document.createElement("li");
        li.textContent = dict.jobLine(j.ticker, statusText(j.status)) + (j.error ? " — " + j.error : "");
        ul.appendChild(li);
      }
      node.appendChild(ul);
    });
    toast(msg, fail ? "warn" : "ok");
    if (!dryRun && ok) {
      if (ticker) el.ticker.value = ticker;
      await loadFacts();
    }
  } catch (e) {
    const msg = dict.syncFail(friendlyError(e));
    showResult(el.syncResult, "err", [msg]);
    toast(msg, "err");
    if (e && e.status === 0) refreshStatus();
  } finally {
    el.syncBtn.disabled = false;
    el.syncBtn.textContent = dict.syncBtn;
  }
}

// ---------- facts table ----------

function periodKey(f) {
  return (f.fiscal_year || 0) * 10 + (f.fiscal_quarter || 0);
}

function filteredSorted() {
  const q = el.filter.value.trim().toLowerCase();
  let rows = state.facts.slice();
  if (q) {
    rows = rows.filter((f) => String(f.line_item || "").toLowerCase().includes(q));
  }
  const dir = state.sortDir === "asc" ? 1 : -1;
  rows.sort((a, b) => {
    let cmp = 0;
    switch (state.sortKey) {
      case "item":
        cmp = String(a.line_item || "").localeCompare(String(b.line_item || ""));
        break;
      case "value": {
        const av = a.value != null ? a.value : Number.NEGATIVE_INFINITY;
        const bv = b.value != null ? b.value : Number.NEGATIVE_INFINITY;
        cmp = av === bv ? 0 : av < bv ? -1 : 1;
        break;
      }
      case "unit":
        cmp = String(a.unit || "").localeCompare(String(b.unit || ""));
        break;
      default:
        cmp = periodKey(a) - periodKey(b);
    }
    return cmp * dir;
  });
  return rows;
}

function syncSortHeaders() {
  const map = { period: el.thPeriod, item: el.thItem, value: el.thValue, unit: el.thUnit };
  Object.entries(map).forEach(([key, node]) => {
    if (key === state.sortKey) node.setAttribute("aria-sort", state.sortDir === "asc" ? "ascending" : "descending");
    else node.removeAttribute("aria-sort");
  });
}

function renderTable() {
  const dict = t();
  const rows = filteredSorted();
  el.rows.innerHTML = "";
  syncSortHeaders();
  if (!rows.length) {
    el.empty.hidden = false;
    el.empty.innerHTML = "";
    if (state.facts.length) {
      el.empty.textContent = dict.noMatch;
    } else if (!state.hasLoaded) {
      el.empty.textContent = dict.idle;
    } else {
      const h = document.createElement("p");
      h.className = "empty-title";
      h.textContent = dict.emptyTitle(state.loadedTicker);
      el.empty.appendChild(h);
      const ol = document.createElement("ol");
      for (const s of dict.emptySteps) {
        const li = document.createElement("li");
        li.textContent = s;
        ol.appendChild(li);
      }
      el.empty.appendChild(ol);
    }
    return;
  }
  el.empty.hidden = true;
  for (const f of rows) {
    const tr = document.createElement("tr");
    const period = (f.fiscal_year || "") + "Q" + (f.fiscal_quarter || "");
    const val = f.value != null ? f.value : f.text || "";
    const cells = [period, f.line_item || "", String(val), f.unit || ""];
    cells.forEach((c, i) => {
      const td = document.createElement("td");
      td.textContent = c;
      if (i === 2) td.className = "num";
      tr.appendChild(td);
    });
    const td = document.createElement("td");
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "secondary";
    btn.textContent = dict.copy;
    btn.addEventListener("click", async () => {
      const line = cells.join("\t");
      try {
        await navigator.clipboard.writeText(line);
        toast(dict.copied, "ok");
      } catch (_) {
        setStatus(line, "");
      }
    });
    const wrap = document.createElement("div");
    wrap.className = "row-actions";
    wrap.appendChild(btn);
    td.appendChild(wrap);
    tr.appendChild(td);
    el.rows.appendChild(tr);
  }
}

async function loadFacts() {
  const dict = t();
  const ticker = el.ticker.value.trim().toUpperCase();
  setStatus(dict.loading, "");
  el.load.disabled = true;
  try {
    const data = await client().facts(ticker);
    state.facts = data.facts || [];
    state.loadedTicker = ticker;
    state.hasLoaded = true;
    setStatus(state.facts.length ? dict.loaded(state.facts.length) : "", "");
    renderTable();
  } catch (e) {
    state.facts = [];
    state.hasLoaded = false;
    renderTable();
    setStatus(dict.loadFail(friendlyError(e)), "err");
  } finally {
    el.load.disabled = false;
  }
}

function exportCsv() {
  const rows = filteredSorted();
  const lines = ["period,line_item,value,unit"];
  for (const f of rows) {
    const period = (f.fiscal_year || "") + "Q" + (f.fiscal_quarter || "");
    const val = f.value != null ? f.value : f.text || "";
    lines.push([period, csv(f.line_item), csv(val), csv(f.unit)].join(","));
  }
  const blob = new Blob(["\ufeff" + lines.join("\n")], { type: "text/csv;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = (el.ticker.value.trim().toUpperCase() || "facts") + ".csv";
  a.click();
  URL.revokeObjectURL(url);
  toast(t().exported(rows.length), "ok");
}

function csv(v) {
  const s = String(v == null ? "" : v);
  if (/[",\n]/.test(s)) return '"' + s.replace(/"/g, '""') + '"';
  return s;
}

function setSort(key) {
  if (state.sortKey === key) state.sortDir = state.sortDir === "asc" ? "desc" : "asc";
  else {
    state.sortKey = key;
    state.sortDir = "asc";
  }
  renderTable();
}

// ---------- events ----------

el.load.addEventListener("click", loadFacts);
el.ticker.addEventListener("keydown", (e) => {
  if (e.key === "Enter") loadFacts();
});
el.exportCsv.addEventListener("click", exportCsv);
el.refreshStatus.addEventListener("click", refreshStatus);
el.filter.addEventListener("input", renderTable);
el.thPeriod.addEventListener("click", () => setSort("period"));
el.thItem.addEventListener("click", () => setSort("item"));
el.thValue.addEventListener("click", () => setSort("value"));
el.thUnit.addEventListener("click", () => setSort("unit"));

el.dropzone.addEventListener("click", () => el.file.click());
el.dropzone.addEventListener("keydown", (e) => {
  if (e.key === "Enter" || e.key === " ") {
    e.preventDefault();
    el.file.click();
  }
});
el.file.addEventListener("change", () => {
  if (el.file.files && el.file.files[0]) pickFile(el.file.files[0]);
});
for (const target of [el.dropzone, document.body]) {
  target.addEventListener("dragover", (e) => {
    e.preventDefault();
    el.dropzone.classList.add("dragover");
  });
  target.addEventListener("dragleave", () => el.dropzone.classList.remove("dragover"));
  target.addEventListener("drop", (e) => {
    e.preventDefault();
    el.dropzone.classList.remove("dragover");
    const f = e.dataTransfer && e.dataTransfer.files && e.dataTransfer.files[0];
    if (f) pickFile(f);
  });
}
el.uploadBtn.addEventListener("click", uploadFile);
el.syncBtn.addEventListener("click", manualSync);

el.api.addEventListener("change", refreshStatus);
el.token.addEventListener("change", refreshStatus);

function bindToggle(node, key, value, storeKey) {
  node.addEventListener("click", () => {
    state[key] = value;
    localStorage.setItem(storeKey, value);
    applyChrome();
  });
}
bindToggle(el.themeDark, "theme", "dark", "es.theme");
bindToggle(el.themeLight, "theme", "light", "es.theme");
bindToggle(el.langZh, "lang", "zh", "es.lang");
bindToggle(el.langEn, "lang", "en", "es.lang");

applyChrome();
loadFacts();
