import { useEffect, useState } from "react";
import { AlertCircle, Loader2, Save, X } from "lucide-react";

export default function EditEndpointModal({ endpoint, onClose, onSave }) {
  const [name, setName] = useState(endpoint?.name || "");
  const [intervalSeconds, setIntervalSeconds] = useState(endpoint?.intervalSeconds || 60);
  const [timeoutSeconds, setTimeoutSeconds] = useState(endpoint?.timeoutSeconds || 5);
  const [retries, setRetries] = useState(endpoint?.retries || 0);
  const [alertWebhook, setAlertWebhook] = useState(endpoint?.alertWebhook || "");
  const [alertEmail, setAlertEmail] = useState(endpoint?.alertEmail || "");
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    setName(endpoint?.name || "");
    setIntervalSeconds(endpoint?.intervalSeconds || 60);
    setTimeoutSeconds(endpoint?.timeoutSeconds || 5);
    setRetries(endpoint?.retries || 0);
    setAlertWebhook(endpoint?.alertWebhook || "");
    setAlertEmail(endpoint?.alertEmail || "");
    setError("");
  }, [endpoint]);

  if (!endpoint) return null;

  const handleSubmit = async (event) => {
    event.preventDefault();
    setSaving(true);
    setError("");
    try {
      await onSave(endpoint.id, {
        name: name.trim(),
        intervalSeconds: Number(intervalSeconds),
        timeoutSeconds: Number(timeoutSeconds),
        retries: Number(retries),
        alertWebhook: alertWebhook.trim(),
        alertEmail: alertEmail.trim(),
      });
      onClose();
    } catch (requestError) {
      setError(requestError.message || "Unable to update endpoint settings.");
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center p-4">
      <div className="fixed inset-0 bg-black/70 backdrop-blur-xs" onClick={() => !saving && onClose()} />
      <div role="dialog" aria-modal="true" aria-labelledby="edit-endpoint-title" className="relative z-10 w-full max-w-lg rounded-2xl border border-slate-800 bg-[#151b28] p-6 shadow-2xl">
        <div className="flex items-start justify-between gap-3">
          <div>
            <h2 id="edit-endpoint-title" className="text-lg font-semibold text-white">Endpoint settings</h2>
            <p className="mt-1 truncate font-mono text-xs text-slate-500">{endpoint.url}</p>
          </div>
          <button type="button" onClick={onClose} disabled={saving} aria-label="Close settings" className="rounded-lg p-1.5 text-slate-400 hover:bg-slate-800 hover:text-white">
            <X className="h-4 w-4" />
          </button>
        </div>

        <form onSubmit={handleSubmit} className="mt-5 space-y-4">
          {error && (
            <div role="alert" className="flex items-start gap-2 rounded-lg border border-rose-500/30 bg-rose-500/10 px-3 py-2.5 text-xs text-rose-300">
              <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />
              <span>{error}</span>
            </div>
          )}
          <div>
            <label htmlFor="edit-endpoint-name" className="text-xs font-medium text-slate-300">Endpoint name</label>
            <input id="edit-endpoint-name" value={name} onChange={(event) => setName(event.target.value)} maxLength={100} required className="mt-1.5 w-full rounded-lg border border-slate-700 bg-[#0b0f17] px-3 py-2.5 text-sm text-white outline-none focus:border-indigo-500" />
          </div>
          <div className="grid grid-cols-3 gap-3">
            <div>
              <label htmlFor="edit-interval" className="text-[11px] text-slate-400">Interval (sec)</label>
              <input id="edit-interval" type="number" min="15" max="86400" value={intervalSeconds} onChange={(event) => setIntervalSeconds(event.target.value)} required className="mt-1 w-full rounded-md border border-slate-700 bg-[#0b0f17] px-2.5 py-2 text-sm text-white outline-none focus:border-indigo-500" />
            </div>
            <div>
              <label htmlFor="edit-timeout" className="text-[11px] text-slate-400">Timeout (sec)</label>
              <input id="edit-timeout" type="number" min="1" max="60" value={timeoutSeconds} onChange={(event) => setTimeoutSeconds(event.target.value)} required className="mt-1 w-full rounded-md border border-slate-700 bg-[#0b0f17] px-2.5 py-2 text-sm text-white outline-none focus:border-indigo-500" />
            </div>
            <div>
              <label htmlFor="edit-retries" className="text-[11px] text-slate-400">Retries (0-5)</label>
              <input id="edit-retries" type="number" min="0" max="5" value={retries} onChange={(event) => setRetries(event.target.value)} required className="mt-1 w-full rounded-md border border-slate-700 bg-[#0b0f17] px-2.5 py-2 text-sm text-white outline-none focus:border-indigo-500" />
            </div>
          </div>
          <div>
            <label htmlFor="edit-alert-webhook" className="text-[11px] text-slate-400">Alert webhook</label>
            <input id="edit-alert-webhook" type="url" maxLength={2048} value={alertWebhook} onChange={(event) => setAlertWebhook(event.target.value)} placeholder="https://hooks.example.com/..." className="mt-1 w-full rounded-md border border-slate-700 bg-[#0b0f17] px-3 py-2 font-mono text-xs text-white outline-none focus:border-indigo-500" />
          </div>
          <div>
            <label htmlFor="edit-alert-email" className="text-[11px] text-slate-400">Alert email</label>
            <input id="edit-alert-email" type="email" maxLength={254} value={alertEmail} onChange={(event) => setAlertEmail(event.target.value)} placeholder="ops@example.com" className="mt-1 w-full rounded-md border border-slate-700 bg-[#0b0f17] px-3 py-2 text-sm text-white outline-none focus:border-indigo-500" />
            <p className="mt-1 text-[10px] text-slate-500">Email delivery uses the backend SMTP configuration.</p>
          </div>
          <div className="flex justify-end gap-2 pt-1">
            <button type="button" onClick={onClose} disabled={saving} className="rounded-lg border border-slate-700 px-4 py-2 text-sm text-slate-300 hover:bg-slate-800 disabled:opacity-50">Cancel</button>
            <button type="submit" disabled={saving} className="inline-flex items-center gap-2 rounded-lg bg-indigo-600 px-4 py-2 text-sm font-medium text-white hover:bg-indigo-500 disabled:opacity-60">
              {saving ? <Loader2 className="h-4 w-4 animate-spin" /> : <Save className="h-4 w-4" />}
              Save settings
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
