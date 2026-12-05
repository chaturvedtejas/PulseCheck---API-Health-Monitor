import { RefreshCw, Trash2, ExternalLink, Clock, Activity, AlertCircle, Settings2 } from "lucide-react";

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
  onEditRequest,
  onDeleteRequest,
}) {
  const isUp = endpoint.status === "UP";
  const history = Array.isArray(endpoint.history) ? [...endpoint.history].reverse() : [];
  const latencySamples = history.filter(
    (check) => typeof check.responseTime === "number" && check.responseTime >= 0
  );
  const latencyValues = latencySamples.map((check) => check.responseTime);
  const minLatency = Math.min(...latencyValues);
  const maxLatency = Math.max(...latencyValues);
  const latencyLine = latencySamples
    .map((check, index) => {
      const x = latencySamples.length < 2 ? 60 : (index / (latencySamples.length - 1)) * 120;
      const range = maxLatency - minLatency || 1;
      const y = 28 - ((check.responseTime - minLatency) / range) * 24;
      return `${x},${y}`;
    })
    .join(" ");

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
              onClick={() => onEditRequest(endpoint)}
              disabled={isRefreshing}
              title="Edit monitoring and alert settings"
              aria-label={`Edit ${endpoint.name} settings`}
              className="rounded-lg border border-slate-800 bg-[#0f1420] p-2 text-slate-300 transition-colors hover:border-indigo-500/50 hover:text-indigo-300 disabled:cursor-not-allowed disabled:opacity-50"
            >
              <Settings2 className="h-4 w-4" />
            </button>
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

      <div className="mt-4 rounded-lg border border-slate-800/80 bg-[#0f1420] px-3 py-2.5">
        <div className="flex items-center justify-between">
          <span className="text-[11px] font-medium uppercase tracking-wide text-slate-500">
            Response-time trend
          </span>
          <span className="text-[10px] text-slate-500">Last {history.length} checks</span>
        </div>
        {latencySamples.length > 1 ? (
          <svg
            viewBox="0 0 120 32"
            role="img"
            aria-label="Response time history chart"
            className="mt-1 h-10 w-full overflow-visible"
            preserveAspectRatio="none"
          >
            <polyline
              points={latencyLine}
              fill="none"
              stroke="#818cf8"
              strokeWidth="2"
              vectorEffect="non-scaling-stroke"
            />
          </svg>
        ) : (
          <p className="mt-2 text-[11px] text-slate-500">
            {latencySamples.length === 1 ? `${latencySamples[0].responseTime} ms recorded` : "Response history will appear after checks"}
          </p>
        )}
        {history.length > 0 && (
          <div className="mt-2 flex gap-1" aria-label="Recent check status history">
            {history.slice(-16).map((check) => (
              <span
                key={check.id}
                title={`${check.checkedAt}: ${check.status}${check.error ? ` — ${check.error}` : ""}`}
                className={`h-1.5 min-w-1 flex-1 rounded-full ${check.status === "UP" ? "bg-emerald-400" : "bg-rose-400"}`}
              />
            ))}
          </div>
        )}
      </div>

      {/* Metrics Footer */}
      <div className="mt-4 grid grid-cols-4 gap-2 border-t border-slate-800/80 pt-3.5 text-xs">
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
          <span className="block text-[11px] text-slate-500">24h Uptime</span>
          <span className={`mt-0.5 inline-block font-mono font-semibold ${endpoint.uptime >= 99 ? "text-emerald-400" : endpoint.uptime > 0 ? "text-amber-300" : "text-slate-400"}`}>
            {Array.isArray(endpoint.history) && endpoint.history.length > 0 ? `${endpoint.uptime.toFixed(1)}%` : "—"}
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
