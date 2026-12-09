import { NextResponse } from "next/server";

interface AuditRequestBody {
  email?: string;
  company?: string;
  provider?: string;
  monthlySpend?: number;
  avgTurns?: number;
  deployment?: string;
  plan?: string;
}

export async function POST(req: Request) {
  try {
    const body: AuditRequestBody = await req.json();
    const email = (body.email || "").trim();
    const company = (body.company || "").trim();
    const provider = (body.provider || "openai").toLowerCase();
    const monthlySpend = Number(body.monthlySpend || 25000);
    const avgTurns = Number(body.avgTurns || 14);
    const deployment = body.deployment === "cloud" ? "cloud" : "vpc";
    const plan = (body.plan || "shadow-audit").trim();

    if (!email || !email.includes("@")) {
      return NextResponse.json(
        { error: "Please enter a valid work email address." },
        { status: 400 }
      );
    }

    const auditId = `stenix_audit_${Date.now().toString(36)}`;

    const webhookUrl = process.env.AUDIT_WEBHOOK_URL;
    if (webhookUrl) {
      await fetch(webhookUrl, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          auditId,
          email,
          company,
          provider,
          monthlySpend,
          avgTurns,
          deployment,
          plan,
          createdAt: new Date().toISOString(),
        }),
      }).catch(() => {});
    }

    return NextResponse.json({
      ok: true,
      auditId,
      email,
      provider,
      deployment,
      plan,
    });
  } catch {
    return NextResponse.json(
      { error: "Invalid request payload." },
      { status: 400 }
    );
  }
}
