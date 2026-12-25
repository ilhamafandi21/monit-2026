const connectionList = document.querySelector("#connection-list");
const emptyState = document.querySelector("#empty-state");
const connectionCount = document.querySelector("#connection-count");
const form = document.querySelector("#connection-form");
const testConnectionButton = document.querySelector("#test-connection");
const runButton = document.querySelector("#run-button");
const toggleCreateButton = document.querySelector("#toggle-create");
const resultsSection = document.querySelector("#results-section");
const resultsList = document.querySelector("#results-list");
const resultsSummary = document.querySelector("#results-summary");
const runCheckedAt = document.querySelector("#run-checked-at");
const historyList = document.querySelector("#history-list");
const historyEmpty = document.querySelector("#history-empty");
const historyPagination = document.querySelector("#history-pagination");
const historyPreviousButton = document.querySelector("#history-previous");
const historyNextButton = document.querySelector("#history-next");
const historyPageLabel = document.querySelector("#history-page-label");
const toggleAllButton = document.querySelector("#toggle-all");
const refreshHistoryButton = document.querySelector("#refresh-history");
const historyDeletePeriod = document.querySelector("#history-delete-period");
const deleteHistoryButton = document.querySelector("#delete-history");
const toast = document.querySelector("#toast");
const workspaceList = document.querySelector("#workspace-list");
const createWorkspaceButton = document.querySelector("#create-workspace");
const runAllButton = document.querySelector("#run-all-button");
const cancelCreateButton = document.querySelector("#cancel-create");
const moduleTabs = [...document.querySelectorAll(".module-tab")];
const pageModuleRoutes = {
  "/monitoring-ssh": "ssh-module",
  "/url-checker": "url-checker-module",
  "/dbeaver-connection": "db-console-module",
  "/report": "report-module",
  "/manajemen-user": "admin-module",
};
const modulePageRoutes = Object.fromEntries(Object.entries(pageModuleRoutes).map(([path, module]) => [module, path]));
const sshModule = document.querySelector("#ssh-module");
const urlCheckerModule = document.querySelector("#url-checker-module");
const dbConsoleModule = document.querySelector("#db-console-module");
const reportModuleSection = document.querySelector("#report-module");
const adminModule = document.querySelector("#admin-module");
const currentUserLabel = document.querySelector("#current-user-name");
const logoutButton = document.querySelector("#logout-button");
const themeToggleButton = document.querySelector("#theme-toggle");
const urlList = document.querySelector("#url-list");
const loadURLsButton = document.querySelector("#load-urls");
const saveURLsButton = document.querySelector("#save-urls");
const runURLCheckButton = document.querySelector("#run-url-check");
const urlCheckedAt = document.querySelector("#url-checked-at");
const urlHistoryList = document.querySelector("#url-history-list");
const urlRunResults = document.querySelector("#url-run-results");
const urlHistoryEmpty = document.querySelector("#url-history-empty");
const urlHistoryPagination = document.querySelector("#url-history-pagination");
const urlHistoryPreviousButton = document.querySelector("#url-history-previous");
const urlHistoryNextButton = document.querySelector("#url-history-next");
const urlHistoryPageLabel = document.querySelector("#url-history-page-label");
const refreshURLHistoryButton = document.querySelector("#refresh-url-history");
const urlHistoryDeletePeriod = document.querySelector("#url-history-delete-period");
const deleteURLHistoryButton = document.querySelector("#delete-url-history");
const copyURLErrorsButton = document.querySelector("#copy-url-errors");
const copyAllURLsButton = document.querySelector("#copy-all-urls");

let connections = [];
let toastTimer;
let activeWorkspaceId = localStorage.getItem("sshmonitor.workspace") || "default";
let workspaceStorageKey = "sshmonitor.workspace";
let workspaces = [];
const runControllers = new Map();
let runAllActive = false;
let runAllController = null;
let historyPage = 1;
let historyTotal = 0;
const historyPageSize = 15;
let latestResults = [];
let latestRunAt = null;
let latestRunWorkspaceId = null;
let latestRunGeneration = 0;
window.currentUser = null;

function updateThemeToggle() {
  const isLight = document.documentElement.dataset.theme === "light";
  themeToggleButton.textContent = isLight ? "Tema gelap" : "Tema terang";
  themeToggleButton.setAttribute("aria-label", isLight ? "Ganti ke tema gelap" : "Ganti ke tema terang");
}

themeToggleButton.addEventListener("click", () => {
  const theme = document.documentElement.dataset.theme === "light" ? "dark" : "light";
  document.documentElement.dataset.theme = theme;
  try { localStorage.setItem("sshmonitor.theme", theme); } catch {}
  updateThemeToggle();
});
updateThemeToggle();

async function request(path, options = {}) {
  const { workspaceId = activeWorkspaceId, ...fetchOptions } = options;
  const response = await fetch(path, {
    ...fetchOptions,
    headers: { "Content-Type": "application/json", ...fetchOptions.headers, "X-Workspace-ID": workspaceId },
  });
  if (response.status === 401) {
    window.location.assign("/");
    throw new Error("Sesi berakhir. Silakan login kembali.");
  }
  if (!response.ok) {
    let message = `Request failed (${response.status})`;
    try {
      message = (await response.json()).error || message;
    } catch {}
    throw new Error(message);
  }
  return response.status === 204 ? null : response.json();
}

function notify(message) {
  toast.textContent = message;
  toast.classList.add("visible");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => toast.classList.remove("visible"), 3200);
}

function addText(parent, tag, className, value) {
  const element = document.createElement(tag);
  if (className) element.className = className;
  element.textContent = value;
  parent.append(element);
  return element;
}

function addPasswordToggle(input) {
  const wrapper = document.createElement("div");
  wrapper.className = "password-control";
  input.replaceWith(wrapper);
  wrapper.append(input);
  const toggle = document.createElement("button");
  toggle.type = "button";
  toggle.className = "password-toggle";
  toggle.setAttribute("aria-label", "Tampilkan password");
  toggle.title = "Tampilkan password";
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("aria-hidden", "true");
  const outline = document.createElementNS("http://www.w3.org/2000/svg", "path");
  outline.setAttribute("d", "M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12Z");
  outline.setAttribute("fill", "none");
  outline.setAttribute("stroke", "currentColor");
  outline.setAttribute("stroke-width", "1.7");
  const pupil = document.createElementNS("http://www.w3.org/2000/svg", "circle");
  pupil.setAttribute("cx", "12");
  pupil.setAttribute("cy", "12");
  pupil.setAttribute("r", "3");
  pupil.setAttribute("fill", "none");
  pupil.setAttribute("stroke", "currentColor");
  pupil.setAttribute("stroke-width", "1.7");
  svg.append(outline, pupil);
  toggle.append(svg);
  toggle.addEventListener("click", () => {
    const visible = input.type === "password";
    input.type = visible ? "text" : "password";
    toggle.setAttribute("aria-label", visible ? "Sembunyikan password" : "Tampilkan password");
    toggle.title = visible ? "Sembunyikan password" : "Tampilkan password";
  });
  wrapper.append(toggle);
  return wrapper;
}

const createPasswordToggle = addPasswordToggle(form.elements.namedItem("password")).querySelector("button");

function renderConnections() {
  connectionList.replaceChildren();
  connectionCount.textContent = String(connections.length);
  emptyState.hidden = connections.length !== 0;
  toggleAllButton.hidden = connections.length === 0;

  for (const connection of connections) {
    const item = document.createElement("div");
    item.className = "connection-item";
    const chip = document.createElement("div");
    chip.className = "connection-chip";

    const checkbox = document.createElement("input");
    checkbox.type = "checkbox";
    checkbox.className = "connection-checkbox";
    checkbox.value = connection.id;
    checkbox.setAttribute("aria-label", `Pilih ${connection.label}`);
    chip.append(checkbox);
    addText(chip, "span", "connection-address", `${connection.username}@${connection.host}:${connection.port}`);
    addText(chip, "span", "connection-command-badge", connection.command);

    const editor = document.createElement("div");
    editor.className = "profile-editor";
    editor.hidden = true;

    const edit = document.createElement("button");
    edit.type = "button";
    edit.className = "chip-icon-button";
    edit.textContent = "âœŽ";
    edit.title = `Edit ${connection.label}`;
    edit.setAttribute("aria-label", edit.title);
    edit.setAttribute("aria-expanded", "false");
    edit.addEventListener("click", async () => {
      const openEditor = editor.hidden;
      if (openEditor && connection.hasPassword && !connection.passwordLoaded) {
        edit.disabled = true;
        try {
          const credential = await request(`/api/connections/${encodeURIComponent(connection.id)}/credentials`);
          connection.storedPassword = credential.password;
          connection.passwordLoaded = true;
        } catch (error) {
          notify(error.message);
          return;
        } finally {
          edit.disabled = false;
        }
      }
      editor.hidden = !openEditor;
      edit.setAttribute("aria-expanded", String(!editor.hidden));
      if (!editor.hidden) {
        password.value = connection.storedPassword || "";
      } else {
        password.type = "password";
        passwordToggle.setAttribute("aria-label", "Tampilkan password");
        passwordToggle.title = "Tampilkan password";
      }
    });
    chip.append(edit);

    const clone = document.createElement("button");
    clone.type = "button";
    clone.className = "chip-icon-button";
    clone.textContent = "\u29c9";
    clone.title = `Clone ${connection.label}`;
    clone.setAttribute("aria-label", clone.title);
    clone.addEventListener("click", () => cloneConnection(connection));
    chip.append(clone);

    const remove = document.createElement("button");
    remove.type = "button";
    remove.className = "chip-icon-button chip-delete";
    remove.textContent = "\u00d7";
    remove.title = `Hapus ${connection.label}`;
    remove.setAttribute("aria-label", remove.title);
    remove.addEventListener("click", () => removeConnection(connection));
    chip.append(remove);
    item.append(chip);

    const editForm = document.createElement("form");
    editForm.className = "profile-edit-form";
    const grid = document.createElement("div");
    grid.className = "profile-edit-grid";
    const addField = (title, name, value, type = "text") => {
      const label = document.createElement("label");
      label.append(document.createTextNode(title));
      const input = document.createElement("input");
      input.name = name;
      input.type = type;
      input.value = value;
      input.required = true;
      if (name === "host") { input.maxLength = 15; input.inputMode = "decimal"; }
      if (name === "username") input.maxLength = 64;
      if (name === "port") { input.min = "1"; input.max = "65535"; }
      label.append(input);
      grid.append(label);
      return input;
    };
    addField("IP address", "host", connection.host);
    addField("Username", "username", connection.username);
    const password = addField("Password SSH", "password", connection.storedPassword || "", "password");
    password.autocomplete = "new-password";
    password.maxLength = 1024;
    password.required = !connection.hasPassword;
    password.placeholder = connection.hasPassword ? "Password tersimpan" : "Password diperlukan";
    const passwordToggle = addPasswordToggle(password).querySelector("button");
    addField("Port SSH", "port", String(connection.port), "number");
    editForm.append(grid);
    const commandLabel = document.createElement("label");
    commandLabel.className = "profile-edit-command";
    commandLabel.append(document.createTextNode("Command koneksi"));
    const command = document.createElement("textarea");
    command.name = "command";
    command.rows = 2;
    command.maxLength = 4096;
    command.required = true;
    command.value = connection.command;
    commandLabel.append(command);
    editForm.append(commandLabel);
    const editActions = document.createElement("div");
    editActions.className = "profile-edit-actions";
    const cancel = document.createElement("button");
    cancel.type = "button";
    cancel.className = "button button-muted";
    cancel.textContent = "Batal";
    cancel.addEventListener("click", () => {
      editForm.elements.namedItem("host").value = connection.host;
      editForm.elements.namedItem("username").value = connection.username;
      password.value = connection.storedPassword || "";
      editForm.elements.namedItem("port").value = String(connection.port);
      editForm.elements.namedItem("command").value = connection.command;
      password.type = "password";
      passwordToggle.setAttribute("aria-label", "Tampilkan password");
      passwordToggle.title = "Tampilkan password";
      editor.hidden = true;
      edit.setAttribute("aria-expanded", "false");
    });
    editActions.append(cancel);
    const save = document.createElement("button");
    save.type = "submit";
    save.className = "button button-muted";
    save.textContent = "Simpan perubahan";
    editActions.append(save);
    editForm.append(editActions);
    editForm.addEventListener("submit", (event) => {
      event.preventDefault();
      updateConnection(connection, new FormData(editForm));
    });
    editor.append(editForm);
    item.append(editor);
    connectionList.append(item);
  }
}

function cloneConnection(connection) {
  form.elements.host.value = connection.host;
  form.elements.username.value = connection.username;
  form.elements.password.value = "";
  form.elements.port.value = String(connection.port);
  form.elements.command.value = connection.command;
  form.hidden = false;
  form.elements.host.focus();
  form.scrollIntoView({ behavior: "smooth", block: "nearest" });
  notify("Form clone siap diedit. Masukkan password untuk koneksi baru.");
}

async function loadConnections() {
  if (!activeWorkspaceId) {
    connections = [];
    renderConnections();
    return;
  }
  try {
    const data = await request("/api/connections");
    connections = data.connections || [];
    renderConnections();
  } catch (error) {
    notify(error.message);
  }
}

async function loadHistory(page = historyPage) {
  if (!activeWorkspaceId) {
    historyPage = 1;
    historyTotal = 0;
    renderHistory([]);
    historyPagination.hidden = true;
    historyPageLabel.textContent = "Buat workspace untuk mulai menyimpan riwayat";
    return;
  }
  try {
    const data = await request(`/api/history?page=${page}&limit=${historyPageSize}`);
    historyPage = data.page || 1;
    historyTotal = data.total || 0;
    renderHistory(data.history || []);
    const pageCount = Math.max(1, Math.ceil(historyTotal / historyPageSize));
    historyPagination.hidden = historyTotal <= historyPageSize;
    historyPageLabel.textContent = `Halaman ${historyPage} dari ${pageCount} - ${historyTotal} riwayat`;
    historyPreviousButton.disabled = historyPage <= 1;
    historyNextButton.disabled = historyPage >= pageCount;
  } catch (error) {
    notify(error.message);
  }
}

async function removeConnection(connection) {
  const confirmed = window.confirm(`Hapus koneksi ${connection.username}@${connection.host}:${connection.port}?`);
  if (!confirmed) return;

  try {
    await request(`/api/connections/${encodeURIComponent(connection.id)}`, { method: "DELETE" });
    connections = connections.filter((item) => item.id !== connection.id);
    renderConnections();
    notify("Koneksi dihapus.");
  } catch (error) {
    notify(error.message);
  }
}

async function updateConnection(connection, values) {
  const updated = {
    host: values.get("host").trim(),
    username: values.get("username").trim(),
    password: values.get("password"),
    port: Number(values.get("port")),
    command: values.get("command").trim(),
  };
  try {
    await request(`/api/connections/${encodeURIComponent(connection.id)}`, {
      method: "PUT",
      body: JSON.stringify(updated),
    });
    connection.host = updated.host;
    connection.label = updated.host;
    connection.username = updated.username;
    connection.port = updated.port;
    connection.command = updated.command;
    if (updated.password) {
      connection.hasPassword = true;
      connection.storedPassword = updated.password;
      connection.passwordLoaded = true;
    }
    renderConnections();
    notify("Semua perubahan koneksi tersimpan.");
  } catch (error) {
    notify(error.message);
  }
}

form.addEventListener("submit", async (event) => {
  event.preventDefault();
  const values = new FormData(form);
  const connection = {
    host: values.get("host").trim(),
    username: values.get("username").trim(),
    password: values.get("password"),
    port: Number(values.get("port")),
    command: values.get("command").trim(),
  };
  const submit = form.querySelector('button[type="submit"]');
  submit.disabled = true;
  try {
    const added = await request("/api/connections", {
      method: "POST",
      body: JSON.stringify(connection),
    });
    connections.push({ ...added, hasPassword: true });
    renderConnections();
    form.reset();
    form.elements.port.value = "22";
    form.hidden = true;
    notify("Server berhasil ditambahkan.");
  } catch (error) {
    notify(error.message);
  } finally {
    submit.disabled = false;
  }
});

testConnectionButton.addEventListener("click", async () => {
  if (!form.reportValidity()) return;
  const values = new FormData(form);
  const connection = {
    host: values.get("host").trim(),
    username: values.get("username").trim(),
    password: values.get("password"),
    port: Number(values.get("port")),
  };
  testConnectionButton.disabled = true;
  testConnectionButton.textContent = "Testingâ€¦";
  try {
    const result = await request("/api/test-connection", {
      method: "POST",
      body: JSON.stringify(connection),
    });
    if (!result.success) throw new Error(result.error || "Koneksi SSH gagal.");
    notify(`Koneksi SSH berhasil (${result.durationMs} ms).`);
  } catch (error) {
    notify(error.message);
  } finally {
    testConnectionButton.disabled = false;
    testConnectionButton.textContent = "Test Connection";
  }
});

toggleCreateButton.addEventListener("click", () => {
  form.hidden = !form.hidden;
  if (!form.hidden) form.elements.host.focus();
});

toggleAllButton.addEventListener("click", () => {
  const boxes = [...document.querySelectorAll(".connection-checkbox")];
  const shouldCheck = boxes.some((box) => !box.checked);
  boxes.forEach((box) => { box.checked = shouldCheck; });
  toggleAllButton.innerHTML = shouldCheck ? "â˜ Deselect all" : "â˜‘ Select all";
});

runButton.addEventListener("click", async () => {
  if (runControllers.has(activeWorkspaceId)) {
    runControllers.get(activeWorkspaceId).abort();
    return;
  }
  const ids = [...document.querySelectorAll(".connection-checkbox:checked")].map((box) => box.value);
  if (ids.length === 0) {
    notify("Pilih minimal satu koneksi.");
    return;
  }

  latestRunGeneration += 1;
  runButton.disabled = true;
  runButton.innerHTML = '<span class="run-symbol">â—Œ</span> Running';
  resultsSection.hidden = false;
  resultsList.replaceChildren();
  resultsSummary.textContent = `${ids.length} server diproses`;
  runCheckedAt.textContent = "Pemeriksaan sedang berjalan...";

  const workspaceId = activeWorkspaceId;
  const controller = new AbortController();
  runControllers.set(workspaceId, controller);
  runButton.disabled = false;
  runButton.textContent = "Cancel";
  renderWorkspaceMenu();

  try {
    const data = await request("/api/run", {
      workspaceId,
      signal: controller.signal,
      method: "POST",
      body: JSON.stringify({ ids }),
    });
    if (workspaceId === activeWorkspaceId) {
      renderResults(data.results || [], data.runAt);
      await loadHistory(1);
    }
  } catch (error) {
    if (error.name === "AbortError") {
      if (workspaceId === activeWorkspaceId) resultsSummary.textContent = "Pemeriksaan dibatalkan";
    } else {
      notify(error.message);
      if (workspaceId === activeWorkspaceId) resultsSummary.textContent = "Pemeriksaan gagal";
    }
  } finally {
    runControllers.delete(workspaceId);
    renderWorkspaceMenu();
    runButton.disabled = false;
    runButton.innerHTML = '<span class="run-symbol">â–¶</span> Run';
  }
});

refreshHistoryButton.addEventListener("click", () => loadHistory());
historyPreviousButton.addEventListener("click", () => loadHistory(Math.max(1, historyPage - 1)));
historyNextButton.addEventListener("click", () => loadHistory(historyPage + 1));

cancelCreateButton.addEventListener("click", () => {
  form.reset();
  form.elements.port.value = "22";
  form.elements.namedItem("password").type = "password";
  createPasswordToggle.setAttribute("aria-label", "Tampilkan password");
  createPasswordToggle.title = "Tampilkan password";
  form.hidden = true;
});

deleteHistoryButton.addEventListener("click", async () => {
  const period = historyDeletePeriod.value;
  const periodLabel = historyDeletePeriod.selectedOptions[0].textContent;
  const workspace = workspaces.find((item) => item.id === activeWorkspaceId);
  const workspaceTitle = workspace?.title || "workspace ini";
  if (!window.confirm(`Hapus riwayat ${periodLabel.toLowerCase()} dari ${workspaceTitle}? Tindakan ini tidak dapat dibatalkan.`)) return;
  deleteHistoryButton.disabled = true;
  try {
    const result = await request(`/api/history?period=${encodeURIComponent(period)}`, { method: "DELETE" });
    await loadHistory(1);
    notify(`${result.deleted} baris riwayat dihapus.`);
  } catch (error) {
    notify(error.message);
  } finally {
    deleteHistoryButton.disabled = false;
  }
});

async function loadWorkspaces() {
  const data = await request("/api/workspaces");
  workspaces = data.workspaces || [];
  if (!workspaces.some((workspace) => workspace.id === activeWorkspaceId)) activeWorkspaceId = workspaces[0]?.id || "";
  localStorage.setItem(workspaceStorageKey, activeWorkspaceId);
  renderWorkspaceMenu();
}

function renderWorkspaceMenu() {
  workspaceList.replaceChildren();
  for (const workspace of workspaces) {
    const item = document.createElement("div");
    item.className = `workspace-item${workspace.id === activeWorkspaceId ? " active" : ""}`;
    const open = document.createElement("button");
    open.type = "button";
    open.className = "workspace-open";
    open.textContent = workspace.title;
    open.setAttribute("aria-pressed", String(workspace.id === activeWorkspaceId));
    open.addEventListener("click", () => selectWorkspace(workspace.id));
    item.append(open);
    const rename = document.createElement("button");
    rename.type = "button";
    rename.className = "workspace-rename";
    rename.textContent = "Edit";
    rename.title = `Edit judul workspace ${workspace.title}`;
    rename.setAttribute("aria-label", rename.title);
    rename.addEventListener("click", () => renameWorkspace(workspace));
    item.append(rename);
    const run = document.createElement("button");
    run.type = "button";
    run.className = "workspace-run";
    const running = runControllers.has(workspace.id);
    run.textContent = running ? "Cancel" : "Run";
    run.setAttribute("aria-label", `${running ? "Cancel" : "Run"} ${workspace.title}`);
    run.addEventListener("click", () => running ? runControllers.get(workspace.id)?.abort() : runWholeWorkspace(workspace));
    item.append(run);
    const remove = document.createElement("button");
    remove.type = "button";
    remove.className = "workspace-delete";
    remove.textContent = "X";
    remove.title = `Hapus workspace ${workspace.title}`;
    remove.setAttribute("aria-label", remove.title);
    remove.disabled = running;
    remove.addEventListener("click", () => deleteWorkspace(workspace));
    item.append(remove);
    workspaceList.append(item);
  }
  runAllButton.textContent = runAllActive ? "Cancel All" : "Run All";
  runAllButton.disabled = !runAllActive && workspaces.length === 0;
  const hasActiveWorkspace = workspaces.some((workspace) => workspace.id === activeWorkspaceId);
  runButton.disabled = !hasActiveWorkspace;
  toggleCreateButton.disabled = !hasActiveWorkspace;
  runButton.innerHTML = runControllers.has(activeWorkspaceId)
    ? '<span class="run-symbol">Ã¢â€”Å’</span> Cancel'
    : '<span class="run-symbol">Ã¢â€“Â¶</span> Run';
}

async function renameWorkspace(workspace) {
  const title = window.prompt("Judul workspace:", workspace.title);
  if (title === null || !title.trim() || title.trim() === workspace.title) return;
  try {
    await request(`/api/workspaces/${encodeURIComponent(workspace.id)}`, {
      method: "PUT",
      body: JSON.stringify({ title: title.trim() }),
    });
    workspace.title = title.trim();
    renderWorkspaceMenu();
    notify("Judul workspace diperbarui.");
  } catch (error) {
    notify(error.message);
  }
}

async function deleteWorkspace(workspace) {
  const confirmed = window.confirm("Hapus workspace " + workspace.title + " beserta semua koneksi dan riwayat pemeriksaan? Tindakan ini tidak dapat dibatalkan.");
  if (!confirmed) return;
  try {
    await request(`/api/workspaces/${encodeURIComponent(workspace.id)}`, { method: "DELETE" });
    if (activeWorkspaceId === workspace.id) {
      resultsSection.hidden = true;
    }
    await loadWorkspaces();
    await Promise.all([loadConnections(), loadHistory(1)]);
    notify("Workspace dihapus.");
  } catch (error) {
    notify(error.message);
  }
}

function selectWorkspace(id) {
  if (activeWorkspaceId === id) return;
  activeWorkspaceId = id;
  localStorage.setItem(workspaceStorageKey, activeWorkspaceId);
  renderWorkspaceMenu();
  resultsSection.hidden = true;
  loadConnections();
  loadHistory(1);
}

async function runWholeWorkspace(workspace, batchSignal) {
  try {
    const data = await request("/api/connections", { workspaceId: workspace.id, signal: batchSignal });
    if (batchSignal?.aborted) return;
    const ids = (data.connections || []).map((connection) => connection.id);
    if (ids.length === 0) {
      notify(`${workspace.title}: belum ada koneksi.`);
      return;
    }
    await runWorkspace(workspace.id, ids, workspace.id === activeWorkspaceId);
  } catch (error) {
    if (error.name !== "AbortError") notify(error.message);
  }
}

async function runWorkspace(workspaceId, ids, renderActive) {
  if (runControllers.has(workspaceId)) return;
  const controller = new AbortController();
  runControllers.set(workspaceId, controller);
  renderWorkspaceMenu();
  if (renderActive) {
    latestRunGeneration += 1;
    resultsSection.hidden = false;
    resultsList.replaceChildren();
    resultsSummary.textContent = `${ids.length} server diproses`;
    runCheckedAt.textContent = "Pemeriksaan sedang berjalan...";
  }
  try {
    const data = await request("/api/run", {
      workspaceId,
      signal: controller.signal,
      method: "POST",
      body: JSON.stringify({ ids }),
    });
    if (renderActive && workspaceId === activeWorkspaceId) renderResults(data.results || [], data.runAt);
    if (workspaceId === activeWorkspaceId) await loadHistory(1);
  } catch (error) {
    if (error.name === "AbortError") {
      if (renderActive && workspaceId === activeWorkspaceId) resultsSummary.textContent = "Pemeriksaan dibatalkan";
    } else {
      notify(error.message);
      if (renderActive && workspaceId === activeWorkspaceId) resultsSummary.textContent = "Pemeriksaan gagal";
    }
  } finally {
    runControllers.delete(workspaceId);
    renderWorkspaceMenu();
  }
}

runAllButton.addEventListener("click", async () => {
  if (runAllActive) {
    runAllController?.abort();
    for (const controller of runControllers.values()) controller.abort();
    runAllActive = false;
    runAllController = null;
    renderWorkspaceMenu();
    return;
  }
  runAllActive = true;
  const batchController = new AbortController();
  runAllController = batchController;
  renderWorkspaceMenu();
  await Promise.all(workspaces.map((workspace) => runWholeWorkspace(workspace, batchController.signal)));
  if (runAllController === batchController) {
    runAllActive = false;
    runAllController = null;
    renderWorkspaceMenu();
  }
});

createWorkspaceButton.addEventListener("click", async () => {
  const title = window.prompt("Judul workspace baru:");
  if (title === null || !title.trim()) return;
  createWorkspaceButton.disabled = true;
  try {
    const workspace = await request("/api/workspaces", { method: "POST", body: JSON.stringify({ title }) });
    activeWorkspaceId = workspace.id;
    localStorage.setItem(workspaceStorageKey, activeWorkspaceId);
    await loadWorkspaces();
    await Promise.all([loadConnections(), loadHistory(1)]);
    resultsSection.hidden = true;
    notify("Workspace dibuat.");
  } catch (error) {
    notify(error.message);
  } finally {
    createWorkspaceButton.disabled = false;
  }
});

function renderResults(results, runAt) {
  resultsList.replaceChildren();
  latestResults = results;
  latestRunAt = runAt || new Date().toISOString();
  latestRunWorkspaceId = activeWorkspaceId;
  latestRunGeneration += 1;
  runCheckedAt.textContent = `Pemeriksaan: ${formatDateTime(latestRunAt)}`;
  const succeeded = results.filter((result) => result.success).length;
  resultsSummary.textContent = `${succeeded}/${results.length} berhasil`;

  for (const result of results) {
    const card = document.createElement("article");
    card.className = `output-card${result.success ? " success" : " failure"}`;
    const connection = connections.find((item) => item.id === result.id);
    const title = connection
      ? `${connection.username}@${connection.host}`
      : result.label;
    const header = document.createElement("div");
    header.className = "output-header";
    addText(header, "strong", "", title);
    const actions = document.createElement("div");
    actions.className = "output-actions";
    const copy = document.createElement("button");
    copy.type = "button";
    copy.className = "copy-output";
    copy.textContent = "â–£";
    copy.title = "Salin output";
    copy.setAttribute("aria-label", "Salin output");
    actions.append(copy);
    const refresh = document.createElement("button");
    refresh.type = "button";
    refresh.className = "copy-output refresh-result";
    refresh.textContent = String.fromCharCode(0x21bb);
    refresh.title = "Jalankan ulang pemeriksaan untuk server ini";
    refresh.setAttribute("aria-label", refresh.title);
    refresh.addEventListener("click", () => rerunResult(result, refresh));
    actions.append(refresh);
    header.append(actions);
    card.append(header);

    const content = result.output || result.error || "Tidak ada output.";
    const output = addText(card, "pre", "terminal-output", content);
    if (result.truncated) {
      addText(card, "div", "result-error", "Output dipotong karena melebihi batas ukuran.");
    }
    addText(card, "span", "result-checked-at", `Diperiksa: ${formatDateTime(result.checkedAt || latestRunAt)}`);
    addText(card, "span", "result-time", `${result.check} Â· ${result.durationMs} ms`);
    copy.addEventListener("click", async () => {
      try {
        await navigator.clipboard.writeText(output.textContent);
        notify("Output disalin.");
      } catch {
        notify("Tidak dapat menyalin output.");
      }
    });
    resultsList.append(card);
  }
}

function formatDateTime(value) {
  return new Date(value).toLocaleString("id-ID", { dateStyle: "medium", timeStyle: "medium" });
}

async function rerunResult(result, button) {
  const workspaceId = activeWorkspaceId;
  const generation = latestRunGeneration;
  button.disabled = true;
  button.textContent = "...";
  try {
    const data = await request("/api/run", {
      workspaceId,
      method: "POST",
      body: JSON.stringify({ ids: [result.id] }),
    });
    if (workspaceId !== activeWorkspaceId || workspaceId !== latestRunWorkspaceId || generation !== latestRunGeneration) return;
    const updated = data.results?.[0];
    if (!updated) return;
    latestResults = latestResults.map((item) => item.id === updated.id ? updated : item);
    renderResults(latestResults, data.runAt);
    await loadHistory(1);
  } catch (error) {
    notify(error.message);
  } finally {
    if (button.isConnected) {
      button.disabled = false;
      button.textContent = String.fromCharCode(0x21bb);
    }
  }
}

function renderHistory(entries) {
  historyList.replaceChildren();
  historyEmpty.hidden = entries.length !== 0;
  for (const entry of entries) {
    const card = document.createElement("article");
    card.className = `result-card history-card${entry.success ? " success" : ""}`;
    addText(card, "span", "result-indicator", "");
    const name = document.createElement("div");
    name.className = "result-name";
    addText(name, "strong", "", entry.label);
    addText(name, "span", "", `${entry.check} Â· ${entry.host}`);
    card.append(name);

    const output = document.createElement("div");
    if (entry.output) addText(output, "div", "result-output", entry.output);
    if (entry.error) addText(output, "div", "result-error", entry.error);
    if (entry.truncated) addText(output, "div", "result-error", "Output dipotong karena melebihi batas ukuran.");
    if (!entry.output && !entry.error) addText(output, "div", "result-output", "Tidak ada output.");
    card.append(output);

    const time = new Date(entry.createdAt);
    addText(card, "span", "result-time", `${time.toLocaleString("id-ID")} Â· ${entry.durationMs} ms`);
    historyList.append(card);
  }
}

let urlRunController = null;
let latestURLResults = [];
let urlHistoryPage = 1;
let urlHistoryTotal = 0;
const urlHistoryPageSize = 15;

moduleTabs.forEach((tab) => {
  tab.addEventListener("click", () => {
    if (tab.hidden) return;
    const activeModule = tab.dataset.module;
    const pagePath = modulePageRoutes[activeModule];
    if (pagePath && window.location.pathname !== pagePath) window.history.pushState({}, "", pagePath);
    [sshModule, urlCheckerModule, dbConsoleModule, reportModuleSection, adminModule].forEach((section) => {
      section.hidden = section.id !== activeModule;
    });
    moduleTabs.forEach((item) => {
      const active = item === tab;
      item.classList.toggle("active", active);
      item.setAttribute("aria-pressed", String(active));
    });
    document.title = `${tab.textContent.trim()} - SSH Monitor`;
    if (activeModule === "url-checker-module") loadURLChecker();
    if (activeModule === "db-console-module") loadDBConnections();
    if (activeModule === "report-module") window.loadReportTree?.();
    if (activeModule === "admin-module") loadAdminUsers();
  });
});

window.addEventListener("popstate", () => {
  const module = pageModuleRoutes[window.location.pathname] || "ssh-module";
  const tab = moduleTabs.find((item) => item.dataset.module === module && !item.hidden);
  if (tab) tab.click();
});

logoutButton.addEventListener("click", async () => {
  logoutButton.disabled = true;
  try {
    await request("/api/auth/logout", { method: "POST" });
  } catch {}
  window.location.assign("/");
});

async function initializeAuthenticatedApp() {
  try {
    const user = await request("/api/auth/me");
    window.currentUser = user;
    workspaceStorageKey = `sshmonitor.workspace.${user.id}`;
    const savedWorkspace = localStorage.getItem(workspaceStorageKey);
    const legacyWorkspace = user.isAdmin ? localStorage.getItem("sshmonitor.workspace") : "";
    activeWorkspaceId = savedWorkspace || legacyWorkspace || "default";
    currentUserLabel.textContent = `${user.username}${user.isAdmin ? " Â· Administrator" : ""}`;
    const moduleGrantByID = {
      "ssh-module": "monitoring-ssh",
      "url-checker-module": "url-checker",
      "db-console-module": "dbeaver-connection",
      "report-module": "report",
    };
    for (const tab of moduleTabs) {
      if (tab.hasAttribute("data-admin-only")) tab.hidden = !user.isAdmin;
      else tab.hidden = !user.isAdmin && !(user.modules || []).includes(moduleGrantByID[tab.dataset.module]);
    }
    const defaultTab = moduleTabs.find((tab) => !tab.hidden);
    if (!defaultTab) return;
    const requestedModule = pageModuleRoutes[window.location.pathname];
    const activeTab = moduleTabs.find((tab) => !tab.hidden && tab.dataset.module === requestedModule) || defaultTab;
    activeTab.click();
    if (activeTab.dataset.module === "ssh-module") {
      await loadWorkspaces();
      await Promise.all([loadConnections(), loadHistory()]);
    }
  } catch (error) {
    notify(error.message);
  }
}

initializeAuthenticatedApp();

function enteredURLs() {
  return urlList.value.split(/\r?\n/).map((value) => value.trim()).filter(Boolean);
}

async function loadURLChecker() {
  try {
    const saved = await request("/api/url-checker/urls");
    urlList.value = (saved.urls || []).join("\n");
    await loadURLHistory(1);
  } catch (error) {
    notify(error.message);
  }
}

async function loadURLHistory(page = urlHistoryPage) {
  try {
    const data = await request(`/api/url-checker/history?page=${page}`);
    urlHistoryPage = data.page || 1;
    urlHistoryTotal = data.total || 0;
    renderURLHistory(data.history || []);
    const pageCount = Math.max(1, Math.ceil(urlHistoryTotal / urlHistoryPageSize));
    urlHistoryPagination.hidden = urlHistoryTotal <= urlHistoryPageSize;
    urlHistoryPageLabel.textContent = `Halaman ${urlHistoryPage} dari ${pageCount} - ${urlHistoryTotal} riwayat`;
    urlHistoryPreviousButton.disabled = urlHistoryPage <= 1;
    urlHistoryNextButton.disabled = urlHistoryPage >= pageCount;
    if (urlHistoryPage === 1 && data.history?.[0]) {
      urlCheckedAt.textContent = `Pemeriksaan terakhir: ${new Date(data.history[0].checkedAt).toLocaleString("id-ID")}`;
    }
  } catch (error) {
    notify(error.message);
  }
}

function renderURLHistory(entries) {
  urlHistoryEmpty.hidden = entries.length !== 0;
  renderURLRows(urlHistoryList, entries);
}

function renderURLRows(container, entries) {
  container.replaceChildren();
  const orderedEntries = [...entries].sort((left, right) => Number(left.success) - Number(right.success));
  for (const [index, entry] of orderedEntries.entries()) {
    const card = document.createElement("article");
    card.className = `result-card${entry.success ? " success" : " failure"}`;
    addText(card, "span", "result-indicator", "");
    const name = document.createElement("div");
    name.className = "result-name";
    const link = document.createElement("a");
    link.className = "url-link";
    link.href = entry.url;
    link.target = "_blank";
    link.rel = "noopener noreferrer";
    link.textContent = `${index + 1}. ${entry.url}`;
    name.append(link);
    const status = entry.statusCode ? `HTTP ${entry.statusCode}` : "Gagal terhubung";
    addText(name, "span", `url-status ${entry.success ? "success" : "failure"}`, entry.error || status);
    card.append(name);
    const checkedAt = new Date(entry.checkedAt).toLocaleString("id-ID");
    addText(card, "span", "result-time", `${checkedAt} Â· ${entry.durationMs} ms`);
    container.append(card);
  }
}

loadURLsButton.addEventListener("click", async () => {
  loadURLsButton.disabled = true;
  try {
    const data = await request("/api/url-checker/urls");
    urlList.value = (data.urls || []).join("\n");
    notify(`${data.urls.length} URL dimuat.`);
  } catch (error) {
    notify(error.message);
  } finally {
    loadURLsButton.disabled = false;
  }
});

saveURLsButton.addEventListener("click", async () => {
  saveURLsButton.disabled = true;
  try {
    const data = await request("/api/url-checker/urls", {
      method: "PUT",
      body: JSON.stringify({ urls: enteredURLs() }),
    });
    urlList.value = (data.urls || []).join("\n");
    document.querySelector(".url-more-menu").open = false;
    notify(`${data.urls.length} URL disimpan.`);
  } catch (error) {
    notify(error.message);
  } finally {
    saveURLsButton.disabled = false;
  }
});

runURLCheckButton.addEventListener("click", async () => {
  if (urlRunController) {
    urlRunController.abort();
    return;
  }
  const urls = enteredURLs();
  if (urls.length === 0) {
    notify("Masukkan minimal satu URL.");
    return;
  }
  const controller = new AbortController();
  urlRunController = controller;
  runURLCheckButton.textContent = "Running Â· Batalkan";
  runURLCheckButton.disabled = false;
  saveURLsButton.disabled = true;
  urlCheckedAt.textContent = "Pemeriksaan sedang berjalan...";
  latestURLResults = [];
  urlRunResults.replaceChildren();
  updateURLCopyButtons();
  try {
    const data = await request("/api/url-checker/run", {
      method: "POST",
      body: JSON.stringify({ urls }),
      signal: controller.signal,
    });
    urlCheckedAt.textContent = `Diperiksa: ${new Date(data.runAt).toLocaleString("id-ID")}`;
    latestURLResults = data.results || [];
    renderURLRows(urlRunResults, latestURLResults);
    updateURLCopyButtons();
    const failed = latestURLResults.filter((result) => !result.success).length;
    notify(`Pemeriksaan selesai: ${latestURLResults.length - failed} berhasil, ${failed} gagal.`);
    await loadURLHistory(1);
  } catch (error) {
    if (error.name === "AbortError") {
      urlCheckedAt.textContent = "Pemeriksaan dibatalkan";
      notify("Pemeriksaan URL dibatalkan.");
    } else {
      urlCheckedAt.textContent = "Pemeriksaan gagal";
      notify(error.message);
    }
  } finally {
    urlRunController = null;
    runURLCheckButton.textContent = "Jalankan pemeriksaan";
    saveURLsButton.disabled = false;
  }
});

refreshURLHistoryButton.addEventListener("click", () => loadURLHistory(urlHistoryPage));
urlHistoryPreviousButton.addEventListener("click", () => loadURLHistory(Math.max(1, urlHistoryPage - 1)));
urlHistoryNextButton.addEventListener("click", () => loadURLHistory(urlHistoryPage + 1));

deleteURLHistoryButton.addEventListener("click", async () => {
  const period = urlHistoryDeletePeriod.value;
  const label = urlHistoryDeletePeriod.selectedOptions[0].textContent;
  if (!window.confirm(`Hapus riwayat URL Checker ${label.toLowerCase()}? Tindakan ini tidak dapat dibatalkan.`)) return;
  deleteURLHistoryButton.disabled = true;
  try {
    const result = await request(`/api/url-checker/history?period=${encodeURIComponent(period)}`, { method: "DELETE" });
    await loadURLHistory(1);
    notify(`${result.deleted} baris riwayat URL dihapus.`);
  } catch (error) {
    notify(error.message);
  } finally {
    deleteURLHistoryButton.disabled = false;
  }
});

function updateURLCopyButtons() {
  copyAllURLsButton.disabled = latestURLResults.length === 0;
  copyURLErrorsButton.disabled = !latestURLResults.some((result) => !result.success);
}

async function copyURLText(value, successMessage) {
  try {
    await navigator.clipboard.writeText(value);
    notify(successMessage);
  } catch {
    notify("Tidak dapat menyalin ke clipboard.");
  }
}

copyAllURLsButton.addEventListener("click", () => {
  const urls = latestURLResults.map((result) => result.url).join("\n");
  if (urls) copyURLText(urls, "Semua URL berhasil disalin.");
});

copyURLErrorsButton.addEventListener("click", () => {
  const failed = latestURLResults.filter((result) => !result.success);
  const lines = failed.map((result) => {
    const summary = (result.error || (result.statusCode ? `HTTP ${result.statusCode}` : "Pemeriksaan gagal"))
      .replace(/\s+/g, " ")
      .trim();
    const shortError = summary.length > 180 ? `${summary.slice(0, 177)}...` : summary;
    return `${result.url} â€” ${shortError}`;
  });
  if (lines.length) copyURLText(lines.join("\n"), `${lines.length} URL gagal beserta error disalin.`);
});
