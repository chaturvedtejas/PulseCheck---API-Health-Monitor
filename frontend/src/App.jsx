import { useCallback, useEffect, useState } from "react";
import {
  Plus,
  RefreshCw,
  Loader2,
  AlertCircle,
  CheckCircle2,
  Activity,
  ShieldCheck,
  Clock,
  Server,
  Trash2,
  X,
  LogOut,
} from "lucide-react";
import Sidebar from "./components/Sidebar";
import StatsCards from "./components/StatsCards";
import EndpointCard from "./components/EndpointCard";
import AddEndpointModal from "./components/AddEndpointModal";
import EditEndpointModal from "./components/EditEndpointModal";
import AuthPanel from "./components/AuthPanel";
import {
  checkBackendHealth,
  fetchEndpoints,
  createEndpoint,
  checkEndpoint,
  checkAllEndpoints,
  deleteEndpoint,
  updateEndpoint,
  fetchCurrentUser,
  getAuthToken,
  setAuthToken,
} from "./services/api";

export default function App() {
  const [activeTab, setActiveTab] = useState("overview");
  const [endpoints, setEndpoints] = useState([]);
  const [loading, setLoading] = useState(true);
  const [backendOnline, setBackendOnline] = useState(null);
  const [token, setToken] = useState(() => getAuthToken());
  const [user, setUser] = useState(null);
  const [errorBanner, setErrorBanner] = useState("");
  const [toast, setToast] = useState(null);

  const [isAddModalOpen, setIsAddModalOpen] = useState(false);
  const [refreshingAll, setRefreshingAll] = useState(false);
  const [refreshingIds, setRefreshingIds] = useState({});
  const [deleteTarget, setDeleteTarget] = useState(null);
  const [editTarget, setEditTarget] = useState(null);
  const [deleting, setDeleting] = useState(false);

  const showToast = useCallback((type, message) => {
    setToast({ id: Date.now(), type, message });
  }, []);

  useEffect(() => {
    if (!toast) return undefined;
    const timer = setTimeout(() => setToast(null), 3500);
    return () => clearTimeout(timer);
  }, [toast]);

  const signOut = useCallback(() => {
    setAuthToken(null);
    setToken(null);
    setUser(null);
    setEndpoints([]);
  }, []);

  const loadDashboard = useCallback(async () => {
    if (!token) {
      setLoading(false);
      return;
    }
    setLoading(true);
    setErrorBanner("");
    try {
      await checkBackendHealth();
      setBackendOnline(true);
      const [profile, data] = await Promise.all([fetchCurrentUser(), fetchEndpoints()]);
      setUser(profile.user);
      setEndpoints(Array.isArray(data) ? data : []);
    } catch (err) {
      if (err.status === 401) {
        signOut();
        return;
      }
      setBackendOnline(false);
      setErrorBanner(
        err.message === "Failed to fetch"
          ? `Cannot reach the Go backend at ${import.meta.env.VITE_API_BASE_URL || "http://localhost:8080"}. Make sure the backend server is running.`
          : err.message
      );
    } finally {
      setLoading(false);
    }
  }, [token, signOut]);

  useEffect(() => {
    loadDashboard();
  }, [loadDashboard]);

  // The server checks endpoints on its own schedule; fetch the new results quietly while the page is visible.
  useEffect(() => {
    if (!token) return undefined;
    const timer = setInterval(async () => {
      if (document.hidden) return;
      try {
        const data = await fetchEndpoints();
        if (Array.isArray(data)) setEndpoints(data);
        setBackendOnline(true);
        setErrorBanner("");
      } catch (err) {
        if (err.status === 401) signOut();
        else if (!err.status) setBackendOnline(false);
      }
    }, 10000);
    return () => clearInterval(timer);
  }, [token, signOut]);

  const handleAddEndpoint = async (configuration) => {
    const created = await createEndpoint(configuration);
    setEndpoints((prev) => [...prev, created]);
    setBackendOnline(true);
    setErrorBanner("");
    showToast(
      "success",
      `Added "${created.name}" (${created.status}${
        created.responseTime !== null ? ` • ${created.responseTime} ms` : ""
      })`
    );
  };

  const handleRefreshOne = async (id) => {
    setRefreshingIds((prev) => ({ ...prev, [id]: true }));
    setErrorBanner("");
    try {
      const updated = await checkEndpoint(id);
      setEndpoints((prev) =>
        prev.map((ep) => (ep.id === id ? updated : ep))
      );
      showToast("success", `Refreshed "${updated.name}" (${updated.status})`);
    } catch (err) {
      showToast("error", err.message || "Failed to refresh endpoint.");
    } finally {
      setRefreshingIds((prev) => {
        const next = { ...prev };
        delete next[id];
        return next;
      });
    }
  };

  const handleRefreshAll = async () => {
    if (endpoints.length === 0) return;
    setRefreshingAll(true);
    setErrorBanner("");
    try {
      const updatedList = await checkAllEndpoints();
      setEndpoints(Array.isArray(updatedList) ? updatedList : []);
      showToast("success", `Checked ${updatedList.length} endpoints.`);
    } catch (err) {
      showToast("error", err.message || "Failed to refresh all endpoints.");
    } finally {
      setRefreshingAll(false);
    }
  };

  const handleUpdateEndpoint = async (id, configuration) => {
    const updated = await updateEndpoint(id, configuration);
    setEndpoints((previous) => previous.map((endpoint) => endpoint.id === id ? updated : endpoint));
    showToast("success", `Updated settings for "${updated.name}".`);
  };

  const handleConfirmDelete = async () => {
    if (!deleteTarget) return;
    setDeleting(true);
    try {
      await deleteEndpoint(deleteTarget.id);
      setEndpoints((prev) => prev.filter((ep) => ep.id !== deleteTarget.id));
      showToast("success", `Removed "${deleteTarget.name}".`);
      setDeleteTarget(null);
    } catch (err) {
      showToast("error", err.message || "Failed to delete endpoint.");
    } finally {
      setDeleting(false);
    }
  };

  const renderEndpointSection = () => {
    if (loading) {
      return (
        <div className="flex flex-col items-center justify-center rounded-xl border border-slate-800/80 bg-[#151b28] py-16 text-slate-400">
          <Loader2 className="h-7 w-7 animate-spin text-indigo-400" />
          <p className="mt-3 text-sm">Loading monitored endpoints...</p>
        </div>
      );
    }

    if (endpoints.length === 0) {
      return (
        <div className="flex flex-col items-center justify-center rounded-xl border border-dashed border-slate-800 bg-[#151b28]/60 px-6 py-16 text-center">
          <div className="flex h-12 w-12 items-center justify-center rounded-full bg-indigo-500/15 text-indigo-400">
            <Activity className="h-6 w-6" />
          </div>
          <h3 className="mt-4 text-base font-semibold text-white">
            No endpoints monitored yet
          </h3>
          <p className="mt-1.5 max-w-sm text-sm text-slate-400">
            Add your first HTTP or HTTPS API endpoint to measure live latency and track availability.
          </p>
          <button
            type="button"
            onClick={() => setIsAddModalOpen(true)}
            className="mt-5 inline-flex items-center gap-2 rounded-lg bg-indigo-600 px-4 py-2 text-sm font-medium text-white shadow-sm shadow-indigo-500/20 transition-colors hover:bg-indigo-500"
          >
            <Plus className="h-4 w-4" />
            Add Endpoint
          </button>
        </div>
      );
    }

    return (
      <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
        {endpoints.map((ep) => (
          <EndpointCard
            key={ep.id}
            endpoint={ep}
            isRefreshing={Boolean(refreshingIds[ep.id]) || refreshingAll}
            onRefresh={handleRefreshOne}
            onEditRequest={setEditTarget}
            onDeleteRequest={setDeleteTarget}
          />
        ))}
      </div>
    );
  };

  const renderSettingsPlaceholder = () => (
    <div className="rounded-xl border border-slate-800/90 bg-[#151b28] p-6">
      <div className="flex items-center justify-between border-b border-slate-800/80 pb-4">
        <div>
          <h2 className="text-lg font-semibold text-white">Monitor Settings</h2>
          <p className="mt-0.5 text-xs text-slate-400">
          Per-endpoint monitoring and delivery configuration
          </p>
        </div>
        <span className="rounded-full bg-slate-800 px-2.5 py-1 text-xs font-medium text-slate-300">
          Protected
        </span>
      </div>

      <div className="mt-5 grid grid-cols-1 gap-4 sm:grid-cols-3">
        <div className="rounded-lg border border-slate-800 bg-[#0f1420] p-4">
          <div className="flex items-center gap-2 text-xs font-medium text-slate-400">
            <Clock className="h-4 w-4 text-indigo-400" />
            Request Timeout
          </div>
          <p className="mt-2 text-base font-semibold text-white">1–60 Seconds</p>
          <p className="mt-1 text-xs text-slate-500">Configurable per endpoint, with bounded retries</p>
        </div>

        <div className="rounded-lg border border-slate-800 bg-[#0f1420] p-4">
          <div className="flex items-center gap-2 text-xs font-medium text-slate-400">
            <ShieldCheck className="h-4 w-4 text-emerald-400" />
            SSRF Protection
          </div>
          <p className="mt-2 text-base font-semibold text-emerald-400">Enabled</p>
          <p className="mt-1 text-xs text-slate-500">Validates DNS, redirects and connected IPs</p>
        </div>

        <div className="rounded-lg border border-slate-800 bg-[#0f1420] p-4">
          <div className="flex items-center gap-2 text-xs font-medium text-slate-400">
            <Server className="h-4 w-4 text-blue-400" />
            Backend Endpoint
          </div>
          <p className="mt-2 truncate font-mono text-sm font-semibold text-white">
            {import.meta.env.VITE_API_BASE_URL || "http://localhost:8080"}
          </p>
          <p className="mt-1 text-xs text-slate-500">SQLite persistence · automatic monitoring</p>
        </div>
      </div>
    </div>
  );

  if (!token) {
    return (
      <AuthPanel
        onAuthenticated={(authenticatedUser) => {
          setUser(authenticatedUser);
          setToken(getAuthToken());
          setBackendOnline(true);
        }}
      />
    );
  }

  return (
    <div className="min-h-screen bg-[#0b0f17] text-slate-100 lg:flex">
      <Sidebar
        activeTab={activeTab}
        onSelectTab={setActiveTab}
        backendOnline={backendOnline}
        endpointCount={endpoints.length}
      />

      <main className="flex-1 px-4 py-6 sm:px-8 lg:py-8">
        <div className="mx-auto max-w-7xl space-y-6">
          {/* Header */}
          <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
            <div>
              <h1 className="text-2xl font-semibold tracking-tight text-white">
                {activeTab === "overview"
                  ? "API Health Dashboard"
                  : activeTab === "endpoints"
                  ? "All Monitored Endpoints"
                  : "Settings"}
              </h1>
              <p className="mt-1 text-sm text-slate-400">
                Real-time HTTP availability, status codes, and response latency monitoring.
              </p>
            </div>

            <div className="flex flex-wrap items-center gap-3">
                <span className="hidden max-w-48 truncate text-xs text-slate-400 sm:inline" title={user?.email}>
                  {user?.email}
                </span>
                <button
                  type="button"
                  onClick={signOut}
                  className="inline-flex items-center gap-2 rounded-lg border border-slate-700/80 bg-[#151b28] px-3 py-2 text-sm font-medium text-slate-300 transition-colors hover:border-slate-600 hover:bg-slate-800"
                  title="Sign out"
                >
                  <LogOut className="h-4 w-4" />
                  <span className="hidden sm:inline">Sign out</span>
                </button>
                {activeTab !== "settings" && (
                  <>
                <button
                  type="button"
                  onClick={handleRefreshAll}
                  disabled={refreshingAll || endpoints.length === 0}
                  className="inline-flex items-center gap-2 rounded-lg border border-slate-700/80 bg-[#151b28] px-4 py-2 text-sm font-medium text-slate-200 transition-colors hover:border-slate-600 hover:bg-slate-800 disabled:cursor-not-allowed disabled:opacity-50"
                >
                  <RefreshCw
                    className={`h-4 w-4 ${refreshingAll ? "animate-spin text-indigo-400" : ""}`}
                  />
                  {refreshingAll ? "Refreshing..." : "Refresh All"}
                </button>

                <button
                  type="button"
                  onClick={() => setIsAddModalOpen(true)}
                  className="inline-flex items-center gap-2 rounded-lg bg-indigo-600 px-4 py-2 text-sm font-medium text-white shadow-sm shadow-indigo-500/20 transition-colors hover:bg-indigo-500"
                >
                  <Plus className="h-4 w-4" />
                  Add Endpoint
                </button>
                  </>
                )}
            </div>
          </div>

          {/* Backend / Error Alert */}
          {errorBanner && (
            <div className="flex flex-col gap-3 rounded-xl border border-rose-500/30 bg-rose-500/10 p-4 text-sm text-rose-200 sm:flex-row sm:items-center sm:justify-between">
              <div className="flex items-start gap-2.5">
                <AlertCircle className="mt-0.5 h-4 w-4 shrink-0 text-rose-400" />
                <span>{errorBanner}</span>
              </div>
              <button
                type="button"
                onClick={loadDashboard}
                className="shrink-0 rounded-lg border border-rose-400/30 bg-rose-500/20 px-3 py-1.5 text-xs font-medium text-rose-100 transition-colors hover:bg-rose-500/30"
              >
                Retry Connection
              </button>
            </div>
          )}

          {/* Content by active tab */}
          {activeTab === "overview" && (
            <>
              <StatsCards endpoints={endpoints} />
              <section className="space-y-3">
                <div className="flex items-center justify-between">
                  <h2 className="text-sm font-semibold uppercase tracking-wider text-slate-400">
                    Monitored Endpoints ({endpoints.length})
                  </h2>
                </div>
                {renderEndpointSection()}
              </section>
            </>
          )}

          {activeTab === "endpoints" && renderEndpointSection()}

          {activeTab === "settings" && renderSettingsPlaceholder()}
        </div>
      </main>

      {/* Add Endpoint Modal */}
      <AddEndpointModal
        isOpen={isAddModalOpen}
        onClose={() => setIsAddModalOpen(false)}
        onAdd={handleAddEndpoint}
        existingUrls={endpoints.map((ep) => ep.url)}
      />
      <EditEndpointModal
        endpoint={editTarget}
        onClose={() => setEditTarget(null)}
        onSave={handleUpdateEndpoint}
      />

      {/* Delete Confirmation Modal */}
      {deleteTarget && (
        <div className="fixed inset-0 z-50 flex items-center justify-center p-4">
          <div
            className="fixed inset-0 bg-black/70 backdrop-blur-xs"
            onClick={() => !deleting && setDeleteTarget(null)}
          />
          <div
            role="dialog"
            aria-modal="true"
            className="relative z-10 w-full max-w-sm rounded-2xl border border-slate-800 bg-[#151b28] p-6 shadow-2xl"
          >
            <div className="flex items-start justify-between gap-3">
              <div className="flex items-center gap-3">
                <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-rose-500/15 text-rose-400">
                  <Trash2 className="h-5 w-5" />
                </div>
                <div>
                  <h3 className="text-base font-semibold text-white">
                    Delete Endpoint
                  </h3>
                  <p className="text-xs text-slate-400">
                    This action cannot be undone.
                  </p>
                </div>
              </div>
              <button
                type="button"
                onClick={() => setDeleteTarget(null)}
                disabled={deleting}
                className="rounded-lg p-1 text-slate-400 hover:bg-slate-800 hover:text-white"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <p className="mt-4 text-sm text-slate-300">
              Are you sure you want to stop monitoring{" "}
              <span className="font-semibold text-white">{deleteTarget.name}</span>?
            </p>
            <p className="mt-1 truncate font-mono text-xs text-slate-500">
              {deleteTarget.url}
            </p>

            <div className="mt-6 flex items-center justify-end gap-2.5">
              <button
                type="button"
                onClick={() => setDeleteTarget(null)}
                disabled={deleting}
                className="rounded-lg border border-slate-700/80 px-4 py-2 text-sm font-medium text-slate-300 transition-colors hover:bg-slate-800 disabled:opacity-50"
              >
                Cancel
              </button>
              <button
                type="button"
                onClick={handleConfirmDelete}
                disabled={deleting}
                className="inline-flex items-center gap-2 rounded-lg bg-rose-600 px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-rose-500 disabled:opacity-60"
              >
                {deleting && <Loader2 className="h-4 w-4 animate-spin" />}
                Delete
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Toast Notification */}
      {toast && (
        <div className="fixed bottom-5 right-5 z-50 flex items-center gap-2.5 rounded-xl border border-slate-700/80 bg-[#151b28] px-4 py-3 text-sm shadow-xl">
          {toast.type === "success" ? (
            <CheckCircle2 className="h-4 w-4 shrink-0 text-emerald-400" />
          ) : (
            <AlertCircle className="h-4 w-4 shrink-0 text-rose-400" />
          )}
          <span className="text-slate-100">{toast.message}</span>
        </div>
      )}
    </div>
  );
}
