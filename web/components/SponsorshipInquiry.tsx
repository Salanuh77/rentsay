"use client";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { api } from "@/lib/client";
import { states } from "@/lib/states.mjs";

export function SponsorshipInquiry() {
  const [busy, setBusy] = useState(false),
    [error, setError] = useState(""),
    [sent, setSent] = useState(false);
  const confirmation = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    if (sent) confirmation.current?.focus();
  }, [sent]);
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    const values = new FormData(event.currentTarget);
    const payload = Object.fromEntries(
      ["business_name", "email", "city", "state", "website", "note"].map(
        (key) => [key, String(values.get(key) || "").trim()],
      ),
    );
    setBusy(true);
    setError("");
    try {
      await api("/sponsorship-inquiries", payload);
      setSent(true);
    } catch (failure) {
      setError((failure as Error).message);
    } finally {
      setBusy(false);
    }
  }
  if (sent)
    return (
      <section className="formPanel">
        <h2 ref={confirmation} tabIndex={-1}>
          Inquiry received
        </h2>
        <p>
          The RentSay team can follow up at your business email about the area
          you requested.
        </p>
      </section>
    );
  return (
    <form className="formPanel" onSubmit={submit}>
      <label>
        Business name
        <input
          required
          maxLength={160}
          autoComplete="organization"
          name="business_name"
        />
      </label>
      <label>
        Business email
        <input
          required
          type="email"
          maxLength={254}
          autoComplete="email"
          name="email"
        />
      </label>
      <div className="sponsorLocation">
        <label>
          Desired city (optional for statewide placements)
          <input maxLength={100} autoComplete="address-level2" name="city" />
        </label>
        <label>
          Desired state
          <select
            required
            name="state"
            autoComplete="address-level1"
            defaultValue=""
          >
            <option value="" disabled>
              Select a state
            </option>
            {states.map(([, code, name]) => (
              <option key={code} value={code}>
                {name}
              </option>
            ))}
          </select>
        </label>
      </div>
      <label>
        Business website (optional)
        <input
          type="url"
          pattern="https://.+"
          title="Enter a website beginning with https://"
          name="website"
          placeholder="https://"
          maxLength={1800}
        />
      </label>
      <label>
        Note for our team (optional)
        <textarea name="note" rows={4} maxLength={2000} />
      </label>
      <p className="smallNote">
        We use these details to respond to your inquiry. Sponsorship details and
        invoicing are confirmed separately.
      </p>
      {error && <p role="alert">{error}</p>}
      <button type="submit" className="button dark" disabled={busy}>
        {busy ? "Sending…" : "Send inquiry"}
      </button>
    </form>
  );
}
