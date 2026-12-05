import { Activity, LayoutDashboard, Globe, Settings, Menu, X } from "lucide-react";
import { useState } from "react";

const NAV_ITEMS = [
  { id: "overview", label: "Overview", icon: LayoutDashboard },
  { id: "endpoints", label: "All Endpoints", icon: Globe },
  { id: "settings", label: "Settings", icon: Settings },
];

export default function Sidebar({ activeTab, onSelectTab, backendOnline, endpointCount }) {
  const [mobileOpen, setMobileOpen] = useState(false);

  const handleSelect = (id) => {
    onSelectTab(id);
    setMobileOpen(false);
  };

  const navContent = (
    <div className="flex h-full flex-col justify-between">
      <div>
        <div className="flex items-center gap-3 px-4 py-6">
          <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-gradient-to-br from-indigo-500 to-blue-600 shadow-lg shadow-indigo-500/20">
            <Activity className="h-5 w-5 text-white" />
          </div>
          <div>
            <span className="text-base font-semibold tracking-tight text-white">
              PulseCheck
            </span>
            <p className="text-[11px] font-medium text-slate-400">
              API Health Monitor
            </p>
          </div>
        </div>

        <nav className="mt-2 space-y-1 px-3">
          {NAV_ITEMS.map(({ id, label, icon: Icon }) => {
            const active = activeTab === id;
            return (
              <button
                key={id}
                type="button"
                onClick={() => handleSelect(id)}
                className={`flex w-full items-center justify-between rounded-lg px-3 py-2.5 text-sm font-medium transition-colors ${
                  active
                    ? "bg-indigo-500/15 text-indigo-300 ring-1 ring-inset ring-indigo-500/30"
                    : "text-slate-400 hover:bg-slate-800/60 hover:text-slate-200"
                }`}
              >
                <span className="flex items-center gap-3">
                  <Icon className={`h-4 w-4 ${active ? "text-indigo-400" : "text-slate-400"}`} />
                  {label}
                </span>
                {id === "endpoints" && (
                  <span className="rounded-full bg-slate-800 px-2 py-0.5 text-xs text-slate-300">
                    {endpointCount}
                  </span>
                )}
              </button>
            );
          })}
        </nav>
      </div>

      <div className="border-t border-slate-800/80 p-4">
        <div className="flex items-center justify-between rounded-lg bg-[#0f1420] px-3 py-2.5 border border-slate-800/80">
          <span className="text-xs font-medium text-slate-400">Backend API</span>
          <span className="flex items-center gap-1.5 text-xs font-medium">
            <span
              className={`h-2 w-2 rounded-full ${
                backendOnline === null
                  ? "bg-slate-500 animate-pulse"
                  : backendOnline
                  ? "bg-emerald-400"
                  : "bg-rose-500"
              }`}
            />
            <span
              className={
                backendOnline === null
                  ? "text-slate-400"
                  : backendOnline
                  ? "text-emerald-400"
                  : "text-rose-400"
              }
            >
              {backendOnline === null
                ? "Checking"
                : backendOnline
                ? "Connected"
                : "Offline"}
            </span>
          </span>
        </div>
      </div>
    </div>
  );

  return (
    <>
      {/* Mobile top bar */}
      <div className="flex items-center justify-between border-b border-slate-800/80 bg-[#101521] px-4 py-3 lg:hidden">
        <div className="flex items-center gap-2.5">
          <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-gradient-to-br from-indigo-500 to-blue-600">
            <Activity className="h-4 w-4 text-white" />
          </div>
          <span className="text-sm font-semibold text-white">PulseCheck</span>
        </div>
        <button
          type="button"
          onClick={() => setMobileOpen((prev) => !prev)}
          aria-label="Toggle navigation"
          className="rounded-lg border border-slate-800 bg-slate-900 p-2 text-slate-300 hover:bg-slate-800"
        >
          {mobileOpen ? <X className="h-4 w-4" /> : <Menu className="h-4 w-4" />}
        </button>
      </div>

      {/* Mobile drawer */}
      {mobileOpen && (
        <div className="fixed inset-0 z-40 flex lg:hidden">
          <div
            className="fixed inset-0 bg-black/60 backdrop-blur-xs"
            onClick={() => setMobileOpen(false)}
          />
          <aside className="relative z-50 w-64 border-r border-slate-800/80 bg-[#101521]">
            {navContent}
          </aside>
        </div>
      )}

      {/* Desktop sidebar */}
      <aside className="hidden w-64 shrink-0 border-r border-slate-800/80 bg-[#101521] lg:block">
        <div className="sticky top-0 h-screen">{navContent}</div>
      </aside>
    </>
  );
}
