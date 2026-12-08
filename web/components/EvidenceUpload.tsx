"use client";
import { useState } from "react";
export function EvidenceUpload({ review }: { review: number }) {
  const [message, setMessage] = useState(""),
    [busy, setBusy] = useState(false);
  return (
    <details className="upload">
      <summary>Optional private tenancy verification</summary>
      <p>
        A reviewer can check a redacted PDF. Remove account numbers and
        unrelated personal details. Your file stays private.
      </p>
      <form
        onSubmit={async (e) => {
          e.preventDefault();
          const file = new FormData(e.currentTarget).get("evidence");
          if (
            !(file instanceof File) ||
            !file.size ||
            file.size > 5 * 1024 * 1024
          ) {
            setMessage("Choose a PDF no larger than 5 MiB.");
            return;
          }
          setBusy(true);
          try {
            const res = await fetch("/api/reviews/" + review + "/evidence", {
              method: "POST",
              credentials: "same-origin",
              headers: { "content-type": "application/pdf" },
              body: file,
            });
            if (!res.ok)
              throw new Error(
                (await res.json()).error || "Upload unavailable.",
              );
            setMessage("Evidence received for private review.");
          } catch (err) {
            setMessage((err as Error).message);
          } finally {
            setBusy(false);
          }
        }}
      >
        <label>
          Verification document
          <input
            type="file"
            accept="application/pdf"
            name="evidence"
            required
          />
        </label>
        <button className="button light" disabled={busy}>
          Upload PDF
        </button>
      </form>
      <p role="status">{message}</p>
    </details>
  );
}
