const loginForm = document.querySelector("#login-form");
const loginError = document.querySelector("#login-error");
const setupForm = document.querySelector("#setup-form");
const setupError = document.querySelector("#setup-error");
const loginSuccess = document.querySelector("#login-success");
const authEyebrow = document.querySelector("#auth-eyebrow");
const authTitle = document.querySelector("#auth-title");
const authDescription = document.querySelector("#auth-description");
const themeToggleButton = document.querySelector("#theme-toggle");

function showLogin(successMessage = "") {
  loginForm.hidden = false;
  setupForm.hidden = true;
  authEyebrow.textContent = "AKSES APLIKASI";
  authTitle.textContent = "Masuk";
  authDescription.textContent = "Masuk dengan akun yang telah dibuat administrator.";
  loginSuccess.textContent = successMessage;
  loginSuccess.hidden = !successMessage;
}

function showSetup() {
  loginForm.hidden = true;
  setupForm.hidden = false;
  authEyebrow.textContent = "SETUP PERTAMA";
  authTitle.textContent = "Buat akun admin";
  authDescription.textContent = "Buat akun administrator pertama untuk mulai menggunakan aplikasi.";
  loginSuccess.hidden = true;
}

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

fetch("/api/auth/setup-status")
  .then(async (response) => {
    const result = await response.json();
    if (!response.ok) throw new Error(result.error || "Tidak dapat memeriksa setup awal.");
    if (result.needsSetup) showSetup();
    else showLogin();
  })
  .catch((error) => {
    showLogin();
    loginError.textContent = error.message;
    loginError.hidden = false;
  });

loginForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  const submit = loginForm.querySelector('button[type="submit"]');
  submit.disabled = true;
  loginError.hidden = true;
  try {
    const response = await fetch("/api/auth/login", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ username: loginForm.elements.username.value, password: loginForm.elements.password.value }),
    });
    const result = await response.json();
    if (!response.ok) throw new Error(result.error || "Login gagal.");
    window.location.assign("/");
  } catch (error) {
    loginError.textContent = error.message;
    loginError.hidden = false;
  } finally {
    submit.disabled = false;
  }
});

setupForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  const submit = setupForm.querySelector('button[type="submit"]');
  setupError.hidden = true;
  if (setupForm.elements.password.value !== setupForm.elements["password-confirmation"].value) {
    setupError.textContent = "Password tidak sama.";
    setupError.hidden = false;
    return;
  }
  submit.disabled = true;
  try {
    const response = await fetch("/api/auth/setup", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        username: setupForm.elements.username.value,
        password: setupForm.elements.password.value,
      }),
    });
    const result = response.status === 201 ? {} : await response.json();
    if (!response.ok) throw new Error(result.error || "Setup admin gagal.");
    loginForm.elements.username.value = setupForm.elements.username.value;
    loginForm.elements.password.value = "";
    setupForm.reset();
    showLogin("Akun administrator berhasil dibuat. Silakan masuk.");
  } catch (error) {
    setupError.textContent = error.message;
    setupError.hidden = false;
  } finally {
    submit.disabled = false;
  }
});
