import { RefreshCw, Trash2, ExternalLink, Clock, Activity, AlertCircle } from "lucide-react";

function formatTimestamp(isoString) {
  if (!isoString) return "Never";
  const date = new Date(isoString);
  if (Number.isNaN(date.getTime())) return "Unknown";
  return date.toLocaleString(undefined, {
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  });
}

export default function EndpointCard({
  endpoint,
  isRefreshing,
  onRefresh,
  onDeleteRequest,
}) {
  const isUp = endpoint.status === "UP";

  return (
    <div className="group flex flex-col justify-between rounded-xl border border-slate-800/90 bg-[#151b28] p-5 transition-all duration-150 hover:border-slate-700/90">
      <div>
        {/* Header: Name, status badge, actions */}
        <div className="flex items-start justify-between gap-3">
          <div className="min-w-0 flex-1">
            <div className="flex items-center gap-2.5">
              <span
                className={`inline-flex shrink-0 items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-semibold ${
                  isUp
                    ? "bg-emerald-500/15 text-emerald-400 ring-1 ring-inset ring-emerald-500/30"
                    : "bg-rose-500/15 text-rose-400 ring-1 ring-inset ring-rose-500/30"
                }`}
              >
                <span
                  className={`h-1.5 w-1.5 rounded-full ${
                    isUp ? "bg-emerald-400 animate-pulse" : "bg-rose-400"
                  }`}
                />
                {endpoint.status}
              </span>

              <h3 className="truncate text-base font-semibold text-white" title={endpoint.name}>
                {endpoint.name}
              </h3>
            </div>

            <a
              href={endpoint.url}
              target="_blank"
              rel="noopener noreferrer"
              title={endpoint.url}
              className="mt-2 inline-flex max-w-full items-center gap-1.5 text-xs font-mono text-slate-400 transition-colors hover:text-indigo-400"
            >
              <span className="truncate">{endpoint.url}</span>
              <ExternalLink className="h-3 w-3 shrink-0 opacity-70" />
            </a>
          </div>

          <div className="flex shrink-0 items-center gap-1.5">
            <button
              type="button"
              onClick={() => onRefresh(endpoint.id)}
              disabled={isRefreshing}
              title="Refresh health check"
              className="rounded-lg border border-slate-800 bg-[#0f1420] p-2 text-slate-300 transition-colors hover:border-indigo-500/50 hover:text-indigo-300 disabled:cursor-not-allowed disabled:opacity-50"
            >
              <RefreshCw className={`h-4 w-4 ${isRefreshing ? "animate-spin text-indigo-400" : ""}`} />
            </button>
            <button
              type="button"
              onClick={() => onDeleteRequest(endpoint)}
              disabled={isRefreshing}
              title="Delete endpoint"
              className="rounded-lg border border-slate-800 bg-[#0f1420] p-2 text-slate-400 transition-colors hover:border-rose-500/50 hover:bg-rose-500/10 hover:text-rose-400 disabled:cursor-not-allowed disabled:opacity-50"
            >
              <Trash2 className="h-4 w-4" />
            </button>
          </div>
        </div>

        {/* Error reason when DOWN */}
        {endpoint.error && (
          <div className="mt-3 flex items-start gap-2 rounded-lg border border-rose-500/20 bg-rose-500/10 px-3 py-2 text-xs text-rose-300">
            <AlertCircle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-rose-400" />
            <span className="break-words">{endpoint.error}</span>
          </div>
        )}
      </div>

      {/* Metrics Footer */}
      <div className="mt-4 grid grid-cols-3 gap-2 border-t border-slate-800/80 pt-3.5 text-xs">
        <div>
          <span className="block text-[11px] text-slate-500">HTTP Status</span>
          <span
            className={`mt-0.5 inline-block font-mono font-semibold ${
              endpoint.statusCode === null || endpoint.statusCode === undefined
                ? "text-slate-400"
                : endpoint.statusCode >= 200 && endpoint.statusCode < 400
                ? "text-emerald-400"
                : "text-rose-400"
            }`}
          >
            {endpoint.statusCode !== null && endpoint.statusCode !== undefined
              ? endpoint.statusCode
              : "N/A"}
          </span>
        </div>

        <div>
          <span className="flex items-center gap-1 text-[11px] text-slate-500">
            <Activity className="h-3 w-3" />
            Response
          </span>
          <span className="mt-0.5 inline-block font-mono font-semibold text-slate-200">
            {endpoint.responseTime !== null && endpoint.responseTime !== undefined
              ? `${endpoint.responseTime} ms`
              : "—"}
          </span>
        </div>

        <div className="text-right">
          <span className="inline-flex items-center justify-end gap-1 text-[11px] text-slate-500">
            <Clock className="h-3 w-3" />
            Checked
          </span>
          <span
            className="mt-0.5 block truncate text-slate-300"
            title={endpoint.lastChecked || "Never checked"}
          >
            {formatTimestamp(endpoint.lastChecked)}
          </span>
        </div>
      </div>
    </div>
  );
}
