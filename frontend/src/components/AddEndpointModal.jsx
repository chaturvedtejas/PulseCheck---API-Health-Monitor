import { useEffect, useState } from "react";
import { X, Plus, Loader2, AlertCircle } from "lucide-react";

function normalizeUrlForDuplicateCheck(raw) {
  try {
    const parsed = new URL(raw.trim());
    parsed.protocol = parsed.protocol.toLowerCase();
    parsed.hostname = parsed.hostname.toLowerCase();
    let result = parsed.toString();
    if (parsed.pathname === "/" && !parsed.search && !parsed.hash && result.endsWith("/")) {
      result = result.slice(0, -1);
    }
    return result;
  } catch {
    return raw.trim();
  }
}

export default function AddEndpointModal({
  isOpen,
  onClose,
  onAdd,
  existingUrls = [],
}) {
  const [name, setName] = useState("");
  const [url, setUrl] = useState("");
  const [intervalSeconds, setIntervalSeconds] = useState(60);
  const [timeoutSeconds, setTimeoutSeconds] = useState(5);
  const [retries, setRetries] = useState(1);
  const [alertWebhook, setAlertWebhook] = useState("");
  const [alertEmail, setAlertEmail] = useState("");
  const [error, setError] = useState("");
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (isOpen) {
      setName("");
      setUrl("");
      setIntervalSeconds(60);
      setTimeoutSeconds(5);
      setRetries(1);
      setAlertWebhook("");
      setAlertEmail("");
      setError("");
      setSubmitting(false);
    }
  }, [isOpen]);

  if (!isOpen) return null;

  const validate = () => {
    const trimmedName = name.trim();
    const trimmedUrl = url.trim();

    if (!trimmedName) {
      return "API Name is required.";
    }
    if (trimmedName.length > 100) {
      return "API Name must be 100 characters or fewer.";
    }
    if (!trimmedUrl) {
      return "API URL is required.";
    }

    let parsed;
    try {
      parsed = new URL(trimmedUrl);
    } catch {
      return "Please enter a valid HTTP or HTTPS URL (e.g., https://api.example.com/health).";
    }

    if (parsed.protocol !== "http:" && parsed.protocol !== "https:") {
      return "Only HTTP and HTTPS URLs are supported.";
    }

    const normalizedNew = normalizeUrlForDuplicateCheck(trimmedUrl);
    const isDuplicate = existingUrls.some(
      (existing) => normalizeUrlForDuplicateCheck(existing) === normalizedNew
    );
    if (isDuplicate) {
      return "This endpoint URL is already being monitored.";
    }

    return "";
  };

  const handleSubmit = async (e) => {
    e.preventDefault();
    const validationError = validate();
    if (validationError) {
      setError(validationError);
      return;
    }

    setError("");
    setSubmitting(true);
    try {
      await onAdd({
        name: name.trim(),
        url: url.trim(),
        intervalSeconds: Number(intervalSeconds),
        timeoutSeconds: Number(timeoutSeconds),
        retries: Number(retries),
        alertWebhook: alertWebhook.trim(),
        alertEmail: alertEmail.trim(),
      });
      onClose();
    } catch (err) {
      setError(err.message || "Failed to add endpoint.");
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center p-4">
      <div
        className="fixed inset-0 bg-black/70 backdrop-blur-xs"
        onClick={() => !submitting && onClose()}
      />

      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby="add-endpoint-title"
        className="relative z-10 w-full max-w-md rounded-2xl border border-slate-800 bg-[#151b28] p-6 shadow-2xl"
      >
        <div className="flex items-center justify-between">
          <div>
            <h2 id="add-endpoint-title" className="text-lg font-semibold text-white">
              Add API Endpoint
            </h2>
            <p className="mt-0.5 text-xs text-slate-400">
              Register a public HTTP/HTTPS endpoint for live health monitoring.
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            disabled={submitting}
            className="rounded-lg p-1.5 text-slate-400 transition-colors hover:bg-slate-800 hover:text-white disabled:opacity-50"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <form onSubmit={handleSubmit} className="mt-5 space-y-4" noValidate>
          {error && (
            <div className="flex items-start gap-2 rounded-lg border border-rose-500/30 bg-rose-500/10 px-3 py-2.5 text-xs text-rose-300">
              <AlertCircle className="mt-0.5 h-4 w-4 shrink-0 text-rose-400" />
              <span>{error}</span>
            </div>
          )}

          <div>
            <label htmlFor="api-name" className="block text-xs font-medium text-slate-300">
              API Name
            </label>
            <input
              id="api-name"
              type="text"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="e.g., GitHub API"
              disabled={submitting}
              autoFocus
              className="mt-1.5 w-full rounded-lg border border-slate-700/80 bg-[#0b0f17] px-3.5 py-2.5 text-sm text-white placeholder-slate-500 focus:border-indigo-500 focus:outline-none focus:ring-1 focus:ring-indigo-500 disabled:opacity-60"
            />
          </div>

          <div>
            <label htmlFor="api-url" className="block text-xs font-medium text-slate-300">
              API URL
            </label>
            <input
              id="api-url"
              type="url"
              value={url}
              onChange={(e) => setUrl(e.target.value)}
              placeholder="https://api.github.com"
              disabled={submitting}
              className="mt-1.5 w-full rounded-lg border border-slate-700/80 bg-[#0b0f17] px-3.5 py-2.5 font-mono text-sm text-white placeholder-slate-500 focus:border-indigo-500 focus:outline-none focus:ring-1 focus:ring-indigo-500 disabled:opacity-60"
            />
            <p className="mt-1.5 text-[11px] text-slate-500">
              Must be a reachable public http:// or https:// URL. Private and localhost targets are blocked.
            </p>
          </div>

          <details className="group rounded-lg border border-slate-800 bg-[#0f1420] px-3.5 py-3">
            <summary className="cursor-pointer text-xs font-medium text-slate-300 marker:text-indigo-400">
              Monitoring and alert settings
            </summary>
            <div className="mt-4 space-y-3.5">
              <div className="grid grid-cols-3 gap-3">
                <div>
                  <label htmlFor="monitor-interval" className="text-[11px] text-slate-400">Interval (sec)</label>
                  <input id="monitor-interval" type="number" min="15" max="86400" value={intervalSeconds} onChange={(event) => setIntervalSeconds(event.target.value)} className="mt-1 w-full rounded-md border border-slate-700 bg-[#0b0f17] px-2.5 py-2 text-sm text-white outline-none focus:border-indigo-500" />
                </div>
                <div>
                  <label htmlFor="request-timeout" className="text-[11px] text-slate-400">Timeout (sec)</label>
                  <input id="request-timeout" type="number" min="1" max="60" value={timeoutSeconds} onChange={(event) => setTimeoutSeconds(event.target.value)} className="mt-1 w-full rounded-md border border-slate-700 bg-[#0b0f17] px-2.5 py-2 text-sm text-white outline-none focus:border-indigo-500" />
                </div>
                <div>
                  <label htmlFor="retry-count" className="text-[11px] text-slate-400">Retries (0-5)</label>
                  <input id="retry-count" type="number" min="0" max="5" value={retries} onChange={(event) => setRetries(event.target.value)} className="mt-1 w-full rounded-md border border-slate-700 bg-[#0b0f17] px-2.5 py-2 text-sm text-white outline-none focus:border-indigo-500" />
                </div>
              </div>
              <div>
                <label htmlFor="alert-webhook" className="text-[11px] text-slate-400">Webhook URL</label>
                <input id="alert-webhook" type="url" maxLength={2048} value={alertWebhook} onChange={(event) => setAlertWebhook(event.target.value)} placeholder="https://hooks.example.com/..." className="mt-1 w-full rounded-md border border-slate-700 bg-[#0b0f17] px-2.5 py-2 font-mono text-xs text-white outline-none focus:border-indigo-500" />
                <p className="mt-1 text-[10px] text-slate-500">A JSON notification is sent on DOWN and recovery transitions.</p>
              </div>
              <div>
                <label htmlFor="alert-email" className="text-[11px] text-slate-400">Email address</label>
                <input id="alert-email" type="email" maxLength={254} value={alertEmail} onChange={(event) => setAlertEmail(event.target.value)} placeholder="ops@example.com" className="mt-1 w-full rounded-md border border-slate-700 bg-[#0b0f17] px-2.5 py-2 text-sm text-white outline-none focus:border-indigo-500" />
                <p className="mt-1 text-[10px] text-slate-500">Email delivery requires the SMTP environment variables on the backend.</p>
              </div>
            </div>
          </details>

          <div className="flex items-center justify-end gap-2.5 pt-2">
            <button
              type="button"
              onClick={onClose}
              disabled={submitting}
              className="rounded-lg border border-slate-700/80 bg-transparent px-4 py-2 text-sm font-medium text-slate-300 transition-colors hover:bg-slate-800 disabled:opacity-50"
            >
              Cancel
            </button>
            <button
              type="submit"
              disabled={submitting}
              className="inline-flex items-center gap-2 rounded-lg bg-indigo-600 px-4 py-2 text-sm font-medium text-white shadow-sm shadow-indigo-500/20 transition-colors hover:bg-indigo-500 disabled:cursor-not-allowed disabled:opacity-60"
            >
              {submitting ? (
                <>
                  <Loader2 className="h-4 w-4 animate-spin" />
                  Checking & Saving...
                </>
              ) : (
                <>
                  <Plus className="h-4 w-4" />
                  Add Endpoint
                </>
              )}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
