const STORAGE_KEY = "pool-quota-view.apiKey";
const QUOTA_URL = "/v0/resource/plugins/pool-quota-view/quota";

const loginEl = document.getElementById("login");
const appEl = document.getElementById("app");
const formEl = document.getElementById("login-form");
const keyInput = document.getElementById("api-key");
const loginError = document.getElementById("login-error");
const cardsEl = document.getElementById("cards");
const timelineEl = document.getElementById("timeline");
const statusEl = document.getElementById("status");
const countEl = document.getElementById("account-count");
const refreshBtn = document.getElementById("refresh");
const logoutBtn = document.getElementById("logout");

let retryAfter = 0;
let retryTimer = null;

function currentKey() {
  return sessionStorage.getItem(STORAGE_KEY) || "";
}

function showLogin(message) {
  appEl.classList.add("hidden");
  loginEl.classList.remove("hidden");
  if (message) {
    loginError.hidden = false;
    loginError.textContent = message;
  } else {
    loginError.hidden = true;
  }
}

function showApp() {
  loginEl.classList.add("hidden");
  appEl.classList.remove("hidden");
}

function setStatus(message) {
  if (!message) {
    statusEl.hidden = true;
    statusEl.textContent = "";
    return;
  }
  statusEl.hidden = false;
  statusEl.textContent = message;
}

function remainingClass(remaining) {
  if (remaining == null) return "medium";
  if (remaining >= 70) return "high";
  if (remaining >= 30) return "medium";
  return "low";
}

function formatReset(value) {
  if (!value) return "";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleString();
}

function money(minor, currency) {
  if (minor == null) return "--";
  try {
    return new Intl.NumberFormat(undefined, { style: "currency", currency: currency || "USD" }).format(minor / 100);
  } catch (err) {
    return (minor / 100).toFixed(2) + " " + (currency || "USD");
  }
}

function renderCards(accounts) {
  cardsEl.innerHTML = "";
  accounts.forEach((account) => {
    const card = document.createElement("article");
    card.className = "card";
    const plan = account.plan_type ? "Plan: " + account.plan_type : "Plan: unknown";
    card.innerHTML = `
      <div class="card-head">
        <div>
          <div class="card-title"></div>
          <div class="plan"></div>
        </div>
        <div class="badge">Claude</div>
      </div>
      <div class="body"></div>
      <div class="card-actions"><button type="button">Refresh quota</button></div>
    `;
    card.querySelector(".card-title").textContent = account.name;
    card.querySelector(".plan").textContent = plan;
    const body = card.querySelector(".body");
    if (account.status !== "ok") {
      const err = document.createElement("p");
      err.className = "error";
      err.textContent = account.error || account.status;
      body.appendChild(err);
    } else {
      if (account.extra_usage) {
        body.appendChild(extraUsageRow(account.extra_usage));
      }
      (account.windows || []).forEach((window) => body.appendChild(windowRow(window)));
    }
    card.querySelector(".card-actions button").addEventListener("click", () => loadQuota(true));
    cardsEl.appendChild(card);
  });
}

function extraUsageRow(extra) {
  const row = document.createElement("div");
  row.className = "row";
  const enabled = extra.enabled === false || extra.user_disabled ? "Not enabled" : extra.enabled ? "Enabled" : "Unknown";
  row.innerHTML = `<div class="row-head"><span class="row-label">Extra Usage · ${enabled}</span><span class="row-meta"></span></div>`;
  if (extra.used_credits != null || extra.monthly_limit != null) {
    row.querySelector(".row-meta").textContent = "Spent " + money(extra.used_credits, extra.currency) + " / Limit " + money(extra.monthly_limit, extra.currency);
  }
  return row;
}

function windowRow(window) {
  const remaining = window.remaining_percent;
  const row = document.createElement("div");
  row.className = "row";
  const label = remaining == null ? "--" : Math.round(remaining) + "%";
  row.innerHTML = `
    <div class="row-head">
      <span class="row-label"></span>
      <span class="row-meta"><span class="pct"></span><span class="reset"></span></span>
    </div>
    <div class="bar"><span></span></div>
  `;
  row.querySelector(".row-label").textContent = window.label;
  row.querySelector(".pct").textContent = label;
  row.querySelector(".reset").textContent = formatReset(window.resets_at);
  const fill = row.querySelector(".bar > span");
  fill.style.width = (remaining == null ? 0 : Math.max(0, Math.min(100, remaining))) + "%";
  fill.className = remainingClass(remaining);
  return row;
}

function renderTimeline(accounts) {
  const now = Date.now();
  const spanMs = 14 * 24 * 60 * 60 * 1000;
  const end = now + spanMs;
  timelineEl.innerHTML = "";
  const axis = document.createElement("div");
  axis.className = "axis";
  axis.innerHTML = "<span>Today</span><span>+7 days</span><span>+14 days</span>";
  timelineEl.appendChild(axis);
  accounts.forEach((account) => {
    (account.windows || []).forEach((window) => {
      if (!window.resets_at) return;
      const reset = new Date(window.resets_at).getTime();
      if (Number.isNaN(reset)) return;
      const periodMs = (window.period_hours || 168) * 60 * 60 * 1000;
      const start = reset - periodMs;
      const left = Math.max(0, ((Math.max(start, now) - now) / spanMs) * 100);
      const right = Math.min(100, ((Math.min(reset, end) - now) / spanMs) * 100);
      const width = Math.max(1.5, right - left);
      const lane = document.createElement("div");
      lane.className = "lane";
      lane.innerHTML = `<div class="lane-name"></div><div class="lane-track"><div class="lane-bar live"></div></div>`;
      lane.querySelector(".lane-name").textContent = account.name + " · " + window.label;
      const bar = lane.querySelector(".lane-bar");
      bar.style.left = left + "%";
      bar.style.width = width + "%";
      timelineEl.appendChild(lane);
    });
  });
}

async function loadQuota(fromRefresh) {
  const key = currentKey();
  if (!key) {
    showLogin();
    return;
  }
  if (fromRefresh && retryAfter > 0) {
    setStatus("Refresh is available in " + retryAfter + "s. Showing the last quota snapshot.");
    return;
  }
  setStatus("Loading quota...");
  try {
    const response = await fetch(QUOTA_URL, {
      method: "GET",
      headers: { Authorization: "Bearer " + key, Accept: "application/json" },
    });
    const payload = await response.json().catch(() => ({}));
    if (response.status === 401) {
      sessionStorage.removeItem(STORAGE_KEY);
      showLogin("Invalid API key");
      return;
    }
    if (!response.ok) {
      throw new Error(payload.error || "Unable to load quota");
    }
    showApp();
    const accounts = payload.accounts || [];
    countEl.textContent = accounts.length + (accounts.length === 1 ? " account" : " accounts");
    renderCards(accounts);
    renderTimeline(accounts);
    retryAfter = payload.retry_after_seconds || 0;
    startRetryCountdown();
    setStatus(payload.cached ? "Showing cached quota. Next live refresh in " + retryAfter + "s." : "");
  } catch (err) {
    setStatus(err.message || "Unable to load quota");
  }
}

function startRetryCountdown() {
  if (retryTimer) clearInterval(retryTimer);
  refreshBtn.disabled = retryAfter > 0;
  retryTimer = setInterval(() => {
    if (retryAfter <= 0) {
      refreshBtn.disabled = false;
      clearInterval(retryTimer);
      return;
    }
    retryAfter -= 1;
    refreshBtn.disabled = retryAfter > 0;
  }, 1000);
}

formEl.addEventListener("submit", (event) => {
  event.preventDefault();
  const key = keyInput.value.trim();
  if (!key) {
    showLogin("Enter an API key");
    return;
  }
  sessionStorage.setItem(STORAGE_KEY, key);
  keyInput.value = "";
  loadQuota(false);
});

refreshBtn.addEventListener("click", () => loadQuota(true));
logoutBtn.addEventListener("click", () => {
  sessionStorage.removeItem(STORAGE_KEY);
  showLogin();
});

if (currentKey()) {
  loadQuota(false);
} else {
  showLogin();
}
