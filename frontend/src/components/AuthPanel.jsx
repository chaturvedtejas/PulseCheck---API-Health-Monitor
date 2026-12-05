import { useState } from "react";
import { Activity, AlertCircle, ArrowRight, Loader2, ShieldCheck } from "lucide-react";
import { login, register, setAuthToken } from "../services/api";

export default function AuthPanel({ onAuthenticated }) {
  const [mode, setMode] = useState("login");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const handleSubmit = async (event) => {
    event.preventDefault();
    setError("");
    setSubmitting(true);
    try {
      const session = await (mode === "login" ? login : register)({
        email: email.trim(),
        password,
      });
      setAuthToken(session.token);
      onAuthenticated(session.user);
    } catch (requestError) {
      setError(requestError.message || "Unable to authenticate. Please try again.");
    } finally {
      setSubmitting(false);
    }
  };

  const toggleMode = () => {
    setMode((current) => (current === "login" ? "register" : "login"));
    setError("");
  };

  return (
    <main className="flex min-h-screen items-center justify-center bg-[#0b0f17] px-4 py-10 text-slate-100">
      <div className="grid w-full max-w-4xl overflow-hidden rounded-2xl border border-slate-800 bg-[#111724] shadow-2xl shadow-black/30 md:grid-cols-[1.05fr_0.95fr]">
        <section className="hidden flex-col justify-between bg-gradient-to-br from-indigo-600/25 via-[#111724] to-blue-500/10 p-10 md:flex">
          <div className="flex items-center gap-3">
            <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-indigo-500 text-white">
              <Activity className="h-5 w-5" />
            </div>
            <div>
              <p className="font-semibold text-white">PulseCheck</p>
              <p className="text-xs text-slate-400">API Health Monitor</p>
            </div>
          </div>
          <div>
            <p className="mb-3 text-xs font-semibold uppercase tracking-[0.2em] text-indigo-300">
              Know before your users do
            </p>
            <h1 className="max-w-sm text-3xl font-semibold leading-tight text-white">
              Keep every API in view.
            </h1>
            <p className="mt-4 max-w-sm text-sm leading-6 text-slate-400">
              Monitor availability, review response-time history, and get notified when a service changes status.
            </p>
          </div>
          <div className="flex items-center gap-2 text-xs text-slate-400">
            <ShieldCheck className="h-4 w-4 text-emerald-400" />
            Private, account-scoped endpoint monitoring
          </div>
        </section>

        <section className="p-6 sm:p-9">
          <div className="mb-7 flex items-center gap-3 md:hidden">
            <div className="flex h-9 w-9 items-center justify-center rounded-lg bg-indigo-500 text-white">
              <Activity className="h-4 w-4" />
            </div>
            <span className="font-semibold text-white">PulseCheck</span>
          </div>
          <p className="text-xs font-semibold uppercase tracking-[0.18em] text-indigo-300">
            {mode === "login" ? "Welcome back" : "Get started"}
          </p>
          <h2 className="mt-2 text-2xl font-semibold text-white">
            {mode === "login" ? "Sign in to your account" : "Create your account"}
          </h2>
          <p className="mt-2 text-sm text-slate-400">
            {mode === "login"
              ? "Your services and history are ready when you are."
              : "Register to start monitoring your public APIs."}
          </p>

          <form onSubmit={handleSubmit} className="mt-7 space-y-4">
            {error && (
              <div role="alert" className="flex items-start gap-2 rounded-lg border border-rose-500/30 bg-rose-500/10 px-3 py-2.5 text-sm text-rose-200">
                <AlertCircle className="mt-0.5 h-4 w-4 shrink-0 text-rose-400" />
                <span>{error}</span>
              </div>
            )}
            <div>
              <label htmlFor="account-email" className="text-xs font-medium text-slate-300">Email address</label>
              <input
                id="account-email"
                type="email"
                autoComplete="email"
                required
                maxLength={254}
                value={email}
                onChange={(event) => setEmail(event.target.value)}
                className="mt-1.5 w-full rounded-lg border border-slate-700 bg-[#0b0f17] px-3.5 py-2.5 text-sm text-white outline-none transition focus:border-indigo-500 focus:ring-1 focus:ring-indigo-500"
                placeholder="you@example.com"
              />
            </div>
            <div>
              <label htmlFor="account-password" className="text-xs font-medium text-slate-300">Password</label>
              <input
                id="account-password"
                type="password"
                autoComplete={mode === "login" ? "current-password" : "new-password"}
                required
                minLength={mode === "register" ? 10 : 1}
                maxLength={72}
                value={password}
                onChange={(event) => setPassword(event.target.value)}
                className="mt-1.5 w-full rounded-lg border border-slate-700 bg-[#0b0f17] px-3.5 py-2.5 text-sm text-white outline-none transition focus:border-indigo-500 focus:ring-1 focus:ring-indigo-500"
                placeholder={mode === "register" ? "At least 10 characters" : "Enter your password"}
              />
            </div>
            <button
              type="submit"
              disabled={submitting}
              className="mt-2 inline-flex w-full items-center justify-center gap-2 rounded-lg bg-indigo-600 px-4 py-2.5 text-sm font-medium text-white transition hover:bg-indigo-500 disabled:cursor-not-allowed disabled:opacity-60"
            >
              {submitting ? <Loader2 className="h-4 w-4 animate-spin" /> : <ArrowRight className="h-4 w-4" />}
              {submitting ? "Please wait..." : mode === "login" ? "Sign in" : "Create account"}
            </button>
          </form>

          <p className="mt-6 text-center text-sm text-slate-400">
            {mode === "login" ? "New to PulseCheck?" : "Already have an account?"}{" "}
            <button type="button" onClick={toggleMode} className="font-medium text-indigo-300 hover:text-indigo-200">
              {mode === "login" ? "Create an account" : "Sign in"}
            </button>
          </p>
          {mode === "register" && (
            <p className="mt-4 text-center text-[11px] leading-5 text-slate-500">
              Passwords are securely hashed. Keep your account credentials private.
            </p>
          )}
        </section>
      </div>
    </main>
  );
}
