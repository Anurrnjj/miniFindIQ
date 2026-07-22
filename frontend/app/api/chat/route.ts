// Proxies chat messages to the Python chatbot-service.
const CHATBOT_URL = process.env.CHATBOT_SERVICE_URL ?? "http://localhost:8010";

export async function POST(request: Request) {
  const body = await request.json();
  const res = await fetch(`${CHATBOT_URL}/api/v1/chat`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  return Response.json(await res.json(), { status: res.status });
}
