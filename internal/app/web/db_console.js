const dbConnectionForm = document.querySelector("#db-connection-form");
const dbConnectionList = document.querySelector("#db-connection-list");
const dbConnectionEmpty = document.querySelector("#db-connection-empty");
const toggleDBFormButton = document.querySelector("#toggle-db-form");
const cancelDBFormButton = document.querySelector("#cancel-db-form");
const dbFormTitle = document.querySelector("#db-form-title");
const testDBFormButton = document.querySelector("#test-db-form");
const selectAllDBConnections = document.querySelector("#db-select-all");
const selectedDBCount = document.querySelector("#db-selected-count");
const runSelectedDBButton = document.querySelector("#db-run-selected");
const runAllDBButton = document.querySelector("#db-run-all");
const runCheckedQueriesButton = document.querySelector("#db-run-checked-queries");
const exportAllDBButton = document.querySelector("#db-export-all");
let dbConnections = [];
let clonedQueries = [];
let dbResultFilterSequence = 0;
const selectedDBConnections = new Set();
const selectedDBQueries = new Map();
let dbConnectionsRunning = false;
let dbConnectionSelectionInitialized = false;

async function loadDBConnections() {
  try {
    const data = await request("/api/db-connections");
    dbConnections = data.connections || [];
    if (!dbConnectionSelectionInitialized) {
      for (const connection of dbConnections) selectedDBConnections.add(connection.id);
      dbConnectionSelectionInitialized = true;
    }
    for (const connection of dbConnections) {
      for (const query of connection.queries || []) {
        const key = dbQueryKey(connection, query);
        if (!selectedDBQueries.has(key)) selectedDBQueries.set(key, true);
      }
    }
    renderDBConnections();
  } catch (error) {
    notify(error.message);
  }
}

function renderDBConnections() {
  dbConnectionList.replaceChildren();
  dbConnectionEmpty.hidden = dbConnections.length > 0;
  for (const id of selectedDBConnections) {
    if (!dbConnections.some((connection) => connection.id === id)) selectedDBConnections.delete(id);
  }
  updateDBSelectionControls();

  for (const connection of dbConnections) {
    const oracleConnection = connection.type === "oracle";
    const card = document.createElement("article");
    card.className = "db-connection-card";
    card.dataset.connectionId = connection.id;
    const header = document.createElement("div");
    header.className = "db-connection-card-header";
    const select = document.createElement("input");
    select.type = "checkbox";
    select.className = "db-connection-checkbox";
    select.checked = selectedDBConnections.has(connection.id);
    select.setAttribute("aria-label", `Pilih koneksi ${connection.name}`);
    select.addEventListener("change", () => {
      if (select.checked) selectedDBConnections.add(connection.id);
      else selectedDBConnections.delete(connection.id);
      updateDBSelectionControls();
    });
    header.append(select);
    const info = document.createElement("div");
    info.className = "db-connection-info";
    addText(info, "strong", "", `${connection.name} Â· ${connection.type.toUpperCase()}`);
    addText(info, "span", "", `${connection.username}@${connection.host}:${connection.port}/${connection.database}`);
    header.append(info);

    const connectionActions = document.createElement("div");
    connectionActions.className = "db-connection-actions";
    const run = createDBButton("Run", "button button-primary db-card-run");
    run.dataset.requiresOracle = String(!oracleConnection);
    run.title = oracleConnection ? "Jalankan semua query Oracle" : "Modul ini hanya mendukung Oracle";
    run.addEventListener("click", () => runDBConnectionBatch([connection], run));
    connectionActions.append(run);
    const edit = createDBButton("\u270e", "db-icon-button");
    edit.dataset.requiresOracle = String(!oracleConnection);
    edit.title = "Edit koneksi";
    edit.setAttribute("aria-label", `Edit ${connection.name}`);
    edit.addEventListener("click", () => editDBConnection(connection));
    connectionActions.append(edit);
    const clone = createDBButton("\u29c9", "db-icon-button");
    clone.dataset.requiresOracle = String(!oracleConnection);
    clone.title = "Clone koneksi";
    clone.setAttribute("aria-label", `Clone ${connection.name}`);
    clone.addEventListener("click", () => cloneDBConnection(connection));
    connectionActions.append(clone);
    const remove = createDBButton("\u2716", "db-icon-button db-delete-button");
    remove.title = "Hapus koneksi";
    remove.setAttribute("aria-label", `Hapus ${connection.name}`);
    remove.addEventListener("click", () => deleteDBConnection(connection));
    connectionActions.append(remove);
    header.append(connectionActions);
    card.append(header);
    const runOutput = document.createElement("div");
    runOutput.className = "db-connection-run-output";
    if (!oracleConnection) addText(runOutput, "div", "db-connection-run-line failure", "Koneksi tersimpan ini bukan Oracle dan tidak dapat dijalankan oleh modul ini. Hapus koneksi lama atau tambahkan koneksi Oracle.");
    card.append(runOutput);

    const queryDetails = document.createElement("div");
    queryDetails.className = "db-query-details";
    const queryList = document.createElement("div");
    queryList.className = "sql-query-list";
    const queryTabs = document.createElement("div");
    queryTabs.className = "sql-query-tabs";
    const queryPanels = document.createElement("div");
    queryPanels.className = "sql-query-panels";
    for (const [index, query] of (connection.queries || []).entries()) {
      const rendered = renderDBQuery(connection, query, index === 0);
      queryTabs.append(rendered.tab);
      queryPanels.append(rendered.panel);
    }
    queryList.append(queryTabs, queryPanels);
    queryDetails.append(queryList);
    const addQuery = createDBButton("+ Tambah query", "button button-muted sql-add-query");
    addQuery.addEventListener("click", () => addDBQuery(connection, addQuery));
    queryDetails.append(addQuery);
    card.append(queryDetails);
    dbConnectionList.append(card);
  }
  setDBControlsDisabled(dbConnectionsRunning);
}

function updateDBSelectionControls() {
  const selectedCount = dbConnections.filter((connection) => selectedDBConnections.has(connection.id)).length;
  selectedDBCount.textContent = `${selectedCount} dipilih`;
  selectAllDBConnections.checked = dbConnections.length > 0 && selectedCount === dbConnections.length;
  selectAllDBConnections.indeterminate = selectedCount > 0 && selectedCount < dbConnections.length;
  runSelectedDBButton.disabled = selectedCount === 0 || dbConnectionsRunning;
  runAllDBButton.disabled = selectedCount === 0 || dbConnectionsRunning;
  const selectedQueryCount = dbConnections.filter((connection) => connection.type === "oracle").reduce((count, connection) => count + (connection.queries || []).filter((query) => selectedDBQueries.get(dbQueryKey(connection, query)) === true).length, 0);
  runCheckedQueriesButton.disabled = selectedQueryCount === 0 || dbConnectionsRunning;
  runCheckedQueriesButton.textContent = `Run query terpilih (${selectedQueryCount})`;
  exportAllDBButton.disabled = dbConnectionsRunning || collectDBExportItems().length === 0;
}

function dbQueryKey(connection, query) {
  return `${connection.id}:${query.id}`;
}

function setDBControlsDisabled(disabled) {
  dbConnectionsRunning = disabled;
  selectAllDBConnections.disabled = disabled || dbConnections.length === 0;
  for (const button of dbConnectionList.querySelectorAll(".db-connection-checkbox, .db-connection-actions button, .sql-query-checkbox, .sql-query-tab-item button, .sql-editor-actions button, .sql-add-query")) {
    button.disabled = disabled || button.dataset.requiresOracle === "true";
  }
  updateDBSelectionControls();
}

selectAllDBConnections.addEventListener("change", () => {
  selectedDBConnections.clear();
  if (selectAllDBConnections.checked) {
    for (const connection of dbConnections) selectedDBConnections.add(connection.id);
  }
  renderDBConnections();
});

runSelectedDBButton.addEventListener("click", () => {
  runDBConnectionBatch(dbConnections.filter((connection) => selectedDBConnections.has(connection.id)), runSelectedDBButton);
});
runAllDBButton.addEventListener("click", () => runDBConnectionBatch(dbConnections, runAllDBButton));
runCheckedQueriesButton.addEventListener("click", () => runCheckedDBQueries());
exportAllDBButton.addEventListener("click", () => exportAllDBResults());

async function runDBConnectionBatch(connections, sourceButton) {
  if (!connections.length || dbConnectionsRunning) return;
  setDBControlsDisabled(true);
  const originalLabel = sourceButton.textContent;
  sourceButton.textContent = "Running...";
  try {
    const outcomes = await Promise.all(connections.map((connection) => {
      const card = dbConnectionList.querySelector(`[data-connection-id="${CSS.escape(connection.id)}"]`);
      const run = card?.querySelector(".db-card-run");
      return run ? runDBConnection(connection, run, card.querySelector(".db-connection-run-output")) : Promise.resolve(false);
    }));
    const succeeded = outcomes.filter(Boolean).length;
    notify(`Selesai: ${succeeded}/${connections.length} koneksi berhasil menjalankan query.`);
  } finally {
    sourceButton.textContent = originalLabel;
    setDBControlsDisabled(false);
  }
}

async function runCheckedDBQueries() {
  if (dbConnectionsRunning) return;
  const selected = dbConnections.flatMap((connection) => (connection.queries || [])
    .filter((query) => connection.type === "oracle" && selectedDBQueries.get(dbQueryKey(connection, query)) === true)
    .map((query) => ({ connection, query })));
  if (!selected.length) return;
  setDBControlsDisabled(true);
  const originalLabel = runCheckedQueriesButton.textContent;
  runCheckedQueriesButton.textContent = "Running...";
  let succeeded = 0;
  try {
    for (const { connection, query } of selected) {
      const card = dbConnectionList.querySelector(`[data-connection-id="${CSS.escape(connection.id)}"]`);
      const panel = card?.querySelector(`.sql-query-panel[data-query-id="${CSS.escape(String(query.id))}"]`);
      const tab = card?.querySelector(`.sql-query-tab-item[data-query-id="${CSS.escape(String(query.id))}"] .sql-query-tab`);
      const name = panel?.querySelector(".sql-query-name");
      const description = panel?.querySelector(".sql-query-description");
      const editor = panel?.querySelector(".sql-editor");
      const run = card?.querySelector(`.sql-query-tab-item[data-query-id="${CSS.escape(String(query.id))}"] .sql-query-tab-run`);
      const output = panel?.querySelector(".sql-run-output");
      if (!panel || !name || !description || !editor || !run || !output) continue;
      showDBQueryPanel(connection, query);
      await runDBQuery(connection, query, name, description, editor, run, output);
      if (!output.querySelector(".failure")) succeeded += 1;
    }
    notify(`Selesai: ${succeeded}/${selected.length} query berhasil dijalankan.`);
  } finally {
    runCheckedQueriesButton.textContent = originalLabel;
    setDBControlsDisabled(false);
  }
}

async function runDBConnection(connection, button, output) {
  if (connection.type !== "oracle") {
    if (output) addText(output, "div", "db-connection-run-line failure", "Jenis koneksi tidak didukung. Modul DBeaver Connection hanya mendukung Oracle.");
    return false;
  }
  if (!connection.queries?.length || !output) {
    notify(`Koneksi ${connection.name} belum memiliki query.`);
    return false;
  }
  const originalLabel = button.textContent;
  button.disabled = true;
  button.textContent = "...";
  output.replaceChildren();
  const localRunTime = new Intl.DateTimeFormat("id-ID", {
    dateStyle: "medium",
    timeStyle: "medium",
  }).format(new Date());
  addText(output, "div", "db-connection-run-meta", `Waktu run: ${localRunTime}`);
  let succeeded = true;
  try {
    for (const query of connection.queries) {
      const queryOutput = dbConnectionList.querySelector(`[data-connection-id="${CSS.escape(connection.id)}"] .sql-query-panel[data-query-id="${CSS.escape(String(query.id))}"] .sql-run-output`);
      if (queryOutput) queryOutput.replaceChildren();
      showDBQueryPanel(connection, query);
      const line = addText(output, "div", "db-connection-run-line", `${query.name}: running...`);
      try {
        const result = await request(`/api/db-connections/${encodeURIComponent(connection.id)}/queries/${query.id}/run`, {
          method: "POST",
          body: JSON.stringify({ name: query.name, description: query.description || "", query: query.query || "" }),
        });
        if (!result.success) throw new Error(result.error || "Query gagal.");
        const summary = result.result?.columns?.length
          ? `${result.result.rows?.length || 0} baris | ${result.durationMs} ms`
          : `${result.result?.rowsAffected ?? 0} baris terdampak | ${result.durationMs} ms`;
        line.textContent = `${query.name}: ${summary}`;
        line.classList.add("success");
        if (queryOutput) renderDBResult(queryOutput, result.result, result.durationMs, query);
      } catch (error) {
        succeeded = false;
        line.textContent = `${query.name}: ${error.message}`;
        line.classList.add("failure");
        if (queryOutput) {
          renderDBOutputHeader(queryOutput, query);
          addText(queryOutput, "div", "sql-run-message failure", error.message);
        }
      }
    }
  } finally {
    button.disabled = dbConnectionsRunning;
    button.textContent = originalLabel;
  }
  return succeeded;
}

function showDBQueryPanel(connection, query, scroll = false, forceVisible = false) {
  const card = dbConnectionList.querySelector(`[data-connection-id="${CSS.escape(connection.id)}"]`);
  const panel = card?.querySelector(`.sql-query-panel[data-query-id="${CSS.escape(String(query.id))}"]`);
  if (!panel) return;
  const checked = forceVisible || selectedDBQueries.get(dbQueryKey(connection, query)) === true;
  const output = panel.querySelector(".sql-run-output");
  panel.hidden = !checked;
  output.hidden = !checked;
  card.querySelectorAll(".sql-query-tab").forEach((item) => item.setAttribute("aria-selected", String(item === card.querySelector(`.sql-query-tab-item[data-query-id="${CSS.escape(String(query.id))}"] .sql-query-tab`))));
  if (scroll) (checked ? panel : card.querySelector(`.sql-query-tab-item[data-query-id="${CSS.escape(String(query.id))}"]`))?.scrollIntoView({ behavior: "smooth", block: "start" });
}

function renderDBQuery(connection, query, active = false) {
  const selectionKey = dbQueryKey(connection, query);
  if (!selectedDBQueries.has(selectionKey)) selectedDBQueries.set(selectionKey, true);
  const panel = document.createElement("section");
  panel.className = "sql-query-panel";
  panel.dataset.queryId = String(query.id);
  const tab = createDBButton(query.name, "sql-query-tab");
  tab.setAttribute("aria-selected", String(active));
  const tabItem = document.createElement("div");
  tabItem.className = "sql-query-tab-item";
  tabItem.dataset.queryId = String(query.id);
  const checkbox = document.createElement("input");
  checkbox.type = "checkbox";
  checkbox.className = "sql-query-checkbox";
  checkbox.dataset.requiresOracle = String(connection.type !== "oracle");
  checkbox.checked = selectedDBQueries.get(selectionKey) === true;
  checkbox.setAttribute("aria-label", `Sertakan ${query.name} pada Run query terpilih`);
  checkbox.addEventListener("change", () => {
    selectedDBQueries.set(selectionKey, checkbox.checked);
    const output = panel.querySelector(".sql-run-output");
    panel.hidden = !checkbox.checked;
    output.hidden = !checkbox.checked;
    updateDBSelectionControls();
  });
  tabItem.append(checkbox);
  tabItem.append(tab);
  const nameRun = createDBButton("Run", "button button-primary sql-query-tab-run");
  tabItem.append(nameRun);
  const edit = createDBButton("Edit", "button button-muted sql-query-tab-edit");
  tabItem.append(edit);
  const deleteButton = createDBButton("Hapus", "button button-muted sql-query-tab-delete");
  deleteButton.title = `Hapus query ${query.name}`;
  deleteButton.setAttribute("aria-label", `Hapus query ${query.name}`);
  deleteButton.addEventListener("click", () => deleteDBQuery(connection, query));
  tabItem.append(deleteButton);
  const nameLabel = document.createElement("label");
  nameLabel.className = "sql-editor-label";
  nameLabel.textContent = "Nama query";
  const name = document.createElement("input");
  name.className = "sql-query-name";
  name.type = "text";
  name.maxLength = 80;
  name.value = query.name;
  name.setAttribute("aria-label", `Nama query untuk ${connection.name}`);
  nameLabel.append(name);
  nameLabel.hidden = true;
  panel.append(nameLabel);

  const descriptionLabel = document.createElement("label");
  descriptionLabel.className = "sql-query-description-label";
  descriptionLabel.textContent = "Deskripsi query";
  const description = document.createElement("textarea");
  description.className = "sql-query-description";
  description.rows = 3;
  description.maxLength = 2000;
  description.value = query.description || "";
  description.setAttribute("aria-label", `Deskripsi query ${query.name} untuk ${connection.name}`);
  descriptionLabel.append(description);
  descriptionLabel.hidden = true;
  panel.append(descriptionLabel);

  const editorLabel = document.createElement("label");
  editorLabel.className = "sql-editor-label";
  editorLabel.textContent = "SQL Editor";
  const editor = document.createElement("textarea");
  editor.className = "sql-editor";
  editor.rows = 10;
  editor.spellcheck = false;
  editor.value = query.query || "";
  editor.setAttribute("aria-label", `SQL Editor ${query.name} untuk ${connection.name}`);
  editorLabel.append(editor);
  editorLabel.hidden = true;
  panel.append(editorLabel);

  const actions = document.createElement("div");
  actions.className = "sql-editor-actions";
  const save = createDBButton("Simpan query", "button button-muted");
  save.hidden = true;
  save.addEventListener("click", () => saveDBQuery(connection, query, name, description, editor, save));
  actions.append(save);
  const run = createDBButton("Run", "button button-primary");
  run.hidden = true;
  actions.append(run);
  panel.append(actions);

  const output = document.createElement("div");
  output.className = "sql-run-output";
  panel.append(output);
  const activate = (forceVisible = false) => {
    showDBQueryPanel(connection, query, true, forceVisible);
  };
  edit.addEventListener("click", () => {
    const editing = !editorLabel.hidden;
    activate(!editing);
    if (editing) {
      name.value = query.name;
      description.value = query.description || "";
      editor.value = query.query || "";
    }
    nameLabel.hidden = descriptionLabel.hidden = editorLabel.hidden = editing;
    save.hidden = run.hidden = editing;
    edit.textContent = editing ? "Edit" : "Batal / tutup edit";
  });
  tab.addEventListener("click", activate);
  panel.hidden = true;
  output.hidden = true;
  nameRun.addEventListener("click", () => {
    activate(true);
    runDBQuery(connection, query, name, description, editor, nameRun, output);
  });
  run.addEventListener("click", () => runDBQuery(connection, query, name, description, editor, run, output));
  return { tab: tabItem, panel };
}

function createDBButton(label, className) {
  const button = document.createElement("button");
  button.type = "button";
  button.className = className;
  button.textContent = label;
  return button;
}

async function editDBConnection(connection) {
  let password;
  try {
    password = (await request(`/api/db-connections/${encodeURIComponent(connection.id)}/credentials`)).password;
  } catch (error) { notify(`Password tidak dapat dimuat: ${error.message}`); return; }
  const values = dbConnectionForm.elements;
  values.namedItem("id").value = connection.id;
  values.namedItem("name").value = connection.name;
  values.namedItem("type").value = connection.type;
  values.namedItem("host").value = connection.host;
  values.namedItem("port").value = String(connection.port);
  values.namedItem("database").value = connection.database;
  values.namedItem("username").value = connection.username;
  values.namedItem("password").value = password;
  values.namedItem("password").type = "password";
  values.namedItem("password").required = true;
  values.namedItem("password").placeholder = "";
  const passwordToggle = dbConnectionForm.querySelector(".password-toggle");
  passwordToggle.title = "Tampilkan password";
  passwordToggle.setAttribute("aria-label", passwordToggle.title);
  const firstQuery = (connection.queries || [])[0];
  values.namedItem("initialQueryId").value = firstQuery ? String(firstQuery.id) : "";
  values.namedItem("initialQueryName").value = firstQuery?.name || "Query 1";
  values.namedItem("initialQueryDescription").value = firstQuery?.description || "";
  values.namedItem("initialQuery").value = firstQuery?.query || "";
  dbFormTitle.textContent = `Edit koneksi ${connection.name}`;
  dbConnectionForm.hidden = false;
  dbConnectionForm.scrollIntoView({ behavior: "smooth", block: "nearest" });
  values.namedItem("name").focus();
}

async function cloneDBConnection(connection) {
  let password;
  try {
    password = (await request(`/api/db-connections/${encodeURIComponent(connection.id)}/credentials`)).password;
  } catch (error) { notify(`Password tidak dapat dimuat untuk clone: ${error.message}`); return; }
  resetDBForm();
  clonedQueries = (connection.queries || []).slice(1).map((query) => ({ name: query.name, description: query.description || "", query: query.query || "" }));
  const values = dbConnectionForm.elements;
  values.namedItem("id").value = "";
  values.namedItem("name").value = `${connection.name} (copy)`;
  values.namedItem("type").value = connection.type;
  values.namedItem("host").value = connection.host;
  values.namedItem("port").value = String(connection.port);
  values.namedItem("database").value = connection.database;
  values.namedItem("username").value = connection.username;
  values.namedItem("password").value = password;
  const firstQuery = (connection.queries || [])[0];
  values.namedItem("initialQueryName").value = firstQuery?.name || "Query 1";
  values.namedItem("initialQueryDescription").value = firstQuery?.description || "";
  values.namedItem("initialQuery").value = firstQuery?.query || "";
  dbFormTitle.textContent = `Clone koneksi ${connection.name}`;
  dbConnectionForm.hidden = false;
  dbConnectionForm.scrollIntoView({ behavior: "smooth", block: "nearest" });
}

function resetDBForm() {
  dbConnectionForm.reset();
  dbConnectionForm.elements.namedItem("id").value = "";
  dbConnectionForm.elements.namedItem("initialQueryId").value = "";
  dbConnectionForm.elements.namedItem("initialQueryName").value = "Query 1";
  dbConnectionForm.elements.namedItem("initialQueryDescription").value = "";
  dbConnectionForm.elements.namedItem("initialQuery").value = "";
  clonedQueries = [];
  dbConnectionForm.elements.namedItem("port").value = "5432";
  const password = dbConnectionForm.elements.namedItem("password");
  password.type = "password";
  password.required = true;
  password.placeholder = "";
  const passwordToggle = dbConnectionForm.querySelector(".password-toggle");
  passwordToggle.title = "Tampilkan password";
  passwordToggle.setAttribute("aria-label", passwordToggle.title);
  dbFormTitle.textContent = "Tambah koneksi database";
}

toggleDBFormButton.addEventListener("click", () => {
  const opening = dbConnectionForm.hidden;
  if (opening) resetDBForm();
  dbConnectionForm.hidden = !opening;
  if (opening) dbConnectionForm.elements.namedItem("name").focus();
});

cancelDBFormButton.addEventListener("click", () => {
  resetDBForm();
  dbConnectionForm.hidden = true;
});

dbConnectionForm.elements.namedItem("type").addEventListener("change", (event) => {
  const defaultPorts = { oracle: 1521 };
  dbConnectionForm.elements.namedItem("port").value = String(defaultPorts[event.target.value]);
});

dbConnectionForm.querySelector(".password-toggle").addEventListener("click", (event) => {
  const input = dbConnectionForm.elements.namedItem("password");
  const show = input.type === "password";
  input.type = show ? "text" : "password";
  event.currentTarget.title = show ? "Sembunyikan password" : "Tampilkan password";
  event.currentTarget.setAttribute("aria-label", event.currentTarget.title);
});

testDBFormButton.addEventListener("click", async () => {
  const values = new FormData(dbConnectionForm);
  const buttonLabel = testDBFormButton.textContent;
  const requestBody = {
    name: values.get("name").trim(), type: values.get("type"), host: values.get("host").trim(),
    port: Number(values.get("port")), database: values.get("database").trim(),
    username: values.get("username").trim(), password: values.get("password"),
  };
  testDBFormButton.disabled = true;
  testDBFormButton.textContent = "Testing...";
  try {
    const result = await request("/api/db-connections/test", { method: "POST", body: JSON.stringify(requestBody) });
    if (!result.success) throw new Error(result.error || "Koneksi database gagal.");
    notify("Test koneksi berhasil.");
  } catch (error) { notify(error.message); }
  finally { testDBFormButton.disabled = false; testDBFormButton.textContent = buttonLabel; }
});

dbConnectionForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  const values = new FormData(dbConnectionForm);
  const id = values.get("id");
  const connection = {
    name: values.get("name").trim(),
    type: values.get("type"),
    host: values.get("host").trim(),
    port: Number(values.get("port")),
    database: values.get("database").trim(),
    username: values.get("username").trim(),
    password: values.get("password"),
    initialQueryId: Number(values.get("initialQueryId")) || 0,
    initialQueryName: values.get("initialQueryName").trim(),
    initialQueryDescription: values.get("initialQueryDescription").trim(),
    initialQuery: values.get("initialQuery"),
  };
  const submit = dbConnectionForm.querySelector('button[type="submit"]');
  submit.disabled = true;
  try {
    const saved = await request(id ? `/api/db-connections/${encodeURIComponent(id)}` : "/api/db-connections", {
      method: id ? "PUT" : "POST",
      body: JSON.stringify(connection),
    });
    if (id) dbConnections = dbConnections.map((item) => item.id === id ? {
      ...saved,
      queries: (item.queries || []).map((query, index) => index === 0
        ? { ...query, name: connection.initialQueryName, description: connection.initialQueryDescription, query: connection.initialQuery }
        : query),
    } : item);
    else {
      dbConnections.push(saved);
      selectedDBConnections.add(saved.id);
      for (const query of clonedQueries) {
        try {
          const clonedQuery = await request(`/api/db-connections/${encodeURIComponent(saved.id)}/queries`, {
            method: "POST",
            body: JSON.stringify(query),
          });
          saved.queries.push(clonedQuery);
        } catch (error) {
          notify(`Koneksi tersimpan, tetapi query tambahan gagal disalin: ${error.message}`);
          break;
        }
      }
    }
    renderDBConnections();
    resetDBForm();
    dbConnectionForm.hidden = true;
    notify("Koneksi database disimpan.");
  } catch (error) {
    notify(error.message);
  } finally {
    submit.disabled = false;
  }
});

async function testDBConnection(connection, button) {
  button.disabled = true;
  button.textContent = "Testing...";
  try {
    const result = await request(`/api/db-connections/${encodeURIComponent(connection.id)}/test`, { method: "POST" });
    if (!result.success) throw new Error(result.error || "Koneksi database gagal.");
    notify(`Koneksi ${connection.name} berhasil.`);
  } catch (error) {
    notify(error.message);
  } finally {
    button.disabled = false;
    button.textContent = "Test koneksi";
  }
}

async function deleteDBConnection(connection) {
  if (!window.confirm(`Hapus koneksi database ${connection.name}?`)) return;
  try {
    await request(`/api/db-connections/${encodeURIComponent(connection.id)}`, { method: "DELETE" });
    dbConnections = dbConnections.filter((item) => item.id !== connection.id);
    renderDBConnections();
    notify("Koneksi database dihapus.");
  } catch (error) {
    notify(error.message);
  }
}

async function addDBQuery(connection, button) {
  const suggestedName = `Query ${(connection.queries || []).length + 1}`;
  const name = window.prompt("Nama query baru:", suggestedName);
  if (name === null) return;
  button.disabled = true;
  try {
    const query = await request(`/api/db-connections/${encodeURIComponent(connection.id)}/queries`, {
      method: "POST",
      body: JSON.stringify({ name: name.trim(), description: "", query: "" }),
    });
    connection.queries ||= [];
    connection.queries.push(query);
    selectedDBQueries.set(dbQueryKey(connection, query), true);
    const tabs = button.parentElement.querySelector(".sql-query-tabs");
    const panels = button.parentElement.querySelector(".sql-query-panels");
    const rendered = renderDBQuery(connection, query, panels.children.length === 0);
    tabs.append(rendered.tab);
    panels.append(rendered.panel);
    updateDBSelectionControls();
    notify(`Query ${query.name} ditambahkan.`);
  } catch (error) {
    notify(error.message);
  } finally {
    button.disabled = false;
  }
}

async function saveDBQuery(connection, query, nameInput, descriptionInput, editor, button) {
  button.disabled = true;
  try {
    const saved = await request(`/api/db-connections/${encodeURIComponent(connection.id)}/queries/${query.id}`, {
      method: "PUT",
      body: JSON.stringify({ name: nameInput.value.trim(), description: descriptionInput.value.trim(), query: editor.value }),
    });
    Object.assign(query, saved);
    nameInput.value = query.name;
    descriptionInput.value = query.description || "";
    document.querySelector(`.sql-query-tab-item[data-query-id="${query.id}"] .sql-query-tab`).textContent = query.name;
    notify("Nama dan isi query disimpan.");
  } catch (error) {
    notify(error.message);
  } finally {
    button.disabled = false;
  }
}

async function runDBQuery(connection, query, nameInput, descriptionInput, editor, button, output) {
  button.disabled = true;
  button.textContent = "Running...";
  output.replaceChildren();
  try {
    const response = await request(`/api/db-connections/${encodeURIComponent(connection.id)}/queries/${query.id}/run`, {
      method: "POST",
      body: JSON.stringify({ name: nameInput.value.trim(), description: descriptionInput.value.trim(), query: editor.value }),
    });
    query.name = nameInput.value.trim();
    query.description = descriptionInput.value.trim();
    query.query = editor.value;
    if (!response.success) {
      renderDBOutputHeader(output, query);
      addText(output, "div", "sql-run-message failure", `${response.error} Â· ${response.durationMs} ms`);
      return;
    }
    renderDBResult(output, response.result, response.durationMs, query);
  } catch (error) {
    renderDBOutputHeader(output, query);
    addText(output, "div", "sql-run-message failure", error.message);
  } finally {
    button.disabled = false;
    button.textContent = "Run";
  }
}

async function deleteDBQuery(connection, query) {
  if (!window.confirm(`Hapus query ${query.name}?`)) return;
  try {
    await request(`/api/db-connections/${encodeURIComponent(connection.id)}/queries/${query.id}`, { method: "DELETE" });
    connection.queries = connection.queries.filter((item) => item.id !== query.id);
    selectedDBQueries.delete(dbQueryKey(connection, query));
    document.querySelector(`#db-connection-list .sql-query-panel[data-query-id="${query.id}"]`)?.remove();
    document.querySelector(`#db-connection-list .sql-query-tab-item[data-query-id="${query.id}"]`)?.remove();
    notify(`Query ${query.name} dihapus.`);
  } catch (error) {
    notify(error.message);
  }
}

function renderDBOutputHeader(container, query) {
  const panel = container.closest(".sql-query-panel");
  const title = query?.name || panel?.querySelector(".sql-query-name")?.value || "Hasil query";
  const description = query?.description ?? panel?.querySelector(".sql-query-description")?.value ?? "";
  const toolbar = document.createElement("div");
  toolbar.className = "sql-output-toolbar";
  addText(toolbar, "h3", "sql-output-title", title);
  container.append(toolbar);
  if (description.trim()) addText(container, "p", "sql-output-description", description.trim());
  updateDBSelectionControls();
}

function renderDBResult(container, result, durationMS, query) {
  const rows = Array.isArray(result.rows) ? result.rows : [];
  renderDBOutputHeader(container, query);
  const hasRows = result.columns?.length > 0;
  const summary = hasRows
    ? `${rows.length} baris ditampilkan Â· ${durationMS} ms`
    : `${result.rowsAffected ?? 0} baris terdampak Â· ${durationMS} ms`;
  const toolbar = container.querySelector(".sql-output-toolbar");
  addText(toolbar, "div", "sql-run-message", summary);
  const exportButton = createDBButton("Export PDF", "button button-muted sql-result-export");
  exportButton.addEventListener("click", () => exportDBResultPDF(container));
  toolbar.append(exportButton);
  if (!hasRows) return;

  const wrapper = document.createElement("div");
  wrapper.className = "sql-result-table-wrap";
  const table = document.createElement("table");
  table.className = "sql-result-table";
  const head = document.createElement("thead");
  const heading = document.createElement("tr");
  result.columns.forEach((column) => addText(heading, "th", "", column));
  const hasDataRows = rows.length > 0;
  if (hasDataRows) {
    const numberHeading = document.createElement("th");
    numberHeading.className = "row-number";
    numberHeading.textContent = "No.";
    heading.prepend(numberHeading);
  }
  head.append(heading);
  const filters = result.columns.map(() => "");
  const filterRow = document.createElement("tr");
  filterRow.className = "sql-result-filter-row";
  if (hasDataRows) filterRow.append(document.createElement("th"));
  result.columns.forEach((column, index) => {
    const cell = document.createElement("th");
    const input = document.createElement("input");
    const list = document.createElement("datalist");
    const listID = `db-result-filter-${++dbResultFilterSequence}`;
    list.id = listID;
    const values = [...new Set(rows.map((row) => row[index] ?? ""))];
    for (const value of values) {
      const option = document.createElement("option");
      option.value = value;
      list.append(option);
    }
    input.type = "search";
    input.className = "sql-result-filter";
    input.placeholder = `Filter ${column}`;
    input.setAttribute("list", listID);
    input.setAttribute("aria-label", `Filter kolom ${column}`);
    input.addEventListener("input", () => {
      filters[index] = input.value.trim().toLocaleLowerCase();
      let visible = 0;
      for (const row of body.rows) {
        const offset = hasDataRows ? 1 : 0;
        const matches = filters.every((filter, columnIndex) => !filter || row.cells[columnIndex + offset].textContent.toLocaleLowerCase().includes(filter));
        row.hidden = !matches;
        if (matches) {
          visible += 1;
          if (hasDataRows) row.cells[0].textContent = String(visible);
        } else if (hasDataRows) {
          row.cells[0].textContent = "";
        }
      }
      count.textContent = `${visible} dari ${body.rows.length} baris`;
    });
    cell.append(input);
    cell.append(list);
    filterRow.append(cell);
  });
  head.append(filterRow);
  table.append(head);
  const body = document.createElement("tbody");
  for (const row of rows) {
    const rowElement = document.createElement("tr");
    row.forEach((value) => addText(rowElement, "td", "", value));
    if (hasDataRows) {
      const numberCell = document.createElement("td");
      numberCell.className = "row-number";
      numberCell.textContent = String(body.rows.length + 1);
      rowElement.prepend(numberCell);
    }
    body.append(rowElement);
  }
  table.append(body);
  const count = addText(toolbar, "div", "sql-result-filter-count", `${body.rows.length} dari ${body.rows.length} baris`);
  wrapper.append(table);
  container.append(wrapper);
  if (result.truncated) addText(container, "div", "sql-result-truncated", "Hasil dipotong: batas tampilan tercapai.");
}

function collectDBExportItems() {
  return [...dbConnectionList.querySelectorAll(".sql-run-output")]
    .filter((output) => !output.hidden && !output.closest(".sql-query-panel")?.hidden && output.querySelector(".sql-output-title"))
    .map((output) => ({
      connection: output.closest(".db-connection-card")?.querySelector(".db-connection-info strong")?.textContent || "Oracle",
      title: output.querySelector(".sql-output-title")?.textContent || "Hasil query",
      description: output.querySelector(".sql-output-description")?.textContent || "",
      summary: output.querySelector(".sql-run-message")?.textContent || "",
      table: output.querySelector(".sql-result-table"),
    }));
}

function exportDBResultPDF(container) {
  const panel = container.closest(".sql-query-panel");
  const item = {
    connection: container.closest(".db-connection-card")?.querySelector(".db-connection-info strong")?.textContent || "Oracle",
    title: container.querySelector(".sql-output-title")?.textContent || panel?.querySelector(".sql-query-name")?.value || "Hasil query",
    description: container.querySelector(".sql-output-description")?.textContent || "",
    summary: container.querySelector(".sql-run-message")?.textContent || "",
    table: container.querySelector(".sql-result-table"),
  };
  printDBResults([item], item.title);
}

function exportAllDBResults() {
  const items = collectDBExportItems();
  if (!items.length) return;
  printDBResults(items, "Semua hasil query");
}

function printDBResults(items, title) {
  const printWindow = window.open("", "_blank");
  if (!printWindow) {
    notify("Izinkan pop-up untuk membuka ekspor PDF.");
    return;
  }
  const document = printWindow.document;
  document.title = `${title} - DBeaver Connection`;
  const style = document.createElement("style");
  style.textContent = "@page { size: landscape; margin: 13mm; } * { box-sizing: border-box; } body { margin: 0; color: #17251d; font: 10pt/1.45 'Segoe UI', Arial, sans-serif; } .report-header { display: flex; align-items: center; gap: 10px; margin: 0 0 12px; padding: 0 0 8px; border-bottom: 2px solid #27583b; white-space: nowrap; } .report-mark { display: inline-grid; flex: 0 0 28px; height: 28px; place-items: center; border: 1px solid #8ba997; border-radius: 6px; background: #edf4ef; color: #245c38; font: 700 10px Consolas, monospace; } .report-header-copy { display: flex; align-items: baseline; gap: 12px; min-width: 0; } .report-kicker { margin: 0; color: #51735d; font: 700 7pt Consolas, monospace; letter-spacing: .5px; text-transform: uppercase; } .report-header h1 { margin: 0; color: #183b27; font-size: 13pt; line-height: 1.2; } .report-generated { margin: 0 0 0 auto; color: #66756b; font-size: 8pt; } .query-report { margin: 0 0 16px; padding: 12px 14px 14px; border: 1px solid #aebbb2; border-top: 3px solid #34774d; border-radius: 5px; break-inside: auto; } .query-report + .query-report { break-before: page; page-break-before: always; } .query-report-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; margin-bottom: 8px; } .connection-title { color: #486653; font: 700 8pt Consolas, monospace; text-transform: uppercase; letter-spacing: .5px; } .query-title { margin: 2px 0 0; color: #183b27; font-size: 13pt; } .query-description { margin: 0 0 8px; padding: 7px 9px; border-left: 3px solid #8bb99a; background: #f2f7f3; color: #40564a; white-space: pre-wrap; } .query-summary { display: inline-block; margin: 0 0 9px; padding: 4px 8px; border: 1px solid #c4d4c9; border-radius: 4px; background: #f5f9f6; color: #355740; font: 8pt Consolas, monospace; } table { width: 100%; border: 1px solid #819187; border-collapse: collapse; table-layout: auto; } thead { display: table-header-group; } th, td { padding: 6px 8px; border: 1px solid #76867b !important; text-align: left; vertical-align: top; overflow-wrap: anywhere; } th { background: #244a33 !important; color: #fff !important; font-size: 8.5pt; font-weight: 700; print-color-adjust: exact; -webkit-print-color-adjust: exact; } td { color: #25362b; font-size: 8pt; } tbody tr:nth-child(even) td { background: #f0f5f1 !important; print-color-adjust: exact; -webkit-print-color-adjust: exact; } tbody tr:nth-child(odd) td { background: #fff !important; } .row-number { width: 42px; text-align: center; font-variant-numeric: tabular-nums; } .sql-result-filter-row, .sql-result-filter-count, .sql-result-export { display: none !important; } tbody tr[hidden] { display: none !important; } .no-table { color: #647268; font-style: italic; }";
  document.head.append(style);
  const header = document.createElement("header");
  header.className = "report-header";
  Object.assign(header.style, {
    display: "flex",
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "space-between",
    gap: "16px",
    width: "100%",
    margin: "0 0 14px",
    padding: "0 0 9px",
    borderBottom: "2px solid #27583b",
    whiteSpace: "nowrap",
  });
  const headerCopy = document.createElement("div");
  headerCopy.className = "report-header-copy";
  Object.assign(headerCopy.style, { display: "flex", flexDirection: "row", alignItems: "baseline", gap: "12px", minWidth: "0", whiteSpace: "nowrap" });
  const kicker = addText(headerCopy, "span", "report-kicker", "DBEAVER CONNECTION / ORACLE");
  kicker.style.cssText = "margin:0;color:#51735d;font:700 7pt Consolas,monospace;letter-spacing:.5px;";
  const reportTitle = addText(headerCopy, "span", "report-title", title);
  reportTitle.style.cssText = "margin:0;color:#183b27;font:700 13pt/1.2 'Segoe UI',Arial,sans-serif;";
  const generatedAt = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "short" }).format(new Date());
  const reportMetadata = addText(header, "span", "report-generated", `DIEKSPOR ${generatedAt}  Â·  ${items.length} QUERY`);
  reportMetadata.style.cssText = "flex:0 0 auto;margin:0 0 0 auto;color:#66756b;font:700 8pt Consolas,monospace;white-space:nowrap;";
  header.append(headerCopy, reportMetadata);
  document.body.append(header);
  for (const item of items) {
    const section = document.createElement("section");
    section.className = "query-report";
    section.style.display = "block";
    section.style.breakBefore = items.indexOf(item) === 0 ? "auto" : "page";
    section.style.pageBreakBefore = items.indexOf(item) === 0 ? "auto" : "always";
    const reportHead = document.createElement("div");
    reportHead.className = "query-report-head";
    const headingCopy = document.createElement("div");
    addText(headingCopy, "div", "connection-title", item.connection);
    addText(headingCopy, "h2", "query-title", item.title);
    reportHead.append(headingCopy);
    section.append(reportHead);
    if (item.description) addText(section, "p", "query-description", item.description);
    if (item.summary) addText(section, "p", "query-summary", item.summary);
    const table = item.table?.cloneNode(true);
    if (table) {
      table.querySelector(".sql-result-filter-row")?.remove();
      table.querySelectorAll("tbody tr[hidden]").forEach((row) => row.remove());
      table.setAttribute("border", "1");
      table.style.width = "100%";
      table.style.border = "1px solid #52645a";
      table.style.borderCollapse = "collapse";
      const headRow = table.querySelector("thead tr");
      const hasDataRows = table.querySelectorAll("tbody tr").length > 0;
      if (headRow && hasDataRows && !headRow.querySelector(".row-number")) {
        const numberHeading = document.createElement("th");
        numberHeading.className = "row-number";
        numberHeading.textContent = "No.";
        headRow.prepend(numberHeading);
      }
      table.querySelectorAll("tbody tr").forEach((row, index) => {
        let numberCell = row.querySelector(".row-number");
        if (!numberCell) {
          numberCell = document.createElement("td");
          numberCell.className = "row-number";
          row.prepend(numberCell);
        }
        numberCell.textContent = String(index + 1);
      });
      table.querySelectorAll("th, td").forEach((cell) => {
        cell.style.border = "1px solid #52645a";
        cell.style.padding = "6px 8px";
        cell.style.verticalAlign = "top";
      });
      table.querySelectorAll("th").forEach((cell) => {
        cell.style.backgroundColor = "#244a33";
        cell.style.color = "#ffffff";
        cell.style.fontWeight = "700";
      });
      section.append(table);
    } else if (!item.summary) {
      addText(section, "p", "no-table", "Tidak ada data tabel untuk ditampilkan.");
    }
    document.body.append(section);
  }
  printWindow.addEventListener("afterprint", () => printWindow.close(), { once: true });
  document.close();
  printWindow.focus();
  printWindow.print();
}

