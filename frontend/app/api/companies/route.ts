// Proxies to company-service's "enriched" endpoint. That endpoint internally
// calls auth-service — so this one request exercises a real service-to-service hop.
const COMPANY_URL = process.env.COMPANY_SERVICE_URL ?? "http://localhost:8002";

export async function GET() {
  const res = await fetch(`${COMPANY_URL}/api/v1/companies/enriched`, {
    cache: "no-store",
  });
  return Response.json(await res.json(), { status: res.status });
}
