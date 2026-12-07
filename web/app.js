"use strict";
// 页面只使用本地静态资源；无需 CDN，断网时仍可管理节点和启动内置内核。
const $ = (id) => document.getElementById(id);
const selected = new Set();
let state = {
  nodes: [],
  subscriptions: [],
  settings: {},
  cores: {},
  language: "zh-CN",
  running: false,
};
let view = "dashboard",
  settingsLoaded = false,
  serviceBusy = false,
  testing = false;
let dirty = false,
  lastConfigKey = "",
  lastRowsKey = "",
  logsPaused = false,
  logs = [];
let refreshing = false;
let lastSubscriptionKey = "";
const subscriptionBusy = new Set();
let addingSubscription = false;
let updatingAllSubscriptions = false;
const messages = {
  "zh-CN": {
    subscriptions: "订阅管理",
    subscriptionsTitle: "组合你的订阅线路",
    subscriptionsSub: "从不同订阅挑选节点，按独立端口同时使用。",
    addSubscription: "添加订阅",
    subscriptionHint: "支持 Clash YAML、v2ray 明文与 Base64；自动识别格式",
    subscriptionName: "订阅名称（可选）",
    subscriptionNamePlaceholder: "例如：工作线路",
    subscriptionURL: "订阅链接",
    importSubscription: "导入订阅",
    importingSubscription: "正在获取节点…",
    subscriptionGuide: "导入后，在节点列表启用所需节点。可混合多个订阅的节点，每个节点独立分配端口。新节点默认未启用。",
    mySubscriptions: "我的订阅",
    subscriptionRefreshHint: "更新保留现有节点的启用状态和端口；已下架节点将移除。",
    refreshAll: "更新全部",
    refreshSubscription: "更新",
    subscriptionRefreshing: "更新中…",
    noSubscriptions: "还没有订阅，请粘贴上方订阅链接开始。",
    allSources: "全部来源",
    manualSource: "手动导入",
    allStates: "全部状态",
    enabled: "已启用",
    disabled: "未启用",
    enabledColumn: "启用",
    enableSelected: "启用所选",
    disableSelected: "停用所选",
    enabledCount: "已启用 {n} 个",
    selectedEnabled: "已启用 {n} 个节点，启动或重启服务后生效",
    selectedDisabled: "已停用 {n} 个节点，重启服务后生效",
    viewSubscriptionNodes: "选择节点",
    subscriptionCounts: "{total} 个节点 · 已启用 {enabled} 个",
    updatedAt: "上次成功更新：{time}",
    subscriptionImported: "已导入 {n} 个候选节点，请前往节点列表选择启用",
    subscriptionUpdated: "订阅已更新，共 {n} 个节点",
    subscriptionSkipped: "跳过 {n} 个重复或不支持的条目",
    confirmDeleteSubscription: "删除订阅「{name}」及其中所有节点？其他订阅不受影响。",
    subscriptionDeleted: "订阅已删除",
    refreshFinished: "更新完成：成功 {ok} 个，失败 {failed} 个",
    refreshRetained: "本次更新失败，已保留上次成功的节点。",
    workspace: "工作空间",
    dashboard: "控制台",
    nodes: "代理节点",
    logs: "运行日志",
    settings: "应用设置",
    local: "本机管理",
    builtin: "内置双内核",
    totalNodes: "全部节点",
    assignedPorts: "已分配端口",
    healthyNodes: "连通节点",
    engineStatus: "内核状态",
    nodesHint: "你的独立代理连接",
    healthyHint: "启动后可测试连接质量",
    engineHint: "mihomo + Xray · 随应用提供",
    nodeList: "代理节点",
    nodeListHint: "每个本地端口同时支持 HTTP 与 SOCKS5",
    importNodes: "导入节点",
    search: "搜索名称、服务器或端口…",
    allProtocols: "全部协议",
    assign: "分配端口",
    test: "测试延迟",
    delete: "删除",
    name: "节点名称",
    protocol: "协议",
    server: "服务器",
    port: "本地端口",
    address: "代理地址",
    delay: "延迟",
    addressHint: "点击代理地址即可复制",
    readyTitle: "内核已准备，连接只需一步",
    readyHint:
      "无需安装其他代理工具。导入你的节点，点击启动，剩下的交给 PortWeaver。",
    viewSettings: "查看设置 ↗",
    networkSettings: "网络设置",
    settingsHint: "设置自动分配的端口范围与连接方式",
    basePort: "起始端口",
    basePortHint: "自动为未分配的节点依次分配端口",
    allowLan: "允许局域网访问",
    lanHint: "开启后，同一网络的设备可通过本机 IP 连接代理",
    restartHint: "运行中的服务需重启以应用修改",
    save: "保存设置",
    builtinHint: "离线可用 · 自动加载 · 完整性校验",
    managed: "自动管理",
    preferences: "界面偏好",
    preferencesHint: "设置语言及关闭窗口时的行为",
    openPreferences: "打开偏好设置 ↗",
    logsHint: "实时查看 mihomo 与 Xray 的运行情况",
    pause: "暂停刷新",
    resume: "继续刷新",
    copyLogs: "复制日志",
    importHint: "粘贴节点分享链接，每行一个。重复链接会自动跳过。",
    importFooter: "支持 XHTTP，自动选择合适内核",
    import: "导入节点",
    importFirst: "＋ 导入第一个节点",
    offline: "无法连接本机服务，正在尝试重新连接…",
    dirty: "配置已修改，重启服务后生效。",
    apply: "立即应用",
    stop: "停止",
    dashboardTitle: "代理控制台",
    nodesTitle: "管理你的连接",
    logsTitle: "运行日志",
    settingsTitle: "应用设置",
    dashboardSub: "一个节点，一个端口。让多路连接井然有序。",
    nodesSub: "集中管理节点，为每条连接分配独立的本地端口。",
    logsSub: "了解每一次连接，排查内核运行问题。",
    settingsSub: "按你的使用习惯，配置端口和界面偏好。",
    start: "启动服务",
    restart: "重启服务",
    starting: "正在应用…",
    running: "服务运行中",
    stopped: "服务未启动",
    ready: "已就绪",
    missing: "未包含内核",
    unit: "个",
    portHint: "从 {n} 开始自动分配",
    summary: "共 {n} 个节点",
    filtered: "显示 {n} / {total} 个节点",
    emptyTitle: "从你的第一个节点开始",
    emptyText: "粘贴分享链接，自动为每个节点创建独立代理端口。",
    noMatch: "没有匹配的节点",
    noMatchHint: "试试其他关键词或协议筛选条件。",
    auto: "自动",
    unassigned: "未分配",
    untested: "未测试",
    failed: "连接失败",
    testing: "测试中…",
    copied: "已复制",
    copyFailed: "复制失败，请手动选择并复制",
    requestFailed: "请求失败",
    started: "代理服务已启动",
    stoppedToast: "代理服务已停止",
    assigned: "已分配 {n} 个端口",
    tested: "延迟测试完成",
    saved: "设置已保存",
    deleted: "已删除 {n} 个节点",
    confirmDelete: "确定删除选中的 {n} 个节点？",
    imported: "成功导入 {n} 个节点",
    skipped: "跳过重复 {n} 个",
    importFailed: "失败 {n} 个",
    logEmpty: "暂无日志。导入节点并启动服务后，日志将在这里显示。",
    logRefresh: "每 2 秒自动刷新",
    logPaused: "日志刷新已暂停",
    coreNormal: "常规协议与本地端口",
    coreXhttp: "自动承载 XHTTP 节点",
    buildMissing: "此构建未嵌入内核，请使用完整发行包。",
    connectionLost: "连接中断",
    portInvalid: "端口须为 0–55535 的整数（0 表示自动分配）",
  },
  en: {
    subscriptions: "Subscriptions",
    subscriptionsTitle: "Combine your connections",
    subscriptionsSub: "Pick nodes from multiple subscriptions and run them on dedicated ports.",
    addSubscription: "Add subscription",
    subscriptionHint: "Auto-detect Clash YAML, v2ray URI lists and Base64",
    subscriptionName: "Name (optional)",
    subscriptionNamePlaceholder: "For example: Work connections",
    subscriptionURL: "Subscription URL",
    importSubscription: "Import subscription",
    importingSubscription: "Fetching nodes…",
    subscriptionGuide: "Enable the nodes you want in the node list. Combine multiple subscriptions with a dedicated port for each node. New nodes start disabled.",
    mySubscriptions: "Your subscriptions",
    subscriptionRefreshHint: "Updates keep existing ports and enabled states. Withdrawn nodes are removed.",
    refreshAll: "Update all",
    refreshSubscription: "Update",
    subscriptionRefreshing: "Updating…",
    noSubscriptions: "No subscriptions yet. Paste a URL above to get started.",
    allSources: "All sources",
    manualSource: "Manual import",
    allStates: "All states",
    enabled: "Enabled",
    disabled: "Disabled",
    enabledColumn: "Enable",
    enableSelected: "Enable selected",
    disableSelected: "Disable selected",
    enabledCount: "{n} enabled",
    selectedEnabled: "Enabled {n} nodes. Start or restart the service to apply.",
    selectedDisabled: "Disabled {n} nodes. Restart the service to apply.",
    viewSubscriptionNodes: "Choose nodes",
    subscriptionCounts: "{total} nodes · {enabled} enabled",
    updatedAt: "Last successful update: {time}",
    subscriptionImported: "Imported {n} candidates. Choose and enable nodes in the node list.",
    subscriptionUpdated: "Subscription updated: {n} nodes",
    subscriptionSkipped: "Skipped {n} duplicate or unsupported entries",
    confirmDeleteSubscription: "Delete subscription “{name}” and all its nodes? Other subscriptions will be kept.",
    subscriptionDeleted: "Subscription deleted",
    refreshFinished: "Updates finished: {ok} succeeded, {failed} failed",
    refreshRetained: "Update failed. Previously imported nodes have been kept.",
    workspace: "WORKSPACE",
    dashboard: "Overview",
    nodes: "Proxy nodes",
    logs: "Activity logs",
    settings: "Settings",
    local: "Local workspace",
    builtin: "Built-in engines",
    totalNodes: "Total nodes",
    assignedPorts: "Assigned ports",
    healthyNodes: "Reachable nodes",
    engineStatus: "Engine status",
    nodesHint: "Your independent connections",
    healthyHint: "Start service to test connectivity",
    engineHint: "mihomo + Xray · Included",
    nodeList: "Proxy nodes",
    nodeListHint: "Every port supports both HTTP and SOCKS5",
    importNodes: "Import nodes",
    search: "Search name, server or port…",
    allProtocols: "All protocols",
    assign: "Assign ports",
    test: "Test latency",
    delete: "Delete",
    name: "Node name",
    protocol: "Protocol",
    server: "Server",
    port: "Local port",
    address: "Proxy address",
    delay: "Latency",
    addressHint: "Click an address to copy",
    readyTitle: "Engines included. Ready when you are.",
    readyHint:
      "Import your nodes and start the service. PortWeaver handles the rest.",
    viewSettings: "View settings ↗",
    networkSettings: "Network settings",
    settingsHint: "Configure automatic port allocation and access",
    basePort: "Starting port",
    basePortHint: "Allocate sequential ports to unassigned nodes",
    allowLan: "Allow LAN access",
    lanHint:
      "Other devices on your network can connect using this computer’s IP",
    restartHint: "Restart the service to apply changes",
    save: "Save settings",
    builtinHint: "Offline ready · Automatic loading · Integrity checks",
    managed: "Managed automatically",
    preferences: "Preferences",
    preferencesHint: "Language and window close behavior",
    openPreferences: "Open preferences ↗",
    logsHint: "Live output from mihomo and Xray",
    pause: "Pause updates",
    resume: "Resume updates",
    copyLogs: "Copy logs",
    importHint: "Paste one share link per line. Duplicate links are skipped.",
    importFooter: "XHTTP supported, engine selected automatically",
    import: "Import nodes",
    importFirst: "＋ Import your first node",
    offline: "Local service unavailable. Reconnecting…",
    dirty: "Configuration changed. Restart the service to apply.",
    apply: "Apply now",
    stop: "Stop",
    dashboardTitle: "Proxy overview",
    nodesTitle: "Your connections",
    logsTitle: "Activity logs",
    settingsTitle: "Application settings",
    dashboardSub: "One node. One port. Every connection in its place.",
    nodesSub: "Manage nodes and assign a local port to every connection.",
    logsSub: "Inspect engine output and troubleshoot your connections.",
    settingsSub: "Make the workspace fit your workflow.",
    start: "Start service",
    restart: "Restart service",
    starting: "Applying…",
    running: "Service running",
    stopped: "Service stopped",
    ready: "Ready",
    missing: "Not bundled",
    unit: "",
    portHint: "Auto-assign from {n}",
    summary: "{n} nodes in total",
    filtered: "Showing {n} of {total} nodes",
    emptyTitle: "Your first connection starts here",
    emptyText:
      "Import share links to create a dedicated proxy port for each node.",
    noMatch: "No matching nodes",
    noMatchHint: "Try another keyword or protocol filter.",
    auto: "Auto",
    unassigned: "Unassigned",
    untested: "Not tested",
    failed: "Failed",
    testing: "Testing…",
    copied: "Copied",
    copyFailed: "Copy failed. Select and copy manually.",
    requestFailed: "Request failed",
    started: "Proxy service started",
    stoppedToast: "Proxy service stopped",
    assigned: "Assigned {n} ports",
    tested: "Latency tests completed",
    saved: "Settings saved",
    deleted: "Deleted {n} nodes",
    confirmDelete: "Delete {n} selected nodes?",
    imported: "Imported {n} nodes",
    skipped: "Skipped {n} duplicates",
    importFailed: "{n} failed",
    logEmpty:
      "No logs yet. Import nodes and start the service to see activity.",
    logRefresh: "Updates every 2 seconds",
    logPaused: "Updates paused",
    coreNormal: "Standard protocols and local ports",
    coreXhttp: "Automatic XHTTP support",
    buildMissing: "Engines are missing. Please use a full release build.",
    connectionLost: "Connection lost",
    portInvalid:
      "Port must be an integer from 0–55535 (0 for automatic assignment)",
  },
};
function lang() {
  return state.language === "en" ? "en" : "zh-CN";
}
function t(key, args = {}) {
  let value = messages[lang()][key] || messages["zh-CN"][key] || key;
  for (const [k, v] of Object.entries(args))
    value = value.replaceAll("{" + k + "}", v);
  return value;
}
// 所有来自节点的文本在写入 HTML 前转义；事件使用委托绑定，避免拼接可执行代码。
function esc(value) {
  return String(value ?? "").replace(
    /[&<>"']/g,
    (c) =>
      ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[
        c
      ],
  );
}
function toast(message, error = false) {
  const el = $("toast");
  el.textContent = message;
  el.className = error ? "error" : "";
  el.style.display = "block";
  clearTimeout(el.timer);
  el.timer = setTimeout(() => (el.style.display = "none"), 4000);
}
async function request(path, body) {
  const options =
    body === undefined
      ? {}
      : {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(body),
        };
  const response = await fetch(path, options);
  const data = await response.json();
  if (!response.ok) throw Error(data.error || t("requestFailed"));
  return data;
}
function setView(next) {
  view = next;
  document
    .querySelectorAll("[data-pages]")
    .forEach((el) => (el.hidden = !el.dataset.pages.split(" ").includes(view)));
  document.querySelectorAll("[data-view]").forEach((el) => {
    el.classList.toggle("active", el.dataset.view === view);
    el.setAttribute(
      "aria-current",
      el.dataset.view === view ? "page" : "false",
    );
  });
  applyText();
  if (view === "logs") refreshLogs();
}
function applyText() {
  document.documentElement.lang = lang();
  document.title = lang() === "en" ? "PortWeaver" : "PortWeaver · 多端口代理";
  document
    .querySelectorAll("[data-i18n]")
    .forEach((el) => (el.textContent = t(el.dataset.i18n)));
  document
    .querySelectorAll("[data-placeholder]")
    .forEach((el) => (el.placeholder = t(el.dataset.placeholder)));
  $("pageTitle").textContent = t(view + "Title");
  $("pageSubtitle").textContent = t(view + "Sub");
  $("breadcrumb").textContent = t(view);
  $("languageButton").textContent = lang() === "en" ? "中文" : "EN";
  $("pauseLogs").textContent = t(logsPaused ? "resume" : "pause");
  $("logStatus").textContent = t(logsPaused ? "logPaused" : "logRefresh");
  renderStatus();
}
function visibleNodes() {
  const q = $("searchBox").value.toLowerCase().trim(),
    protocol = $("protocolFilter").value, source = $("sourceFilter").value, enabled = $("enabledFilter").value;
  return (state.nodes || []).filter(
    (n) =>
      (!protocol || n.protocol === protocol) &&
      (!source || (source === "manual" ? !n.subscriptionId : n.subscriptionId === source)) &&
      (!enabled || (enabled === "on" ? !n.disabled : n.disabled)) &&
      (!q ||
        `${n.name} ${n.server} ${n.port} ${n.protocol}`
          .toLowerCase()
          .includes(q)),
  );
}
function renderStatus() {
  const nodes = state.nodes || [],
    ready = !!state.cores?.ready;
  $("statusBadge").classList.toggle("on", state.running);
  $("statusText").textContent = t(state.running ? "running" : "stopped");
  $("startText").textContent = t(
    serviceBusy ? "starting" : state.running ? "restart" : "start",
  );
  $("btnStop").hidden = !state.running;
  $("btnStart").disabled =
    serviceBusy || !ready || !nodes.some((n) => !n.disabled && !n.parseErr);
  $("btnStop").disabled = serviceBusy;
  $("btnTest").disabled = testing || !state.running || serviceBusy;
  $("btnTest").textContent = t(testing ? "testing" : "test");
  $("dirtyBanner").hidden = !dirty || !state.running;
  $("applyChanges").disabled = serviceBusy;
  $("statNodes").innerHTML = nodes.length + `<small>${t("unit")}</small>`;
  $("statPorts").innerHTML =
    nodes.filter((n) => !n.disabled && n.port > 0 && !n.parseErr).length +
    `<small>${t("unit")}</small>`;
  $("statHealthy").innerHTML = nodes.some((n) => n.delayMs !== 0)
    ? nodes.filter((n) => n.delayMs > 0).length +
      `<small>/ ${nodes.length}</small>`
    : "—";
  $("statCores").textContent = t(ready ? "ready" : "missing");
  $("statPortsHint").textContent = t("portHint", {
    n: state.settings.basePort || 20001,
  });
  $("navCount").textContent = nodes.length;
  $("coreDot").classList.toggle("warn", !ready);
  $("coreSummary").textContent = ready
    ? (state.cores.items || [])
        .map((c) => (c.name === "xray" ? "Xray" : c.name))
        .join(" + ")
    : t("missing");
  $("platformLabel").textContent =
    state.cores.target === "darwin-arm64"
      ? "macOS · Apple Silicon"
      : state.cores.target || "PortWeaver";
  $("coreDetails").innerHTML = ready
    ? (state.cores.items || [])
        .map(
          (c) =>
            `<div class="core-item"><span class="stat-icon ${c.name === "xray" ? "purple" : "blue"}">◇</span><div><strong>${esc(c.name === "xray" ? "Xray" : c.name)} <span class="muted">${esc(c.version)}</span></strong><small>${t(c.name === "xray" ? "coreXhttp" : "coreNormal")}</small></div><span class="dot"></span></div>`,
        )
        .join("")
    : `<div class="banner error">${esc(state.cores.error || t("buildMissing"))}</div>`;
  updateSelection();
}
function renderNodes(force = false) {
  const nodes = visibleNodes();
  $("emptyHint").hidden = nodes.length > 0;
  $("emptyTitle").textContent = t(
    state.nodes.length ? "noMatch" : "emptyTitle",
  );
  $("emptyText").textContent = t(
    state.nodes.length ? "noMatchHint" : "emptyText",
  );
  $("emptyImport").hidden = state.nodes.length > 0;
  $("tableSummary").textContent =
    nodes.length === state.nodes.length
      ? t("summary", { n: nodes.length })
      : t("filtered", { n: nodes.length, total: state.nodes.length });
  const key = JSON.stringify([nodes, state.subscriptions, lang()]);
  // 轮询不重建正在编辑的行，也不清除用户已勾选的节点，输入与批量操作保持稳定。
  if (
    !force &&
    (key === lastRowsKey || $("nodeRows").contains(document.activeElement))
  )
    return;
  lastRowsKey = key;
  $("nodeRows").innerHTML = nodes
    .map(
      (n) =>
        `<tr data-id="${esc(n.id)}" class="${n.disabled ? "node-disabled" : ""}"><td class="check-cell"><input type="checkbox" class="row-check" aria-label="${esc(t("name") + ": " + n.name)}" ${selected.has(n.id) ? "checked" : ""}></td><td><input type="checkbox" class="switch node-enabled" aria-label="${esc(t("enabledColumn") + ": " + n.name)}" ${!n.disabled ? "checked" : ""} ${n.parseErr ? "disabled" : ""}></td><td><div class="node-name">${esc(n.name)}</div><div class="node-meta">${esc(sourceName(n))} · ${esc(n.core === "xray" ? "Xray" : "mihomo")}</div>${n.parseErr ? `<div class="err">${esc(n.parseErr)}</div>` : ""}</td><td><span class="proto ${["vless", "vmess", "trojan", "ss", "hysteria2", "vless-xhttp"].includes(n.protocol) ? n.protocol : ""}">${esc(n.protocol)}</span></td><td class="server" title="${esc(n.server)}:${n.remote}">${esc(n.server)}:${n.remote}</td><td><input class="port-input" type="number" min="0" max="55535" value="${n.port || ""}" placeholder="${t("auto")}" aria-label="${esc(n.name + " " + t("port"))}"></td><td>${n.port ? `<button class="copy-address" data-address="127.0.0.1:${n.port}" title="${t("addressHint")}">127.0.0.1:${n.port}<span>⧉</span></button>` : `<span class="muted">${t("unassigned")}</span>`}</td><td>${n.delayMs > 0 ? `<span class="delay-ok">${n.delayMs} ms</span>` : n.delayMs === -1 ? `<span class="delay-bad">${t("failed")}</span>` : `<span class="muted">${t("untested")}</span>`}</td></tr>`,
    )
    .join("");
  updateSelection();
}
function updateSelection() {
  const nodes = visibleNodes(),
    count = nodes.filter((n) => selected.has(n.id)).length;
  $("chkAll").checked = nodes.length > 0 && count === nodes.length;
  $("chkAll").indeterminate = count > 0 && count < nodes.length;
  $("btnDelete").disabled = selected.size === 0;
  $("btnEnable").disabled = selected.size === 0;
  $("btnDisable").disabled = selected.size === 0;
  $("enabledSummary").textContent = t("enabledCount", {n: state.nodes.filter(n => !n.disabled && !n.parseErr).length});
  $("selectedCount").textContent = selected.size ? ` (${selected.size})` : "";
}
async function refresh() {
  if (refreshing) return;
  refreshing = true;
  try {
    const next = await request("/api/state");
    next.nodes = next.nodes || [];
    next.subscriptions = next.subscriptions || [];
    const configKey = JSON.stringify([
      next.settings,
      next.configurationRevision,
    ]);
    if (lastConfigKey && lastConfigKey !== configKey && next.running)
      dirty = true;
    if (!next.running) dirty = false;
    lastConfigKey = configKey;
    state = next;
    for (const id of selected)
      if (!state.nodes.some((n) => n.id === id)) selected.delete(id);
    $("offlineBanner").hidden = true;
    applyText();
    renderSources();
    renderNodes();
    renderSubscriptions();
    if (!settingsLoaded) {
      $("setBasePort").value = state.settings.basePort || 20001;
      $("setAllowLan").checked = !!state.settings.allowLan;
      settingsLoaded = true;
    }
  } catch (error) {
    $("offlineBanner").hidden = false;
    $("btnStart").disabled = true;
    $("btnStop").disabled = true;
  } finally {
    refreshing = false;
  }
}
async function service(action) {
  if (serviceBusy) return;
  serviceBusy = true;
  renderStatus();
  try {
    await request("/api/" + action, {});
    dirty = false;
    lastConfigKey = "";
    toast(t(action === "start" ? "started" : "stoppedToast"));
  } catch (e) {
    toast(e.message, true);
  } finally {
    serviceBusy = false;
    await refresh();
  }
}
async function copy(text) {
  try {
    if (navigator.clipboard) {
      await navigator.clipboard.writeText(text);
    } else {
      throw Error();
    }
  } catch (e) {
    // WebKit 某些版本没有 Clipboard API；同步复制作为原生窗口和旧浏览器的兼容回退。
    const field = document.createElement("textarea");
    field.value = text;
    field.style.position = "fixed";
    field.style.opacity = "0";
    document.body.append(field);
    field.select();
    const ok = document.execCommand("copy");
    field.remove();
    if (!ok) {
      toast(t("copyFailed"), true);
      return;
    }
  }
  toast(t("copied"));
}
async function refreshLogs() {
  if (logsPaused || view !== "logs") return;
  try {
    const result = await request("/api/logs");
    logs = result.logs || [];
    const box = $("logBox"),
      bottom = box.scrollTop + box.clientHeight >= box.scrollHeight - 30;
    box.textContent = logs.length ? logs.join("\n") : t("logEmpty");
    if (bottom) box.scrollTop = box.scrollHeight;
  } catch (e) {
    $("logStatus").textContent = t("connectionLost");
  }
}
// 使用完成后再安排的轮询，慢请求不会叠加，切换页面也不会丢失选择或输入。
async function pollState() {
  await refresh();
  setTimeout(pollState, 3000);
}
async function pollLogs() {
  await refreshLogs();
  setTimeout(pollLogs, 2000);
}
document
  .querySelectorAll("[data-view]")
  .forEach((el) =>
    el.addEventListener("click", () => setView(el.dataset.view)),
  );
$("openSettings").onclick = () => setView("settings");
$("openSubscriptions").onclick = () => setView("subscriptions");
$("themeButton").onclick = () => {
  const theme =
    document.documentElement.dataset.theme === "dark" ? "light" : "dark";
  document.documentElement.dataset.theme = theme;
  localStorage.setItem("mpp-theme", theme);
};
$("languageButton").onclick = async () => {
  try {
    await request("/api/language", {
      language: lang() === "en" ? "zh-CN" : "en",
    });
    await refresh();
  } catch (e) {
    toast(e.message, true);
  }
};
$("btnStart").onclick = () => service("start");
$("applyChanges").onclick = () => service("start");
$("btnStop").onclick = () => service("stop");
$("searchBox").oninput = () => renderNodes(true);
$("protocolFilter").onchange = () => renderNodes(true);
$("sourceFilter").onchange = () => renderNodes(true);
$("enabledFilter").onchange = () => renderNodes(true);
$("chkAll").onchange = (event) => {
  for (const n of visibleNodes()) {
    if (event.target.checked) selected.add(n.id);
    else selected.delete(n.id);
  }
  renderNodes(true);
};
$("nodeRows").addEventListener("change", async (event) => {
  const row = event.target.closest("tr");
  if (!row) return;
  const id = row.dataset.id;
  if (event.target.matches(".row-check")) {
    if (event.target.checked) selected.add(id);
    else selected.delete(id);
    updateSelection();
    return;
  }
  if (event.target.matches(".node-enabled")) {
    await enableNodes([id], event.target.checked);
    return;
  }
  if (event.target.matches(".port-input")) {
    const value = Number(event.target.value);
    if (!Number.isInteger(value) || value < 0 || value > 55535) {
      toast(t("portInvalid"), true);
      return;
    }
    try {
      await request("/api/update", { id, port: value });
      await refresh();
    } catch (e) {
      toast(e.message, true);
    }
  }
});
$("nodeRows").addEventListener("click", (event) => {
  const target = event.target.closest("[data-address]");
  if (target) copy(target.dataset.address);
});
$("btnAssign").onclick = async () => {
  try {
    const r = await request("/api/assign", {});
    toast(t("assigned", { n: r.assigned }));
    await refresh();
  } catch (e) {
    toast(e.message, true);
  }
};
$("btnTest").onclick = async () => {
  testing = true;
  renderStatus();
  try {
    await request("/api/test", {});
    toast(t("tested"));
  } catch (e) {
    toast(e.message, true);
  } finally {
    testing = false;
    await refresh();
  }
};
$("btnDelete").onclick = async () => {
  if (!confirm(t("confirmDelete", { n: selected.size }))) return;
  try {
    const r = await request("/api/delete", { ids: [...selected] });
    selected.clear();
    toast(t("deleted", { n: r.removed }));
    await refresh();
  } catch (e) {
    toast(e.message, true);
  }
};
function openImport() {
  $("importResult").hidden = true;
  $("importDialog").showModal();
  $("importBox").focus();
}
$("openImport").onclick = openImport;
$("emptyImport").onclick = openImport;
$("closeImport").onclick = () => $("importDialog").close();
$("importForm").onsubmit = async (event) => {
  event.preventDefault();
  $("btnImport").disabled = true;
  try {
    const r = await request("/api/import", { links: $("importBox").value });
    const result = [t("imported", { n: r.added })];
    if (r.skipped) result.push(t("skipped", { n: r.skipped }));
    if (r.failed?.length)
      result.push(t("importFailed", { n: r.failed.length }), ...r.failed);
    $("importResult").textContent = result.join("\n");
    $("importResult").hidden = false;
    if (!r.failed?.length && r.added) {
      $("importBox").value = "";
      $("importDialog").close();
      toast(result.join(" · "));
    }
    await refresh();
  } catch (e) {
    toast(e.message, true);
  } finally {
    $("btnImport").disabled = false;
  }
};
$("settingsForm").onsubmit = async (event) => {
  event.preventDefault();
  try {
    await request("/api/settings", {
      basePort: Number($("setBasePort").value),
      allowLan: $("setAllowLan").checked,
    });
    toast(t("saved"));
    await refresh();
  } catch (e) {
    toast(e.message, true);
  }
};
$("pauseLogs").onclick = () => {
  logsPaused = !logsPaused;
  applyText();
  if (!logsPaused) refreshLogs();
};
$("copyLogs").onclick = () => copy(logs.join("\n"));
window.addEventListener("pagehide", () => {
  navigator.sendBeacon("/api/ui-closed");
});
setView("dashboard");
pollState();
pollLogs();

function sourceName(node) {
  return state.subscriptions.find(s => s.id === node.subscriptionId)?.name || t("manualSource");
}
function renderSources() {
  const source = $("sourceFilter"), previous = source.value;
  const options = `<option value="">${esc(t("allSources"))}</option><option value="manual">${esc(t("manualSource"))}</option>` + state.subscriptions.map(s => `<option value="${esc(s.id)}">${esc(s.name)}</option>`).join("");
  if (source.innerHTML !== options) {
    source.innerHTML = options;
    source.value = [...source.options].some(o => o.value === previous) ? previous : "";
  }
  const protocol = $("protocolFilter"), oldProtocol = protocol.value;
  const protocolOptions = `<option value="">${esc(t("allProtocols"))}</option>` + [...new Set(state.nodes.map(n => n.protocol).filter(Boolean))].sort().map(p => `<option value="${esc(p)}">${esc(p)}</option>`).join("");
  if (protocol.innerHTML !== protocolOptions) { protocol.innerHTML = protocolOptions; protocol.value = [...protocol.options].some(o => o.value === oldProtocol) ? oldProtocol : ""; }
}
function renderSubscriptions() {
  const key = JSON.stringify([state.subscriptions, state.nodes.map(n=>[n.id,n.subscriptionId,n.disabled]), [...subscriptionBusy], lang()]);
  $("noSubscriptions").hidden = state.subscriptions.length > 0;
  $("refreshSubscriptions").disabled = !state.subscriptions.length || subscriptionBusy.size > 0 || updatingAllSubscriptions;
  $("btnSubscribe").disabled = addingSubscription;
  $("btnSubscribe").textContent = t(addingSubscription ? "importingSubscription" : "importSubscription");
  if (key === lastSubscriptionKey) return;
  lastSubscriptionKey = key;
  $("subscriptionList").innerHTML = state.subscriptions.map(s => {
    const nodes = state.nodes.filter(n=>n.subscriptionId === s.id), busy = subscriptionBusy.has(s.id);
    let host = "";
    try { host = new URL(s.url).hostname; } catch (_) { /* 旧文件损坏时仍可删除该订阅。 */ }
    const time = new Date(s.updatedAt).toLocaleString(lang());
    return `<article class="subscription-item" data-subscription="${esc(s.id)}"><div class="subscription-info"><strong>${esc(s.name)}</strong><span class="sub-count">${esc(t("subscriptionCounts",{total:nodes.length,enabled:nodes.filter(n=>!n.disabled).length}))}</span><p>${esc(host)} · ${esc(s.format)} · ${esc(t("updatedAt",{time}))}</p>${s.lastError ? `<div class="err">${esc(s.lastError)} · ${esc(t("refreshRetained"))}</div>` : ""}${s.skipped ? `<details><summary class="sub-warning">${esc(t("subscriptionSkipped",{n:s.skipped}))}</summary>${(s.warnings || []).map(w=>`<div>${esc(w)}</div>`).join("")}</details>` : ""}</div><div class="subscription-actions"><button class="button" data-sub-action="view">${t("viewSubscriptionNodes")}</button><button class="button" data-sub-action="refresh" ${busy ? "disabled" : ""}>${t(busy ? "subscriptionRefreshing" : "refreshSubscription")}</button><button class="button subtle danger" data-sub-action="delete" ${busy ? "disabled" : ""}>${t("delete")}</button></div></article>`;
  }).join("");
}
async function enableNodes(ids, enabled) {
  try {
    const r = await request("/api/nodes/enabled", {ids, enabled});
    toast(t(enabled ? "selectedEnabled" : "selectedDisabled", {n:r.updated}));
    await refresh();
  } catch (e) { toast(e.message,true); await refresh(); }
  // change 事件期间行可能仍持有焦点；主动重绘才能让失败时的开关恢复服务端状态。
  renderNodes(true);
}
$("btnEnable").onclick = () => enableNodes([...selected],true);
$("btnDisable").onclick = () => enableNodes([...selected],false);
$("subscriptionForm").onsubmit = async event => {
  event.preventDefault();
  if (addingSubscription) return;
  addingSubscription = true;
  $("subscriptionResult").hidden = true;
  renderSubscriptions();
  try {
    const r = await request("/api/subscriptions/add", {name:$("subscriptionName").value,url:$("subscriptionURL").value.trim()});
    $("subscriptionName").value = "";
    $("subscriptionURL").value = "";
    const messages = [t("subscriptionImported", {n:r.count})];
    if (r.subscription.skipped) messages.push(t("subscriptionSkipped",{n:r.subscription.skipped}));
    $("subscriptionResult").textContent = messages.join("\n");
    $("subscriptionResult").hidden = false;
    await refresh();
  } catch (e) {
    $("subscriptionResult").textContent = e.message;
    $("subscriptionResult").hidden = false;
  } finally { addingSubscription = false; renderSubscriptions(); }
};
async function updateSubscription(id, quiet = false) {
  if (subscriptionBusy.has(id)) return false;
  subscriptionBusy.add(id);
  renderSubscriptions();
  try {
    const r = await request("/api/subscriptions/refresh",{id});
    if (!quiet) toast(t("subscriptionUpdated",{n:r.count}));
    return true;
  } catch (e) { if (!quiet) toast(e.message,true); return false; }
  finally { subscriptionBusy.delete(id); await refresh(); renderSubscriptions(); }
}
$("subscriptionList").onclick = async event => {
  const button = event.target.closest("[data-sub-action]");
  if (!button) return;
  const id = button.closest("[data-subscription]").dataset.subscription;
  if (button.dataset.subAction === "view") {
    $("sourceFilter").value = id;
    $("searchBox").value = "";
    $("protocolFilter").value = "";
    $("enabledFilter").value = "";
    setView("nodes");
    renderNodes(true);
  } else if (button.dataset.subAction === "refresh") await updateSubscription(id);
  else {
    const sub = state.subscriptions.find(s=>s.id===id);
    if (!sub || !confirm(t("confirmDeleteSubscription",{name:sub.name}))) return;
    subscriptionBusy.add(id); renderSubscriptions();
    try { await request("/api/subscriptions/delete",{id}); toast(t("subscriptionDeleted")); await refresh(); }
    catch (e) { toast(e.message,true); }
    finally { subscriptionBusy.delete(id); renderSubscriptions(); }
  }
};
$("refreshSubscriptions").onclick = async () => {
  // 串行请求便于逐项显示结果，并避免向多个提供商同时发起大量请求。
  if (updatingAllSubscriptions) return;
  updatingAllSubscriptions = true;
  $("refreshSubscriptions").disabled = true;
  let ok = 0, failed = 0;
  for (const s of [...state.subscriptions]) { if (await updateSubscription(s.id,true)) ok++; else failed++; }
  updatingAllSubscriptions = false;
  renderSubscriptions();
  toast(t("refreshFinished",{ok,failed}),failed>0);
};
