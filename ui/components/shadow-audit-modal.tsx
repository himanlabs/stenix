"use client";

import { useState } from "react";
import Link from "next/link";
import {
  Calendar,
  Check,
  CheckCircle2,
  Copy,
  Server,
  ShieldCheck,
  Terminal,
  X,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";

type ProviderId = "openai" | "anthropic" | "gemini" | "openrouter";

const PROVIDER_CONFIG: Record<
  ProviderId,
  { label: string; upstream: string; sdkEnv: string }
> = {
  openai: {
    label: "OpenAI",
    upstream: "https://api.openai.com",
    sdkEnv: 'export OPENAI_BASE_URL="http://localhost:8080/openai/v1"',
  },
  anthropic: {
    label: "Anthropic",
    upstream: "https://api.anthropic.com",
    sdkEnv: 'export ANTHROPIC_BASE_URL="http://localhost:8080/anthropic"',
  },
  gemini: {
    label: "Google Gemini",
    upstream: "https://generativelanguage.googleapis.com",
    sdkEnv: 'export OPENAI_BASE_URL="http://localhost:8080/gemini/v1beta/openai"',
  },
  openrouter: {
    label: "OpenRouter",
    upstream: "https://openrouter.ai/api",
    sdkEnv: 'export OPENAI_BASE_URL="http://localhost:8080/openrouter/v1"',
  },
};

const CALCOM_URL = process.env.NEXT_PUBLIC_CALCOM_URL || "";

interface ShadowAuditModalProps {
  open: boolean;
  onClose: () => void;
  monthlySpend: number;
  avgTurns: number;
  estGrossSaved: number;
}

export function ShadowAuditModal({
  open,
  onClose,
  monthlySpend,
  avgTurns,
  estGrossSaved,
}: ShadowAuditModalProps) {
  const [email, setEmail] = useState("");
  const [company, setCompany] = useState("");
  const [provider, setProvider] = useState<ProviderId>("openai");
  const [deployment, setDeployment] = useState<"vpc" | "cloud">("vpc");
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [auditId, setAuditId] = useState<string | null>(null);
  const [copiedStep, setCopiedStep] = useState<string | null>(null);

  if (!open) return null;

  const cfg = PROVIDER_CONFIG[provider];

  const envSnippet = `UPSTREAM_URL=${cfg.upstream}
STENIX_MODE=shadow
STENIX_CACHE_MODE=prefix_lock
STENIX_FOLD=false`;

  const dockerSnippet = `cd gateway
docker compose up -d --build`;

  const copyText = (key: string, text: string) => {
    navigator.clipboard.writeText(text);
    setCopiedStep(key);
    setTimeout(() => setCopiedStep(null), 1800);
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      const res = await fetch("/api/audit-request", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          email,
          company,
          provider,
          monthlySpend,
          avgTurns,
          deployment,
        }),
      });
      const data = await res.json();
      if (!res.ok) {
        setError(data.error || "Failed to register shadow audit.");
      } else {
        setAuditId(data.auditId);
      }
    } catch {
      setError("Network error submitting audit request.");
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/80 p-4 backdrop-blur-sm"
      role="dialog"
      aria-modal="true"
      aria-label="Deploy 48-Hour Shadow Audit"
    >
      <div className="relative max-h-[90vh] w-full max-w-4xl overflow-y-auto rounded-2xl border border-white/15 bg-[#09090d] shadow-2xl shadow-emerald-950/30">
        {/* Header */}
        <div className="flex items-center justify-between border-b border-white/[0.08] px-6 py-4">
          <div className="flex items-center gap-3">
            <Badge
              variant="outline"
              className="border-emerald-500/30 bg-emerald-500/10 font-mono text-xs text-emerald-300"
            >
              48-HOUR SHADOW AUDIT
            </Badge>
            <h3 className="text-base font-semibold text-white">
              Zero-Risk Savings Verification
            </h3>
          </div>
          <button
            onClick={onClose}
            className="rounded-lg p-1.5 text-zinc-400 transition hover:bg-white/10 hover:text-white"
            aria-label="Close modal"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="grid gap-6 p-6 lg:grid-cols-12">
          {/* Left: Onboarding Form */}
          <div className="lg:col-span-5">
            {auditId ? (
              <div className="rounded-xl border border-emerald-500/30 bg-emerald-950/20 p-5">
                <div className="flex items-center gap-2 text-emerald-300">
                  <CheckCircle2 className="h-5 w-5" />
                  <span className="font-medium">Shadow Audit Registered</span>
                </div>
                <p className="mt-2 text-xs leading-relaxed text-zinc-300">
                  Audit ID{" "}
                  <code className="rounded bg-black/40 px-1.5 py-0.5 font-mono text-emerald-300">
                    {auditId}
                  </code>{" "}
                  is configured for <span className="text-white">{cfg.label}</span> (
                  {deployment === "vpc" ? "Self-Hosted VPC" : "Managed Cloud Beta"}).
                </p>
                <p className="mt-3 text-xs text-zinc-400">
                  Estimated target savings from your ROI model:{" "}
                  <span className="font-mono font-semibold text-emerald-400">
                    ~${estGrossSaved.toLocaleString()}/mo
                  </span>
                </p>
                <div className="mt-5 flex flex-col gap-2">
                  <Button
                    asChild
                    className="w-full bg-emerald-400 font-medium text-zinc-950 hover:bg-emerald-300"
                  >
                    <Link href="/dashboard">Open Live Control Plane</Link>
                  </Button>
                  {CALCOM_URL && (
                    <Button
                      asChild
                      variant="outline"
                      className="w-full border-white/15 bg-white/[0.03] text-zinc-200 hover:bg-white/[0.08]"
                    >
                      <a href={CALCOM_URL} target="_blank" rel="noreferrer">
                        <Calendar className="mr-2 h-4 w-4" />
                        Book 15-Min Architecture Review
                      </a>
                    </Button>
                  )}
                </div>
              </div>
            ) : (
              <form onSubmit={handleSubmit} className="space-y-4">
                <div>
                  <label className="mb-1.5 block font-mono text-xs text-zinc-400">
                    WORK EMAIL *
                  </label>
                  <input
                    type="email"
                    required
                    value={email}
                    onChange={(e) => setEmail(e.target.value)}
                    placeholder="founder@company.com"
                    className="w-full rounded-lg border border-white/10 bg-zinc-900/90 px-3 py-2 text-sm text-white placeholder:text-zinc-500 focus:border-emerald-400/60 focus:outline-none"
                  />
                </div>

                <div>
                  <label className="mb-1.5 block font-mono text-xs text-zinc-400">
                    COMPANY / AGENT PRODUCT
                  </label>
                  <input
                    type="text"
                    value={company}
                    onChange={(e) => setCompany(e.target.value)}
                    placeholder="Acme QA Agents"
                    className="w-full rounded-lg border border-white/10 bg-zinc-900/90 px-3 py-2 text-sm text-white placeholder:text-zinc-500 focus:border-emerald-400/60 focus:outline-none"
                  />
                </div>

                <div>
                  <label className="mb-1.5 block font-mono text-xs text-zinc-400">
                    PRIMARY LLM PROVIDER
                  </label>
                  <div className="grid grid-cols-2 gap-2">
                    {(Object.keys(PROVIDER_CONFIG) as ProviderId[]).map((key) => (
                      <button
                        type="button"
                        key={key}
                        onClick={() => setProvider(key)}
                        className={`rounded-lg border px-3 py-2 text-left font-mono text-xs transition ${
                          provider === key
                            ? "border-emerald-400/50 bg-emerald-400/10 text-emerald-200"
                            : "border-white/10 bg-zinc-900/60 text-zinc-400 hover:text-zinc-200"
                        }`}
                      >
                        {PROVIDER_CONFIG[key].label}
                      </button>
                    ))}
                  </div>
                </div>

                <div>
                  <label className="mb-1.5 block font-mono text-xs text-zinc-400">
                    DEPLOYMENT MODEL
                  </label>
                  <div className="grid grid-cols-2 gap-2">
                    <button
                      type="button"
                      onClick={() => setDeployment("vpc")}
                      className={`rounded-lg border px-3 py-2 text-left text-xs transition ${
                        deployment === "vpc"
                          ? "border-emerald-400/50 bg-emerald-400/10 text-emerald-200"
                          : "border-white/10 bg-zinc-900/60 text-zinc-400 hover:text-zinc-200"
                      }`}
                    >
                      <div className="font-medium">Self-Hosted VPC</div>
                      <div className="text-[11px] text-zinc-400">Zero data egress</div>
                    </button>
                    <button
                      type="button"
                      onClick={() => setDeployment("cloud")}
                      className={`rounded-lg border px-3 py-2 text-left text-xs transition ${
                        deployment === "cloud"
                          ? "border-emerald-400/50 bg-emerald-400/10 text-emerald-200"
                          : "border-white/10 bg-zinc-900/60 text-zinc-400 hover:text-zinc-200"
                      }`}
                    >
                      <div className="font-medium">Managed Cloud</div>
                      <div className="text-[11px] text-zinc-400">Hosted proxy beta</div>
                    </button>
                  </div>
                </div>

                {error && (
                  <p className="rounded-lg border border-red-500/30 bg-red-950/30 px-3 py-2 text-xs text-red-300">
                    {error}
                  </p>
                )}

                <Button
                  type="submit"
                  disabled={submitting}
                  className="w-full bg-emerald-400 font-medium text-zinc-950 hover:bg-emerald-300"
                >
                  {submitting ? "Generating Audit..." : "Start 48-Hour Shadow Audit"}
                </Button>

                {CALCOM_URL && (
                  <a
                    href={CALCOM_URL}
                    target="_blank"
                    rel="noreferrer"
                    className="flex items-center justify-center gap-1.5 pt-1 text-xs text-zinc-400 transition hover:text-white"
                  >
                    <Calendar className="h-3.5 w-3.5" />
                    <span>Or book a 15-min walkthrough</span>
                  </a>
                )}
              </form>
            )}
          </div>

          {/* Right: 3-Step Live Docker Quickstart */}
          <div className="space-y-4 rounded-xl border border-white/10 bg-zinc-950/90 p-5 lg:col-span-7">
            <div className="flex items-center justify-between">
              <div className="flex items-center gap-2 text-sm font-medium text-white">
                <Server className="h-4 w-4 text-emerald-400" />
                <span>3-Step Shadow Audit Setup ({cfg.label})</span>
              </div>
              <span className="flex items-center gap-1 font-mono text-[11px] text-emerald-300">
                <ShieldCheck className="h-3.5 w-3.5" />
                Read-only traffic
              </span>
            </div>

            {/* Step 1 */}
            <div>
              <div className="mb-1.5 flex items-center justify-between font-mono text-[11px] text-zinc-400">
                <span>1. SET gateway/.env (SHADOW MODE)</span>
                <button
                  type="button"
                  onClick={() => copyText("env", envSnippet)}
                  className="inline-flex items-center gap-1 text-zinc-400 hover:text-white"
                >
                  {copiedStep === "env" ? (
                    <Check className="h-3 w-3 text-emerald-400" />
                  ) : (
                    <Copy className="h-3 w-3" />
                  )}
                  <span>{copiedStep === "env" ? "Copied" : "Copy"}</span>
                </button>
              </div>
              <pre className="overflow-x-auto rounded-lg border border-white/10 bg-black/50 p-3 font-mono text-xs text-emerald-200">
                {envSnippet}
              </pre>
            </div>

            {/* Step 2 */}
            <div>
              <div className="mb-1.5 flex items-center justify-between font-mono text-[11px] text-zinc-400">
                <span>2. BOOT DOCKER GATEWAY (:8080 & :9090)</span>
                <button
                  type="button"
                  onClick={() => copyText("docker", dockerSnippet)}
                  className="inline-flex items-center gap-1 text-zinc-400 hover:text-white"
                >
                  {copiedStep === "docker" ? (
                    <Check className="h-3 w-3 text-emerald-400" />
                  ) : (
                    <Copy className="h-3 w-3" />
                  )}
                  <span>{copiedStep === "docker" ? "Copied" : "Copy"}</span>
                </button>
              </div>
              <pre className="overflow-x-auto rounded-lg border border-white/10 bg-black/50 p-3 font-mono text-xs text-zinc-200">
                {dockerSnippet}
              </pre>
            </div>

            {/* Step 3 */}
            <div>
              <div className="mb-1.5 flex items-center justify-between font-mono text-[11px] text-zinc-400">
                <span>3. POINT YOUR AGENT SDK & WATCH /dashboard</span>
                <button
                  type="button"
                  onClick={() => copyText("sdk", cfg.sdkEnv)}
                  className="inline-flex items-center gap-1 text-zinc-400 hover:text-white"
                >
                  {copiedStep === "sdk" ? (
                    <Check className="h-3 w-3 text-emerald-400" />
                  ) : (
                    <Copy className="h-3 w-3" />
                  )}
                  <span>{copiedStep === "sdk" ? "Copied" : "Copy"}</span>
                </button>
              </div>
              <pre className="overflow-x-auto rounded-lg border border-white/10 bg-black/50 p-3 font-mono text-xs text-sky-300">
                {cfg.sdkEnv}
              </pre>
              <p className="mt-2 flex items-center gap-1.5 text-xs text-zinc-400">
                <Terminal className="h-3.5 w-3.5 text-emerald-400" />
                <span>
                  Shadow Mode forwards your raw payloads untouched while logging model-aware
                  savings & cache hits to{" "}
                  <Link href="/dashboard" className="text-emerald-300 underline">
                    /dashboard
                  </Link>
                  .
                </span>
              </p>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
