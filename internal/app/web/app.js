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
const historyList = document.querySelector("#history-list");
const historyEmpty = document.querySelector("#history-empty");
const toggleAllButton = document.querySelector("#toggle-all");
const refreshHistoryButton = document.querySelector("#refresh-history");
const toast = document.querySelector("#toast");
const workspaceList = document.querySelector("#workspace-list");
const createWorkspaceButton = document.querySelector("#create-workspace");
const runAllButton = document.querySelector("#run-all-button");

let connections = [];
let toastTimer;
let activeWorkspaceId = localStorage.getItem("sshmonitor.workspace") || "default";
let workspaces = [];
const runControllers = new Map();
let runAllActive = false;
let runAllController = null;

async function request(path, options = {}) {
  const { workspaceId = activeWorkspaceId, ...fetchOptions } = options;
  const response = await fetch(path, {
    ...fetchOptions,
    headers: { "Content-Type": "application/json", ...fetchOptions.headers, "X-Workspace-ID": workspaceId },
  });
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
    edit.textContent = "✎";
    edit.title = `Edit ${connection.label}`;
    edit.setAttribute("aria-label", edit.title);
    edit.setAttribute("aria-expanded", "false");
    edit.addEventListener("click", () => {
      editor.hidden = !editor.hidden;
      edit.setAttribute("aria-expanded", String(!editor.hidden));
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

    if (!connection.hasPassword) {
      const credentialForm = document.createElement("form");
      credentialForm.className = "credential-entry";
      const password = document.createElement("input");
      password.type = "password";
      password.autocomplete = "new-password";
      password.placeholder = "Password SSH untuk disimpan";
      password.required = true;
      password.setAttribute("aria-label", `Password SSH ${connection.host}`);
      const savePassword = document.createElement("button");
      savePassword.type = "submit";
      savePassword.className = "button button-muted";
      savePassword.textContent = "Simpan password";
      credentialForm.append(password, savePassword);
      credentialForm.addEventListener("submit", (event) => {
        event.preventDefault();
        setSessionPassword(connection, password.value);
      });
      editor.append(credentialForm);
    }

    const commandForm = document.createElement("form");
    commandForm.className = "profile-command";
    const command = document.createElement("textarea");
    command.rows = 1;
    command.maxLength = 4096;
    command.required = true;
    command.value = connection.command;
    command.setAttribute("aria-label", `Command ${connection.host}`);
    const saveCommand = document.createElement("button");
    saveCommand.type = "submit";
    saveCommand.className = "button button-muted";
    saveCommand.textContent = "Simpan command";
    commandForm.append(command, saveCommand);
    commandForm.addEventListener("submit", (event) => {
      event.preventDefault();
      updateConnectionCommand(connection, command.value);
    });
    editor.append(commandForm);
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
  try {
    const data = await request("/api/connections");
    connections = data.connections || [];
    renderConnections();
  } catch (error) {
    notify(error.message);
  }
}

async function loadHistory() {
  try {
    const data = await request("/api/history?limit=50");
    renderHistory(data.history || []);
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

async function setSessionPassword(connection, password) {
  try {
    await request(`/api/connections/${encodeURIComponent(connection.id)}/credentials`, {
      method: "POST",
      body: JSON.stringify({ password }),
    });
    connection.hasPassword = true;
    renderConnections();
    notify("Password tersimpan aman dan akan tersedia setelah restart.");
  } catch (error) {
    notify(error.message);
  }
}

async function updateConnectionCommand(connection, command) {
  try {
    await request(`/api/connections/${encodeURIComponent(connection.id)}/command`, {
      method: "PUT",
      body: JSON.stringify({ command }),
    });
    connection.command = command.trim();
    renderConnections();
    notify("Command koneksi tersimpan di PostgreSQL.");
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
  testConnectionButton.textContent = "Testing…";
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
  toggleAllButton.innerHTML = shouldCheck ? "☐ Deselect all" : "☑ Select all";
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

  runButton.disabled = true;
  runButton.innerHTML = '<span class="run-symbol">◌</span> Running';
  resultsSection.hidden = false;
  resultsList.replaceChildren();
  resultsSummary.textContent = `${ids.length} server diproses`;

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
      renderResults(data.results || []);
      await loadHistory();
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
    runButton.innerHTML = '<span class="run-symbol">▶</span> Run';
  }
});

refreshHistoryButton.addEventListener("click", loadHistory);

async function loadWorkspaces() {
  const data = await request("/api/workspaces");
  workspaces = data.workspaces || [];
  if (!workspaces.some((workspace) => workspace.id === activeWorkspaceId)) activeWorkspaceId = "default";
  localStorage.setItem("sshmonitor.workspace", activeWorkspaceId);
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
    remove.title = workspace.id === "default" ? "Default workspace tidak dapat dihapus" : `Hapus workspace ${workspace.title}`;
    remove.setAttribute("aria-label", remove.title);
    remove.disabled = workspace.id === "default" || running;
    remove.addEventListener("click", () => deleteWorkspace(workspace));
    item.append(remove);
    workspaceList.append(item);
  }
  runAllButton.textContent = runAllActive ? "Cancel All" : "Run All";
  runAllButton.disabled = !runAllActive && workspaces.length === 0;
  runButton.innerHTML = runControllers.has(activeWorkspaceId)
    ? '<span class="run-symbol">â—Œ</span> Cancel'
    : '<span class="run-symbol">â–¶</span> Run';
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
      activeWorkspaceId = "default";
      localStorage.setItem("sshmonitor.workspace", activeWorkspaceId);
      resultsSection.hidden = true;
    }
    await loadWorkspaces();
    await Promise.all([loadConnections(), loadHistory()]);
    notify("Workspace dihapus.");
  } catch (error) {
    notify(error.message);
  }
}

function selectWorkspace(id) {
  if (activeWorkspaceId === id) return;
  activeWorkspaceId = id;
  localStorage.setItem("sshmonitor.workspace", activeWorkspaceId);
  renderWorkspaceMenu();
  resultsSection.hidden = true;
  loadConnections();
  loadHistory();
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
    resultsSection.hidden = false;
    resultsList.replaceChildren();
    resultsSummary.textContent = `${ids.length} server diproses`;
  }
  try {
    const data = await request("/api/run", {
      workspaceId,
      signal: controller.signal,
      method: "POST",
      body: JSON.stringify({ ids }),
    });
    if (renderActive && workspaceId === activeWorkspaceId) renderResults(data.results || []);
    if (workspaceId === activeWorkspaceId) await loadHistory();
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
    localStorage.setItem("sshmonitor.workspace", activeWorkspaceId);
    await loadWorkspaces();
    await Promise.all([loadConnections(), loadHistory()]);
    resultsSection.hidden = true;
    notify("Workspace dibuat.");
  } catch (error) {
    notify(error.message);
  } finally {
    createWorkspaceButton.disabled = false;
  }
});

function renderResults(results) {
  resultsList.replaceChildren();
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
    const copy = document.createElement("button");
    copy.type = "button";
    copy.className = "copy-output";
    copy.textContent = "▣";
    copy.title = "Salin output";
    copy.setAttribute("aria-label", "Salin output");
    header.append(copy);
    card.append(header);

    const content = result.output || result.error || "Tidak ada output.";
    const output = addText(card, "pre", "terminal-output", content);
    if (result.truncated) {
      addText(card, "div", "result-error", "Output dipotong karena melebihi batas ukuran.");
    }
    addText(card, "span", "result-time", `${result.check} · ${result.durationMs} ms`);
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
    addText(name, "span", "", `${entry.check} · ${entry.host}`);
    card.append(name);

    const output = document.createElement("div");
    if (entry.output) addText(output, "div", "result-output", entry.output);
    if (entry.error) addText(output, "div", "result-error", entry.error);
    if (entry.truncated) addText(output, "div", "result-error", "Output dipotong karena melebihi batas ukuran.");
    if (!entry.output && !entry.error) addText(output, "div", "result-output", "Tidak ada output.");
    card.append(output);

    const time = new Date(entry.createdAt);
    addText(card, "span", "result-time", `${time.toLocaleString("id-ID")} · ${entry.durationMs} ms`);
    historyList.append(card);
  }
}

loadWorkspaces().then(() => Promise.all([loadConnections(), loadHistory()])).catch((error) => notify(error.message));
