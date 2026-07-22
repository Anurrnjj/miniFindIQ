"""chatbot-service — a tiny stand-in for FindITQ's Python/FastAPI chatbot.

Same shape as the real one: FastAPI app, its own Postgres database
(database-per-service), a /health endpoint the pipeline probes, and a
"secret" (OPENROUTER_API_KEY) that is read from the environment at runtime.

To keep it dependency-light there's no real LLM call — the bot echoes with a
canned reply. Swapping in a real OpenRouter call later is a one-function change.
"""

import os
import time

from fastapi import FastAPI
from pydantic import BaseModel
from sqlalchemy import Column, DateTime, Integer, String, create_engine, func, text
from sqlalchemy.orm import declarative_base, sessionmaker

DATABASE_URL = os.getenv(
    "DATABASE_URL",
    "postgresql://findiq:findiq@localhost:5432/chatbot_db",
)
# Present only to demonstrate runtime secret injection; not actually called.
OPENROUTER_API_KEY = os.getenv("OPENROUTER_API_KEY", "")
PORT = int(os.getenv("PORT", "8010"))

Base = declarative_base()


class Message(Base):
    __tablename__ = "messages"
    id = Column(Integer, primary_key=True)
    prompt = Column(String, nullable=False)
    reply = Column(String, nullable=False)
    created_at = Column(DateTime(timezone=True), server_default=func.now())


def make_engine():
    """Retry the DB connection — in Docker, Postgres may still be starting."""
    for attempt in range(1, 11):
        try:
            engine = create_engine(DATABASE_URL, pool_pre_ping=True)
            with engine.connect() as conn:
                conn.execute(text("SELECT 1"))
            return engine
        except Exception as exc:  # noqa: BLE001 - broad on purpose during boot
            print(f"db not ready (attempt {attempt}/10): {exc}", flush=True)
            time.sleep(3)
    raise RuntimeError("could not connect to database after 10 attempts")


engine = make_engine()
Base.metadata.create_all(engine)  # auto-migrate, like the Go services
SessionLocal = sessionmaker(bind=engine)

app = FastAPI(title="mini-findiq chatbot-service")


class ChatRequest(BaseModel):
    message: str


@app.get("/health")
def health():
    """Cheap, honest health check for the deploy pipeline."""
    try:
        with engine.connect() as conn:
            conn.execute(text("SELECT 1"))
        return {"status": "healthy", "service": "chatbot-service"}
    except Exception:  # noqa: BLE001
        return {"status": "unhealthy", "service": "chatbot-service"}


@app.post("/api/v1/chat")
def chat(req: ChatRequest):
    reply = f"You said: '{req.message}'. (mini-findiq bot — {len(req.message)} chars received)"
    session = SessionLocal()
    try:
        row = Message(prompt=req.message, reply=reply)
        session.add(row)
        session.commit()
        return {"reply": reply, "llm_configured": bool(OPENROUTER_API_KEY)}
    finally:
        session.close()


@app.get("/api/v1/history")
def history():
    session = SessionLocal()
    try:
        rows = session.query(Message).order_by(Message.id.desc()).limit(20).all()
        return {
            "messages": [
                {"id": r.id, "prompt": r.prompt, "reply": r.reply} for r in rows
            ]
        }
    finally:
        session.close()


if __name__ == "__main__":
    import uvicorn

    uvicorn.run(app, host="0.0.0.0", port=PORT)
