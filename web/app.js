(() => {
  "use strict";

  const config = window.APP_CONFIG;
  if (!config) {
    throw new Error("config.js não foi carregado");
  }

  const storageKeys = {
    flow: "image-lab:oauth-flow",
    refreshToken: "image-lab:refresh-token",
  };

  const session = {
    accessToken: null,
    idToken: null,
    accessExpiresAt: 0,
    refreshPromise: null,
    refreshTimer: null,
  };

  const elements = {
    message: document.querySelector("#message"),
    login: document.querySelector("#login-button"),
    signup: document.querySelector("#signup-button"),
    logout: document.querySelector("#logout-button"),
    panelLogin: document.querySelector("#panel-login-button"),
    signedOut: document.querySelector("#signed-out-panel"),
    workspace: document.querySelector("#workspace"),
    userEmail: document.querySelector("#user-email"),
    form: document.querySelector("#resize-form"),
    file: document.querySelector("#image-file"),
    fileName: document.querySelector("#file-name"),
    width: document.querySelector("#width"),
    height: document.querySelector("#height"),
    fit: document.querySelector("#fit"),
    submit: document.querySelector("#submit-button"),
    resultPanel: document.querySelector("#result-panel"),
    resultImage: document.querySelector("#result-image"),
    resultSize: document.querySelector("#result-size"),
    downloadLink: document.querySelector("#download-link"),
  };

  function showMessage(message, isError = false) {
    elements.message.textContent = message;
    elements.message.classList.toggle("error", isError);
  }

  function base64URL(bytes) {
    let binary = "";
    for (const byte of bytes) binary += String.fromCharCode(byte);
    return btoa(binary).replaceAll("+", "-").replaceAll("/", "_").replaceAll("=", "");
  }

  function randomValue(length = 32) {
    return base64URL(crypto.getRandomValues(new Uint8Array(length)));
  }

  async function sha256Base64URL(value) {
    const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(value));
    return base64URL(new Uint8Array(digest));
  }

  function decodeJWTPayload(token) {
    try {
      const encoded = token.split(".")[1];
      if (!encoded) return {};
      const normalized = encoded.replaceAll("-", "+").replaceAll("_", "/");
      const padding = "=".repeat((4 - (normalized.length % 4)) % 4);
      return JSON.parse(new TextDecoder().decode(Uint8Array.from(atob(normalized + padding), (char) => char.charCodeAt(0))));
    } catch {
      return {};
    }
  }

  async function beginAuthorization(endpoint = "/oauth2/authorize") {
    const verifier = randomValue(64);
    const flow = {
      verifier,
      state: randomValue(),
      nonce: randomValue(),
      createdAt: Date.now(),
    };
    sessionStorage.setItem(storageKeys.flow, JSON.stringify(flow));

    const parameters = new URLSearchParams({
      response_type: "code",
      client_id: config.clientId,
      redirect_uri: config.redirectUri,
      scope: config.scopes.join(" "),
      state: flow.state,
      nonce: flow.nonce,
      code_challenge_method: "S256",
      code_challenge: await sha256Base64URL(verifier),
    });
    window.location.assign(`${config.authDomain}${endpoint}?${parameters}`);
  }

  async function tokenRequest(parameters) {
    const response = await fetch(`${config.authDomain}/oauth2/token`, {
      method: "POST",
      headers: { "Content-Type": "application/x-www-form-urlencoded" },
      body: new URLSearchParams(parameters),
    });
    const payload = await response.json().catch(() => ({}));
    if (!response.ok) {
      throw new Error(payload.error_description || payload.error || "Não foi possível renovar a sessão");
    }
    return payload;
  }

  function applyTokens(tokens, previousRefreshToken = null) {
    if (!tokens.access_token) throw new Error("O Cognito não retornou access_token");

    session.accessToken = tokens.access_token;
    session.idToken = tokens.id_token || null;
    const accessClaims = decodeJWTPayload(tokens.access_token);
    session.accessExpiresAt = Number(accessClaims.exp || 0) * 1000 || Date.now() + Number(tokens.expires_in || 300) * 1000;

    const refreshToken = tokens.refresh_token || previousRefreshToken;
    if (refreshToken) sessionStorage.setItem(storageKeys.refreshToken, refreshToken);

    scheduleRefresh();
    renderAuthenticated();
  }

  function scheduleRefresh() {
    if (session.refreshTimer) window.clearTimeout(session.refreshTimer);
    const delay = Math.max(1_000, session.accessExpiresAt - Date.now() - 60_000);
    session.refreshTimer = window.setTimeout(() => {
      refreshAccessToken().catch((error) => endLocalSession(error.message));
    }, delay);
  }

  async function refreshAccessToken() {
    if (session.refreshPromise) return session.refreshPromise;

    const refreshToken = sessionStorage.getItem(storageKeys.refreshToken);
    if (!refreshToken) throw new Error("Sessão expirada. Entre novamente.");

    session.refreshPromise = tokenRequest({
      grant_type: "refresh_token",
      client_id: config.clientId,
      refresh_token: refreshToken,
    })
      .then((tokens) => applyTokens(tokens, refreshToken))
      .finally(() => {
        session.refreshPromise = null;
      });

    return session.refreshPromise;
  }

  async function handleCallback() {
    const query = new URLSearchParams(window.location.search);
    const authorizationError = query.get("error");
    if (authorizationError) {
      throw new Error(query.get("error_description") || authorizationError);
    }

    const code = query.get("code");
    if (!code) return false;

    const flowJSON = sessionStorage.getItem(storageKeys.flow);
    const flow = flowJSON ? JSON.parse(flowJSON) : null;
    if (!flow || query.get("state") !== flow.state || Date.now() - flow.createdAt > 10 * 60_000) {
      throw new Error("Resposta de login inválida ou expirada");
    }

    const tokens = await tokenRequest({
      grant_type: "authorization_code",
      client_id: config.clientId,
      code,
      redirect_uri: config.redirectUri,
      code_verifier: flow.verifier,
    });
    const idClaims = decodeJWTPayload(tokens.id_token || "");
    if (idClaims.nonce !== flow.nonce) throw new Error("Nonce do ID token não corresponde ao login iniciado");

    sessionStorage.removeItem(storageKeys.flow);
    applyTokens(tokens);
    history.replaceState({}, document.title, "/");
    showMessage("Login concluído. O access token será renovado automaticamente.");
    return true;
  }

  function renderAuthenticated() {
    const identity = decodeJWTPayload(session.idToken || "");
    elements.userEmail.textContent = identity.email || "Sessão ativa";
    elements.userEmail.hidden = false;
    elements.login.hidden = true;
    elements.signup.hidden = true;
    elements.logout.hidden = false;
    elements.signedOut.hidden = true;
    elements.workspace.hidden = false;
  }

  function renderSignedOut() {
    elements.userEmail.hidden = true;
    elements.login.hidden = false;
    elements.signup.hidden = false;
    elements.logout.hidden = true;
    elements.signedOut.hidden = false;
    elements.workspace.hidden = true;
    elements.resultPanel.hidden = true;
  }

  function endLocalSession(message = "") {
    session.accessToken = null;
    session.idToken = null;
    session.accessExpiresAt = 0;
    if (session.refreshTimer) window.clearTimeout(session.refreshTimer);
    sessionStorage.removeItem(storageKeys.refreshToken);
    sessionStorage.removeItem(storageKeys.flow);
    renderSignedOut();
    if (message) showMessage(message, true);
  }

  async function logout() {
    const refreshToken = sessionStorage.getItem(storageKeys.refreshToken);
    elements.logout.disabled = true;
    try {
      if (refreshToken) {
        await fetch(`${config.authDomain}/oauth2/revoke`, {
          method: "POST",
          headers: { "Content-Type": "application/x-www-form-urlencoded" },
          body: new URLSearchParams({ token: refreshToken, client_id: config.clientId }),
        });
      }
    } finally {
      endLocalSession();
      const parameters = new URLSearchParams({ client_id: config.clientId, logout_uri: config.logoutUri });
      window.location.assign(`${config.authDomain}/logout?${parameters}`);
    }
  }

  async function ensureAccessToken() {
    if (!session.accessToken || Date.now() >= session.accessExpiresAt - 30_000) {
      await refreshAccessToken();
    }
    return session.accessToken;
  }

  async function apiFetch(path, options = {}, retry = true) {
    const token = await ensureAccessToken();
    const headers = new Headers(options.headers || {});
    headers.set("Authorization", `Bearer ${token}`);
    const response = await fetch(`${config.apiBaseUrl}${path}`, { ...options, headers });

    if (response.status === 401 && retry) {
      await refreshAccessToken();
      return apiFetch(path, options, false);
    }
    return response;
  }

  async function parseAPIResponse(response) {
    const payload = await response.json().catch(() => ({}));
    if (!response.ok) throw new Error(payload.error || `A API respondeu ${response.status}`);
    return payload;
  }

  const sleep = (milliseconds) => new Promise((resolve) => window.setTimeout(resolve, milliseconds));

  async function waitForImage(imageID) {
    for (let attempt = 0; attempt < 45; attempt += 1) {
      const status = await parseAPIResponse(await apiFetch(`/images/${encodeURIComponent(imageID)}`));
      if (status.status === "completed") return status;
      if (status.status === "failed") throw new Error(status.error || "O processamento falhou");
      showMessage(`Processando na Lambda… tentativa ${attempt + 1}`);
      await sleep(2_000);
    }
    throw new Error("O processamento demorou mais que o esperado");
  }

  async function submitImage(event) {
    event.preventDefault();
    const file = elements.file.files[0];
    if (!file) return showMessage("Selecione uma imagem.", true);
    if (!["image/jpeg", "image/png"].includes(file.type)) return showMessage("Use um arquivo JPEG ou PNG.", true);
    if (file.size <= 0 || file.size > 5 * 1024 * 1024) return showMessage("A imagem deve ter no máximo 5 MB.", true);

    elements.submit.disabled = true;
    elements.resultPanel.hidden = true;
    showMessage("Solicitando um upload temporário…");

    try {
      const createResponse = await apiFetch("/uploads", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          width: Number(elements.width.value),
          height: Number(elements.height.value),
          fit: elements.fit.value,
          content_type: file.type,
        }),
      });
      const created = await parseAPIResponse(createResponse);

      const form = new FormData();
      for (const [name, value] of Object.entries(created.upload.fields)) form.append(name, value);
      form.append("file", file);

      showMessage("Enviando diretamente para o S3…");
      const uploadResponse = await fetch(created.upload.url, { method: "POST", body: form });
      if (!uploadResponse.ok) throw new Error(`O S3 recusou o upload (${uploadResponse.status})`);

      const result = await waitForImage(created.image_id);
      elements.resultImage.src = result.download_url;
      elements.downloadLink.href = result.download_url;
      elements.resultSize.textContent = `${result.width} × ${result.height} px`;
      elements.resultPanel.hidden = false;
      showMessage("Imagem redimensionada com sucesso.");
    } catch (error) {
      showMessage(error instanceof Error ? error.message : "Falha inesperada", true);
    } finally {
      elements.submit.disabled = false;
    }
  }

  async function initialize() {
    elements.login.addEventListener("click", () => beginAuthorization().catch((error) => showMessage(error.message, true)));
    elements.signup.addEventListener("click", () => beginAuthorization("/signup").catch((error) => showMessage(error.message, true)));
    elements.panelLogin.addEventListener("click", () => beginAuthorization().catch((error) => showMessage(error.message, true)));
    elements.logout.addEventListener("click", () => logout().catch((error) => showMessage(error.message, true)));
    elements.form.addEventListener("submit", submitImage);
    elements.file.addEventListener("change", () => {
      elements.fileName.textContent = elements.file.files[0]?.name || "Clique para procurar no computador";
    });

    try {
      if (await handleCallback()) return;
      if (sessionStorage.getItem(storageKeys.refreshToken)) {
        await refreshAccessToken();
        showMessage("Sessão restaurada com refresh token rotativo.");
      } else {
        renderSignedOut();
      }
    } catch (error) {
      endLocalSession(error instanceof Error ? error.message : "Não foi possível restaurar a sessão");
    }
  }

  initialize();
})();
