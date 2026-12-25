const loginForm = document.querySelector("#login-form");
const loginError = document.querySelector("#login-error");
const themeToggleButton = document.querySelector("#theme-toggle");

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
