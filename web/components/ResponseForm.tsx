"use client";
import { useState } from "react";
import { api } from "@/lib/client";
export function ResponseForm({ review }: { review: number }) {
  const [message, setMessage] = useState(""),
    [busy, setBusy] = useState(false);
  return (
    <details className="replyControl">
      <summary>Respond as a representative</summary>
      <form
        onSubmit={async (e) => {
          e.preventDefault();
          const f = e.currentTarget;
          setBusy(true);
          try {
            await api("/reviews/" + review + "/response", {
              body: new FormData(f).get("body"),
            });
            setMessage("Response submitted for moderation.");
            f.reset();
          } catch (err) {
            setMessage((err as Error).message);
          } finally {
            setBusy(false);
          }
        }}
      >
        <label>
          Representative response
          <textarea
            name="body"
            rows={3}
            minLength={10}
            maxLength={2000}
            required
          />
        </label>
        <small>
          Sign in with the verified representative account for this landlord.
        </small>
        <button disabled={busy} className="button light">
          Submit response
        </button>
        <p role="status">{message}</p>
      </form>
    </details>
  );
}
