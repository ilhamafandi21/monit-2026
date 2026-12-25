const reportTree = document.querySelector("#report-tree");
const reportSelectAll = document.querySelector("#report-select-all");
const reportRefreshButton = document.querySelector("#report-refresh");
const reportRunButton = document.querySelector("#report-run");
const reportSelectionCount = document.querySelector("#report-selection-count");
const reportResults = document.querySelector("#report-results");
const reportEmpty = document.querySelector("#report-empty");
const reportRunAt = document.querySelector("#report-run-at");
let reportController = null;

function reportCanAccess(module) {
  const user = window.currentUser;
  return Boolean(user?.isAdmin || user?.modules?.includes(module));
}

function reportText(parent, tag, className, value) {
  const element = document.createElement(tag);
  if (className) element.className = className;
  element.textContent = value;
  parent.append(element);
  return element;
}

function reportModule(title) {
  const details = document.createElement("details");
  details.className = "report-tree-module";
  details.open = true;
  const summary = document.createElement("summary");
  const checkbox = document.createElement("input");
  checkbox.type = "checkbox";
  checkbox.className = "report-group-check";
  checkbox.setAttribute("aria-label", `Pilih semua ${title}`);
  summary.append(checkbox);
  reportText(summary, "span", "", title);
  const children = document.createElement("div");
  children.className = "report-tree-children";
  details.append(summary, children);
  reportTree.append(details);
  return { details, children };
}

function reportNested(parent, title) {
  const details = document.createElement("details");
  details.className = "report-tree-nested";
  details.open = true;
  const summary = document.createElement("summary");
  const checkbox = document.createElement("input");
  checkbox.type = "checkbox";
  checkbox.className = "report-group-check";
  checkbox.setAttribute("aria-label", `Pilih semua ${title}`);
  summary.append(checkbox);
  reportText(summary, "span", "", title);
  const leaves = document.createElement("div");
  leaves.className = "report-tree-leaves";
  details.append(summary, leaves);
  parent.append(details);
  return leaves;
}

function reportLeaf(parent, { title, meta = "", type, workspaceId = "", connectionId = "", queryId = "", url = "" }) {
  const label = document.createElement("label");
  label.className = "report-tree-item";
  const checkbox = document.createElement("input");
  checkbox.type = "checkbox";
  checkbox.className = "report-leaf";
  checkbox.dataset.type = type;
  if (workspaceId) checkbox.dataset.workspaceId = workspaceId;
  if (connectionId) checkbox.dataset.connectionId = connectionId;
  if (queryId) checkbox.dataset.queryId = String(queryId);
  if (url) checkbox.dataset.url = url;
  label.append(checkbox);
  const content = document.createElement("span");
  content.className = "report-tree-label";
  content.append(document.createTextNode(title));
  if (meta) reportText(content, "span", "report-tree-meta", meta);
  label.append(content);
  parent.append(label);
}

function reportEmptySource(parent, text) {
  reportText(parent, "div", "report-empty-source", text);
}

async function loadReportTree() {
  if (!reportTree) return;
  reportTree.replaceChildren();
  reportText(reportTree, "div", "report-empty-source", "Memuat sumber report...");
  try {
    reportTree.replaceChildren();
    await loadSSHReportTree();
    await loadURLReportTree();
    await loadDBReportTree();
    updateReportSelection();
  } catch (error) {
    reportTree.replaceChildren();
    reportEmptySource(reportTree, `Sumber report gagal dimuat: ${error.message}`);
  }
}

async function loadSSHReportTree() {
  const module = reportModule("Monitoring SSH");
  if (!reportCanAccess("monitoring-ssh")) {
    reportEmptySource(module.children, "Akses modul belum diberikan.");
    return;
  }
  try {
    const data = await request("/api/workspaces");
    const workspaces = data.workspaces || [];
    if (!workspaces.length) {
      reportEmptySource(module.children, "Belum ada workspace.");
      return;
    }
    const workspaceData = await Promise.all(workspaces.map(async (workspace) => ({
      workspace,
      data: await request("/api/connections", { workspaceId: workspace.id }),
    })));
    for (const { workspace, data: connectionData } of workspaceData) {
      const leaves = reportNested(module.children, `Workspace: ${workspace.title}`);
      const connections = connectionData.connections || [];
      if (!connections.length) {
        reportEmptySource(leaves, "Tidak ada koneksi SSH di workspace ini.");
        continue;
      }
      for (const connection of connections) {
        reportLeaf(leaves, {
          type: "ssh", workspaceId: workspace.id, connectionId: connection.id,
          title: connection.label || connection.host,
          meta: `${connection.username}@${connection.host} Â· ${connection.command}`,
        });
      }
    }
  } catch (error) {
    reportEmptySource(module.children, `Gagal memuat SSH: ${error.message}`);
  }
}

async function loadURLReportTree() {
  const module = reportModule("URL Checker");
  if (!reportCanAccess("url-checker")) {
    reportEmptySource(module.children, "Akses modul belum diberikan.");
    return;
  }
  try {
    const data = await request("/api/url-checker/urls");
    const urls = data.urls || [];
    if (!urls.length) {
      reportEmptySource(module.children, "Belum ada URL tersimpan.");
      return;
    }
    for (const url of urls) reportLeaf(module.children, { type: "url", url, title: url });
  } catch (error) {
    reportEmptySource(module.children, `Gagal memuat URL: ${error.message}`);
  }
}

async function loadDBReportTree() {
  const module = reportModule("DBeaver Connection");
  if (!reportCanAccess("dbeaver-connection")) {
    reportEmptySource(module.children, "Akses modul belum diberikan.");
    return;
  }
  try {
    const data = await request("/api/db-connections");
    const connections = data.connections || [];
    if (!connections.length) {
      reportEmptySource(module.children, "Belum ada koneksi database.");
      return;
    }
    for (const connection of connections) {
      const leaves = reportNested(module.children, `Koneksi: ${connection.name}`);
      const queries = connection.queries || [];
      if (!queries.length) {
        reportEmptySource(leaves, "Belum ada query tersimpan.");
        continue;
      }
      for (const query of queries) {
        reportLeaf(leaves, {
          type: "db", connectionId: connection.id, queryId: query.id,
          title: query.name,
          meta: query.description || query.query.slice(0, 120).replace(/\s+/g, " "),
        });
      }
    }
  } catch (error) {
    reportEmptySource(module.children, `Gagal memuat database: ${error.message}`);
  }
}

function updateReportSelection() {
  for (const details of reportTree.querySelectorAll("details")) {
    const group = details.querySelector(":scope > summary .report-group-check");
    if (!group) continue;
    const leaves = [...details.querySelectorAll(".report-leaf")];
    const checked = leaves.filter((leaf) => leaf.checked).length;
    group.checked = leaves.length > 0 && checked === leaves.length;
    group.indeterminate = checked > 0 && checked < leaves.length;
  }
  const selectedCount = reportTree.querySelectorAll(".report-leaf:checked").length;
  reportSelectionCount.textContent = `${selectedCount} item dipilih`;
  reportRunButton.disabled = selectedCount === 0 || Boolean(reportController);
}

reportTree.addEventListener("click", (event) => {
  if (event.target.matches(".report-group-check")) event.stopPropagation();
});
reportTree.addEventListener("change", (event) => {
  if (event.target.matches(".report-group-check")) {
    const details = event.target.closest("details");
    for (const checkbox of details.querySelectorAll("input[type=checkbox]")) {
      checkbox.checked = event.target.checked;
      checkbox.indeterminate = false;
    }
  }
  updateReportSelection();
});

reportSelectAll.addEventListener("click", () => {
  const leaves = [...reportTree.querySelectorAll(".report-leaf")];
  const select = leaves.some((leaf) => !leaf.checked);
  for (const leaf of leaves) leaf.checked = select;
  updateReportSelection();
  reportSelectAll.textContent = select ? "Kosongkan pilihan" : "Pilih semua";
});
reportRefreshButton.addEventListener("click", loadReportTree);

function reportLayoutKey() {
  return `sshmonitor.report.layout.${window.currentUser?.id || "guest"}`;
}

function saveReportLayout() {
  const order = [...reportResults.querySelectorAll(".report-result-card")].map((card) => card.dataset.reportKey);
  try { localStorage.setItem(reportLayoutKey(), JSON.stringify(order)); } catch {}
}

function restoreReportLayout() {
  let saved = [];
  try { saved = JSON.parse(localStorage.getItem(reportLayoutKey()) || "[]"); } catch {}
  const rank = new Map(saved.map((key, index) => [key, index]));
  const cards = [...reportResults.querySelectorAll(".report-result-card")];
  cards.sort((left, right) => (rank.get(left.dataset.reportKey) ?? Number.MAX_SAFE_INTEGER) - (rank.get(right.dataset.reportKey) ?? Number.MAX_SAFE_INTEGER));
  for (const card of cards) reportResults.append(card);
}

reportResults.addEventListener("dragstart", (event) => {
  const card = event.target.closest(".report-result-card");
  if (!card) return;
  event.dataTransfer.effectAllowed = "move";
  event.dataTransfer.setData("text/plain", card.dataset.reportKey);
  card.classList.add("dragging");
});
reportResults.addEventListener("dragover", (event) => {
  event.preventDefault();
  const dragging = reportResults.querySelector(".report-result-card.dragging");
  const target = event.target.closest(".report-result-card");
  if (!dragging || !target || target === dragging) return;
  const after = event.clientY > target.getBoundingClientRect().top + target.getBoundingClientRect().height / 2;
  reportResults.insertBefore(dragging, after ? target.nextSibling : target);
});
reportResults.addEventListener("drop", (event) => event.preventDefault());
reportResults.addEventListener("dragend", (event) => {
  event.target.closest(".report-result-card")?.classList.remove("dragging");
  saveReportLayout();
});

function addReportResult({ key, title, kind, success, detail }) {
  const card = document.createElement("article");
  card.className = `report-result-card ${success ? "success" : "failure"}`;
  card.draggable = true;
  card.dataset.reportKey = key;
  const header = document.createElement("div");
  header.className = "report-result-header";
  const titleBlock = document.createElement("div");
  reportText(titleBlock, "h4", "report-result-title", title);
  reportText(titleBlock, "span", "report-result-kind", kind);
  header.append(titleBlock);
  reportText(header, "span", "report-result-status", success ? "BERHASIL" : "GAGAL");
  card.append(header);
  if (detail) reportText(card, "pre", "report-result-detail", detail);
  reportResults.append(card);
  reportEmpty.hidden = true;
}

function reportKey(item) {
  return [item.type, item.workspaceId, item.connectionId, item.queryId, item.url].join("|");
}

function addReportFailure(item, title, error) {
  addReportResult({ key: reportKey(item), title, kind: item.type.toUpperCase(), success: false, detail: error });
}

async function runReportSSH(items, signal) {
  const byWorkspace = new Map();
  for (const item of items) {
    if (!byWorkspace.has(item.workspaceId)) byWorkspace.set(item.workspaceId, []);
    byWorkspace.get(item.workspaceId).push(item);
  }
  for (const [workspaceId, selected] of byWorkspace) {
    try {
      const data = await request("/api/run", {
        method: "POST", workspaceId, signal,
        body: JSON.stringify({ ids: selected.map((item) => item.connectionId) }),
      });
      const results = new Map((data.results || []).map((result) => [result.id, result]));
      for (const item of selected) {
        const result = results.get(item.connectionId);
        if (!result) { addReportFailure(item, "Koneksi SSH", "Hasil pemeriksaan tidak tersedia."); continue; }
        addReportResult({
          key: reportKey(item), title: result.label || result.id, kind: `SSH Â· ${result.check || "pemeriksaan"}`,
          success: result.success, detail: result.error || result.output || "Tidak ada output.",
        });
      }
    } catch (error) {
      if (error.name === "AbortError") throw error;
      for (const item of selected) addReportFailure(item, "Koneksi SSH", error.message);
    }
  }
}

async function runReportURLs(items, signal) {
  for (let start = 0; start < items.length; start += 100) {
    const selected = items.slice(start, start + 100);
    try {
      const data = await request("/api/url-checker/run", {
        method: "POST", signal,
        body: JSON.stringify({ urls: selected.map((item) => item.url) }),
      });
      const results = new Map((data.results || []).map((result) => [result.url, result]));
      for (const item of selected) {
        const result = results.get(item.url);
        if (!result) { addReportFailure(item, item.url, "Hasil pemeriksaan tidak tersedia."); continue; }
        addReportResult({
          key: reportKey(item), title: result.url, kind: "URL CHECKER",
          success: result.success,
          detail: result.error || `HTTP ${result.statusCode} Â· ${result.durationMs} ms`,
        });
      }
    } catch (error) {
      if (error.name === "AbortError") throw error;
      for (const item of selected) addReportFailure(item, item.url, error.message);
    }
  }
}

async function runReportDB(items, signal) {
  if (!items.length) return;
  const connectionsData = await request("/api/db-connections", { signal });
  const connections = new Map((connectionsData.connections || []).map((connection) => [connection.id, connection]));
  for (const item of items) {
    const connection = connections.get(item.connectionId);
    const query = connection?.queries?.find((candidate) => String(candidate.id) === item.queryId);
    if (!connection || !query) {
      addReportFailure(item, "Query database", "Koneksi atau query tidak lagi tersedia.");
      continue;
    }
    try {
      const data = await request(`/api/db-connections/${encodeURIComponent(connection.id)}/queries/${encodeURIComponent(query.id)}/run`, {
        method: "POST", signal,
        body: JSON.stringify({ name: query.name, description: query.description || "", query: query.query || "" }),
      });
      const result = data.result || {};
      const summary = result.columns?.length
        ? `${result.rows?.length || 0} baris Â· ${data.durationMs} ms`
        : `${result.rowsAffected || 0} baris terdampak Â· ${data.durationMs} ms`;
      const detail = data.success ? `${summary}\n${JSON.stringify(result, null, 2)}` : data.error || "Query gagal.";
      addReportResult({ key: reportKey(item), title: `${connection.name} Â· ${query.name}`, kind: "DBEAVER QUERY", success: Boolean(data.success), detail });
    } catch (error) {
      if (error.name === "AbortError") throw error;
      addReportFailure(item, `${connection.name} Â· ${query.name}`, error.message);
    }
  }
}

reportRunButton.addEventListener("click", async () => {
  if (reportController) {
    reportController.abort();
    return;
  }
  const selected = [...reportTree.querySelectorAll(".report-leaf:checked")].map((checkbox) => ({ ...checkbox.dataset }));
  if (!selected.length) {
    notify("Pilih minimal satu item untuk dijalankan.");
    return;
  }
  reportController = new AbortController();
  const { signal } = reportController;
  reportRunButton.textContent = "Batalkan run";
  reportRunButton.disabled = false;
  reportResults.replaceChildren();
  reportEmpty.hidden = true;
  reportRunAt.textContent = `Mulai: ${new Date().toLocaleString("id-ID")}`;
  try {
    await runReportSSH(selected.filter((item) => item.type === "ssh"), signal);
    await runReportURLs(selected.filter((item) => item.type === "url"), signal);
    await runReportDB(selected.filter((item) => item.type === "db"), signal);
    restoreReportLayout();
    reportRunAt.textContent = `Selesai: ${new Date().toLocaleString("id-ID")}`;
    if (!signal.aborted) notify(`Report selesai: ${reportResults.childElementCount} hasil.`);
  } catch (error) {
    if (error.name !== "AbortError") notify(`Report gagal: ${error.message}`);
    reportRunAt.textContent = signal.aborted ? "Run dibatalkan" : "Report gagal";
  } finally {
    reportController = null;
    reportRunButton.textContent = "Run pilihan";
    updateReportSelection();
    if (!reportResults.childElementCount) reportEmpty.hidden = false;
  }
});

window.loadReportTree = loadReportTree;
