// Server-side aggregator: asks both backend services for their /health.
// These URLs come from server env vars set per environment (local/UAT).
const AUTH_URL = process.env.AUTH_SERVICE_URL ?? "http://localhost:8001";
const COMPANY_URL = process.env.COMPANY_SERVICE_URL ?? "http://localhost:8002";
const CHATBOT_URL = process.env.CHATBOT_SERVICE_URL ?? "http://localhost:8010";

async function probe(name: string, base: string) {
  try {
    const res = await fetch(`${base}/health`, { cache: "no-store" });
    return await res.json();
  } catch {
    return { service: name, status: "unreachable", error: `${name} unreachable` };
  }
}

export async function GET() {
  const results = await Promise.all([
    probe("auth-service", AUTH_URL),
    probe("company-service", COMPANY_URL),
    probe("chatbot-service", CHATBOT_URL),
  ]);
  return Response.json(results);
}
