"use client";

import { useEffect, useState } from "react";

type Health = { service: string; status: string } | { error: string };

export default function Home() {
  const [health, setHealth] = useState<Health[]>([]);
  const [email, setEmail] = useState("you@findiq.test");
  const [token, setToken] = useState("");
  const [message, setMessage] = useState("Hello mini-findiq");
  const [reply, setReply] = useState("");
  const [companies, setCompanies] = useState<
    { id: number; name: string; owner_email: string; owner_is_registered?: boolean }[]
  >([]);

  // Poll both services' /health through our own API route.
  async function refreshHealth() {
    const res = await fetch("/api/health");
    setHealth(await res.json());
  }

  useEffect(() => {
    refreshHealth();
    const t = setInterval(refreshHealth, 5000);
    return () => clearInterval(t);
  }, []);

  async function login() {
    const res = await fetch("/api/login", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ email }),
    });
    const data = await res.json();
    setToken(data.token ? data.token.slice(0, 32) + "…" : JSON.stringify(data));
  }

  async function loadCompanies() {
    const res = await fetch("/api/companies");
    const data = await res.json();
    setCompanies(data.companies ?? []);
  }

  async function sendChat() {
    const res = await fetch("/api/chat", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ message }),
    });
    const data = await res.json();
    setReply(data.reply ?? JSON.stringify(data));
  }

  return (
    <main>
      <h1>mini-FindIQ</h1>
      <p style={{ color: "#666" }}>
        Practice app · version {process.env.NEXT_PUBLIC_APP_VERSION} · env{" "}
        {process.env.NEXT_PUBLIC_ENVIRONMENT ?? "local"}
      </p>

      <section>
        <h2>Service health</h2>
        <ul>
          {health.map((h, i) => (
            <li key={i}>
              {"service" in h ? (
                <>
                  <strong>{h.service}</strong>:{" "}
                  <span style={{ color: h.status === "healthy" ? "green" : "red" }}>
                    {h.status}
                  </span>
                </>
              ) : (
                <span style={{ color: "red" }}>{h.error}</span>
              )}
            </li>
          ))}
        </ul>
      </section>

      <section>
        <h2>Auth service — login</h2>
        <input value={email} onChange={(e) => setEmail(e.target.value)} />
        <button onClick={login}>Login</button>
        {token && <p>Token: <code>{token}</code></p>}
      </section>

      <section>
        <h2>Company service → auth service (inter-service call)</h2>
        <button onClick={loadCompanies}>Load companies (enriched)</button>
        <ul>
          {companies.map((c) => (
            <li key={c.id}>
              <strong>{c.name}</strong> — owner {c.owner_email} —{" "}
              {c.owner_is_registered ? "✅ registered user" : "❌ not registered"}
            </li>
          ))}
        </ul>
      </section>

      <section>
        <h2>Chatbot service</h2>
        <input value={message} onChange={(e) => setMessage(e.target.value)} />
        <button onClick={sendChat}>Send</button>
        {reply && <p>Reply: {reply}</p>}
      </section>
    </main>
  );
}
