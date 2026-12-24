/**
 * Minimal earnings-sync HTTP client (browser / Node 18+).
 * Contract: docs/api-contract.md · packages/api-types/openapi-lite.json
 */

/**
 * @typedef {object} ClientOptions
 * @property {string} [baseURL]
 * @property {() => string} [getToken]
 * @property {typeof fetch} [fetch]
 */

/**
 * @param {ClientOptions} [opts]
 */
export function createClient(opts = {}) {
  const fetchImpl = opts.fetch || globalThis.fetch;
  if (typeof fetchImpl !== "function") {
    throw new Error("fetch is required");
  }

  function base() {
    return String(opts.baseURL || "http://127.0.0.1:8090").replace(/\/$/, "");
  }

  function headers(extra) {
    const h = { Accept: "application/json", ...(extra || {}) };
    const tok = typeof opts.getToken === "function" ? opts.getToken() : "";
    if (tok) h.Authorization = "Bearer " + tok;
    return h;
  }

  async function request(path, init) {
    const res = await fetchImpl(base() + path, init);
    const text = await res.text();
    let data = null;
    if (text) {
      try {
        data = JSON.parse(text);
      } catch {
        data = { raw: text };
      }
    }
    if (!res.ok) {
      const err = new Error((data && data.error) || res.statusText || String(res.status));
      err.status = res.status;
      err.body = data;
      throw err;
    }
    return data;
  }

  function token() {
    return typeof opts.getToken === "function" ? opts.getToken() : "";
  }

  /**
   * Upload an earnings file via multipart POST /v1/ingest.
   * Uses XMLHttpRequest when available so callers get upload progress.
   * Resolves with the parsed body for 2xx and for 422 (job failed, body carries job.error).
   * @param {{ ticker?: string, series?: string, file: Blob, filename?: string, dryRun?: boolean, onProgress?: (ratio: number) => void }} input
   */
  function ingestFile(input) {
    const form = new FormData();
    if (input.ticker) form.append("ticker", String(input.ticker).toUpperCase());
    if (input.series) form.append("series", String(input.series).toUpperCase());
    if (input.dryRun) form.append("dry_run", "true");
    const name = input.filename || (input.file && input.file.name) || "upload";
    form.append("file", input.file, name);
    const url = base() + "/v1/ingest";

    const settle = (resolve, reject, status, statusText, text) => {
      let data = null;
      if (text) {
        try {
          data = JSON.parse(text);
        } catch {
          data = { raw: text };
        }
      }
      if ((status >= 200 && status < 300) || status === 422) {
        resolve({ status, ...(data || {}) });
        return;
      }
      const err = new Error((data && data.error) || statusText || String(status));
      err.status = status;
      err.body = data;
      reject(err);
    };

    const XHR = opts.XMLHttpRequest || globalThis.XMLHttpRequest;
    if (typeof XHR === "function") {
      return new Promise((resolve, reject) => {
        const xhr = new XHR();
        xhr.open("POST", url, true);
        xhr.setRequestHeader("Accept", "application/json");
        const tok = token();
        if (tok) xhr.setRequestHeader("Authorization", "Bearer " + tok);
        if (xhr.upload && typeof input.onProgress === "function") {
          xhr.upload.onprogress = (e) => {
            if (e.lengthComputable && e.total > 0) input.onProgress(e.loaded / e.total);
          };
        }
        xhr.onload = () => settle(resolve, reject, xhr.status, xhr.statusText, xhr.responseText);
        xhr.onerror = () => {
          const err = new Error("network error");
          err.status = 0;
          reject(err);
        };
        xhr.send(form);
      });
    }
    return fetchImpl(url, { method: "POST", headers: headers(), body: form }).then(
      async (res) =>
        new Promise((resolve, reject) => {
          res.text().then((text) => settle(resolve, reject, res.status, res.statusText, text), reject);
        }),
    );
  }

  /**
   * Trigger a manual sync from configured public sources (POST /v1/watch).
   * Sent as text/plain JSON so browsers treat it as a CORS "simple" request when no token is set.
   * @param {{ ticker?: string, dryRun?: boolean }} input
   */
  function sync(input = {}) {
    return request("/v1/watch", {
      method: "POST",
      headers: headers({ "Content-Type": "text/plain;charset=UTF-8" }),
      body: JSON.stringify({
        ticker: String(input.ticker || "").toUpperCase(),
        dry_run: !!input.dryRun,
      }),
    });
  }

  return {
    ingestFile,
    sync,
    baseURL: base,
    meta: () => request("/v1/meta", { headers: headers() }),
    authMe: () => request("/v1/auth/me", { headers: headers() }),
    authProviders: () => request("/v1/auth/providers", { headers: headers() }),
    platformStatus: () => request("/v1/platform/status", { headers: headers() }),
    /**
     * @param {string} ticker
     */
    facts: (ticker) =>
      request("/v1/facts?ticker=" + encodeURIComponent(String(ticker || "").toUpperCase()), {
        headers: headers(),
      }),
  };
}

export default createClient;
