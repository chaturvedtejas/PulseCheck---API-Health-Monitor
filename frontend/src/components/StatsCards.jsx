import { Server, CheckCircle2, AlertTriangle, Gauge } from "lucide-react";

export default function StatsCards({ endpoints }) {
  const total = endpoints.length;
  const upCount = endpoints.filter((ep) => ep.status === "UP").length;
  const downCount = endpoints.filter((ep) => ep.status === "DOWN").length;
  const uptimeEndpoints = endpoints.filter(
    (ep) => Array.isArray(ep.history) && ep.history.length > 0
  );
  const averageUptime =
    uptimeEndpoints.length > 0
      ? uptimeEndpoints.reduce((sum, ep) => sum + (ep.uptime || 0), 0) /
        uptimeEndpoints.length
      : null;

  const timedEndpoints = endpoints.filter(
    (ep) => typeof ep.responseTime === "number" && ep.responseTime >= 0
  );
  const avgResponse =
    timedEndpoints.length > 0
      ? Math.round(
          timedEndpoints.reduce((sum, ep) => sum + ep.responseTime, 0) /
            timedEndpoints.length
        )
      : null;

  const cards = [
    {
      label: "Total Monitored",
      value: total,
      subtext: total === 1 ? "1 active target" : `${total} active targets`,
      icon: Server,
      iconBg: "bg-indigo-500/15 text-indigo-400 border-indigo-500/20",
      valueClass: "text-white",
    },
    {
      label: "APIs UP",
      value: upCount,
      subtext:
        total > 0
          ? `${Math.round((upCount / total) * 100)}% operational${
              averageUptime !== null ? ` · ${averageUptime.toFixed(1)}% avg uptime (24h)` : ""
            }`
          : "No endpoints",
      icon: CheckCircle2,
      iconBg: "bg-emerald-500/15 text-emerald-400 border-emerald-500/20",
      valueClass: "text-emerald-400",
    },
    {
      label: "APIs DOWN",
      value: downCount,
      subtext: downCount > 0 ? "Requires attention" : "All systems healthy",
      icon: AlertTriangle,
      iconBg: "bg-rose-500/15 text-rose-400 border-rose-500/20",
      valueClass: downCount > 0 ? "text-rose-400" : "text-slate-300",
    },
    {
      label: "Avg Response Time",
      value: avgResponse !== null ? `${avgResponse} ms` : "—",
      subtext:
        timedEndpoints.length > 0
          ? `Across ${timedEndpoints.length} ${
              timedEndpoints.length === 1 ? "check" : "checks"
            }`
          : "No response data yet",
      icon: Gauge,
      iconBg: "bg-blue-500/15 text-blue-400 border-blue-500/20",
      valueClass: "text-white",
    },
  ];

  return (
    <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
      {cards.map((card) => {
        const Icon = card.icon;
        return (
          <div
            key={card.label}
            className="rounded-xl border border-slate-800/90 bg-[#151b28] p-5 transition-colors hover:border-slate-700/80"
          >
            <div className="flex items-start justify-between">
              <div>
                <p className="text-xs font-medium uppercase tracking-wider text-slate-400">
                  {card.label}
                </p>
                <p className={`mt-2 text-2xl font-semibold tracking-tight ${card.valueClass}`}>
                  {card.value}
                </p>
              </div>
              <div className={`rounded-lg border p-2.5 ${card.iconBg}`}>
                <Icon className="h-4 w-4" />
              </div>
            </div>
            <p className="mt-3 text-xs text-slate-400">{card.subtext}</p>
          </div>
        );
      })}
    </div>
  );
}
