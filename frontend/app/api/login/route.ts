// Proxies the browser's login request to the auth-service.
// The browser never talks to auth-service directly — same pattern as real FindITQ.
const AUTH_URL = process.env.AUTH_SERVICE_URL ?? "http://localhost:8001";

export async function POST(request: Request) {
  const body = await request.json();
  const res = await fetch(`${AUTH_URL}/api/v1/login`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  return Response.json(await res.json(), { status: res.status });
}
