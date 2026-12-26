const adminUserForm = document.querySelector("#admin-user-form");
const adminUserList = document.querySelector("#admin-user-list");
const addUserButton = document.querySelector("#add-user-button");
const cancelUserButton = document.querySelector("#cancel-user-button");
const adminPasswordInput = adminUserForm.elements.password;
const adminPasswordToggle = adminUserForm.querySelector(".password-toggle");
const adminUsersTab = document.querySelector("#admin-users-tab");
const adminSettingsTab = document.querySelector("#admin-settings-tab");
const adminUsersPanel = document.querySelector("#admin-users-panel");
const adminSettingsPanel = document.querySelector("#admin-settings-panel");
const factoryResetDialog = document.querySelector("#factory-reset-dialog");
const factoryResetForm = document.querySelector("#factory-reset-form");
const factoryResetConfirmation = document.querySelector("#factory-reset-confirmation");
const factoryResetSubmit = document.querySelector("#factory-reset-submit");
const factoryResetError = document.querySelector("#factory-reset-error");

function selectAdminPanel(panel) {
  const showSettings = panel === "settings";
  adminUsersPanel.hidden = showSettings;
  adminSettingsPanel.hidden = !showSettings;
  adminUsersTab.classList.toggle("active", !showSettings);
  adminSettingsTab.classList.toggle("active", showSettings);
  adminUsersTab.setAttribute("aria-pressed", String(!showSettings));
  adminSettingsTab.setAttribute("aria-pressed", String(showSettings));
}

adminUsersTab.addEventListener("click", () => selectAdminPanel("users"));
adminSettingsTab.addEventListener("click", () => selectAdminPanel("settings"));

document.querySelector("#factory-reset-open").addEventListener("click", () => {
  factoryResetForm.reset();
  factoryResetSubmit.disabled = true;
  factoryResetError.hidden = true;
  factoryResetDialog.showModal();
  factoryResetConfirmation.focus();
});

document.querySelector("#factory-reset-cancel").addEventListener("click", () => factoryResetDialog.close());
factoryResetConfirmation.addEventListener("input", () => {
  factoryResetSubmit.disabled = factoryResetConfirmation.value !== "RESET";
});

factoryResetForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  if (factoryResetConfirmation.value !== "RESET") return;
  factoryResetSubmit.disabled = true;
  factoryResetError.hidden = true;
  try {
    await request("/api/admin/factory-reset", {
      method: "POST",
      body: JSON.stringify({ confirmation: "RESET" }),
    });
    window.location.assign("/");
  } catch (error) {
    factoryResetError.textContent = error.message;
    factoryResetError.hidden = false;
    factoryResetSubmit.disabled = false;
  }
});

function hideAdminPassword() {
  adminPasswordInput.type = "password";
  adminPasswordToggle.setAttribute("aria-label", "Tampilkan password");
  adminPasswordToggle.title = "Tampilkan password";
}

adminPasswordToggle.addEventListener("click", () => {
  const show = adminPasswordInput.type === "password";
  adminPasswordInput.type = show ? "text" : "password";
  adminPasswordToggle.setAttribute("aria-label", show ? "Sembunyikan password" : "Tampilkan password");
  adminPasswordToggle.title = show ? "Sembunyikan password" : "Tampilkan password";
});

async function loadAdminUsers() {
  try {
    const data = await request("/api/admin/users");
    renderAdminUsers(data.users || [], data.modules || {});
  } catch (error) {
    notify(error.message);
  }
}

function renderAdminUsers(users, moduleNames) {
  adminUserList.replaceChildren();
  for (const user of users) {
    const card = document.createElement("article");
    card.className = "panel admin-user-card";
    const info = document.createElement("div");
    info.className = "admin-user-info";
    const title = document.createElement("strong");
    title.textContent = user.username;
    info.append(title);
    const role = document.createElement("span");
    role.className = user.isAdmin ? "admin-role" : "user-role";
    role.textContent = user.isAdmin ? "Administrator" : "User";
    info.append(role);
    const grants = document.createElement("span");
    grants.className = "admin-user-grants";
    grants.textContent = user.isAdmin ? "Akses semua modul" : (user.modules || []).map((module) => moduleNames[module] || module).join(" · ") || "Belum ada akses modul";
    info.append(grants);
    const actions = document.createElement("div");
    actions.className = "admin-user-actions";
    const edit = document.createElement("button");
    edit.className = "button button-muted";
    edit.type = "button";
    edit.textContent = "Edit";
    edit.addEventListener("click", () => editAdminUser(user));
    actions.append(edit);
    if (user.id !== window.currentUser?.id) {
      const remove = document.createElement("button");
      remove.className = "button button-muted admin-delete-user";
      remove.type = "button";
      remove.textContent = "Hapus";
      remove.addEventListener("click", () => deleteAdminUser(user));
      actions.append(remove);
    }
    card.append(info, actions);
    adminUserList.append(card);
  }
}

function resetAdminUserForm() {
  adminUserForm.reset();
  hideAdminPassword();
  adminUserForm.elements.id.value = "";
  adminUserForm.elements.password.required = true;
  adminUserForm.querySelector('button[type="submit"]').textContent = "Simpan user";
  adminUserForm.hidden = true;
}

function editAdminUser(user) {
  adminUserForm.reset();
  hideAdminPassword();
  adminUserForm.hidden = false;
  adminUserForm.elements.id.value = user.id;
  adminUserForm.elements.username.value = user.username;
  adminUserForm.elements.password.value = "";
  adminUserForm.elements.password.required = false;
  adminUserForm.elements.isAdmin.checked = user.isAdmin;
  for (const input of adminUserForm.querySelectorAll('input[name="modules"]')) input.checked = (user.modules || []).includes(input.value);
  adminUserForm.querySelector('button[type="submit"]').textContent = "Simpan perubahan";
  adminUserForm.scrollIntoView({ behavior: "smooth", block: "nearest" });
}

addUserButton.addEventListener("click", () => {
  resetAdminUserForm();
  adminUserForm.hidden = false;
  adminUserForm.elements.username.focus();
});

cancelUserButton.addEventListener("click", resetAdminUserForm);

adminUserForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  const submit = adminUserForm.querySelector('button[type="submit"]');
  const id = adminUserForm.elements.id.value;
  const payload = {
    username: adminUserForm.elements.username.value.trim(),
    password: adminUserForm.elements.password.value,
    isAdmin: adminUserForm.elements.isAdmin.checked,
    modules: [...adminUserForm.querySelectorAll('input[name="modules"]:checked')].map((input) => input.value),
  };
  submit.disabled = true;
  try {
    await request(id ? `/api/admin/users/${encodeURIComponent(id)}` : "/api/admin/users", {
      method: id ? "PUT" : "POST",
      body: JSON.stringify(payload),
    });
    resetAdminUserForm();
    await loadAdminUsers();
    notify(id ? "User berhasil diperbarui." : "User berhasil dibuat.");
  } catch (error) {
    notify(error.message);
  } finally {
    submit.disabled = false;
  }
});

async function deleteAdminUser(user) {
  if (!window.confirm(`Hapus user ${user.username}?`)) return;
  try {
    await request(`/api/admin/users/${encodeURIComponent(user.id)}`, { method: "DELETE" });
    await loadAdminUsers();
    notify(`User ${user.username} dihapus.`);
  } catch (error) {
    notify(error.message);
  }
}

