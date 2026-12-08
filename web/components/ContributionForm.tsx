"use client";
import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { useSession, type SessionAccount } from "./Session";
import { VerificationGate } from "./VerificationGate";
import { ExistingRecord, RecordMatches } from "./RecordLookup";
import { api, ApiError } from "@/lib/client";
import {
  submissionModes,
  submissionPayload,
  contributionUrl,
  propertyDraft,
  propertySearchUrl,
} from "@/lib/submissions.mjs";
import { states } from "@/lib/states.mjs";
import { label } from "@/lib/format.mjs";
import type { RecordChoice } from "@/lib/models";
export type ContributionMode = keyof typeof submissionModes;
const kinds = [
  "individual",
  "corporation",
  "LLC",
  "management organization",
  "housing authority",
  "recorded owner",
  "leasing agent",
];
const roles = [
  "landlord",
  "manager",
  "owner",
  "recorded owner",
  "leasing agent",
  "housing authority",
];
export function ContributionForm({
  initialMode,
  initialLandlord,
  initialProperty,
  searchContext,
}: {
  initialMode: ContributionMode;
  initialLandlord: RecordChoice | null;
  initialProperty: RecordChoice | null;
  searchContext: { q: string; state: string; has_photo: string } | null;
}) {
  const session = useSession(),
    [mode, setMode] = useState(initialMode),
    [landlord, setLandlord] = useState(initialLandlord),
    [property, setProperty] = useState(initialProperty);
  const draft = propertyDraft(searchContext),
    back = searchContext ? propertySearchUrl(searchContext) : "/discover";
  const [name, setName] = useState(""),
    [address, setAddress] = useState(draft.address),
    [state, setState] = useState(draft.state),
    [busy, setBusy] = useState(false),
    [error, setError] = useState(""),
    [expired, setExpired] = useState(false),
    [saved, setSaved] = useState<{ id: number; status: string } | null>(null);
  const alert = useRef<HTMLDivElement>(null),
    confirmation = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    if (error) alert.current?.focus();
  }, [error]);
  useEffect(() => {
    if (saved) confirmation.current?.focus();
  }, [saved]);
  const shape = submissionModes[mode],
    returnTo = contributionUrl(mode, landlord?.id, property?.id, searchContext);
  async function submit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    setBusy(true);
    try {
      const body = submissionPayload(
        mode,
        new FormData(event.currentTarget),
        landlord?.id,
        property?.id,
      );
      if (expired) {
        const user = await api<SessionAccount>("/auth/me");
        setExpired(false);
        if (user.handle !== session.handle) {
          session.setAccount(user);
          setError(
            "Your signed-in alias changed. Check the alias before submitting.",
          );
          return;
        }
      }
      setSaved(await api<{ id: number; status: string }>("/submissions", body));
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) setExpired(true);
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="narrow contentPage">
      <Link className="back" href={back}>
        {searchContext ? "← Property search" : "← Landlord directory"}
      </Link>
      <span className="eyebrow">
        <i className="stroke" />
        Community records
      </span>
      <h1>Add a landlord or property</h1>
      {saved ? (
        <div className="formPanel">
          <h2 ref={confirmation} tabIndex={-1}>
            {saved.status === "pending"
              ? "Submission pending review"
              : "Submission already received"}
          </h2>
          <p>
            Submission #{saved.id} · {label(saved.status)}
          </p>
          <p>
            Moderators check supporting information and existing records before
            publishing a contribution.
          </p>
          <Link className="arrowLink" href={back}>
            {searchContext
              ? "Return to property search"
              : "Return to directory"}
          </Link>
        </div>
      ) : (
        <>
          <p className="lead">
            Suggest a rental record or a documented relationship for moderator
            review.
          </p>
          <div className="formPanel">
            <label>
              What are you adding?
              <select
                value={mode}
                onChange={(e) => {
                  setMode(e.target.value as ContributionMode);
                  setError("");
                }}
              >
                {Object.entries(submissionModes).map(([id, s]) => (
                  <option key={id} value={id}>
                    {s.label}
                  </option>
                ))}
              </select>
            </label>
            {session.loading ? (
              <p>Checking session…</p>
            ) : !session.handle ? (
              <>
                <p>Sign in to submit this contribution.</p>
                <Link
                  className="button dark"
                  href={"/account?next=" + encodeURIComponent(returnTo)}
                >
                  Sign in to contribute
                </Link>
              </>
            ) : session.account?.verification_required ? (
              <VerificationGate next={returnTo} />
            ) : (
              <form className="contributionFields" onSubmit={submit}>
                <small>
                  Submitting as <strong>{session.handle}</strong>. Check
                  possible matches to avoid duplicate records.
                </small>
                {shape.landlord !== "omit" && (
                  <fieldset>
                    <legend>Landlord or organization</legend>
                    {shape.landlord === "existing" ? (
                      <ExistingRecord
                        type="landlord"
                        value={landlord}
                        onPick={setLandlord}
                      />
                    ) : (
                      <>
                        <label>
                          Public landlord name
                          <input
                            name="name"
                            required
                            maxLength={200}
                            value={name}
                            onChange={(e) => setName(e.target.value)}
                          />
                        </label>
                        <RecordMatches type="landlord" term={name} />
                        <label>
                          Landlord type
                          <select name="kind" required defaultValue="">
                            <option value="" disabled>
                              Select a type
                            </option>
                            {kinds.map((k) => (
                              <option key={k} value={k}>
                                {label(k)}
                              </option>
                            ))}
                          </select>
                        </label>
                      </>
                    )}
                  </fieldset>
                )}
                {shape.property !== "omit" && (
                  <fieldset>
                    <legend>Rental property</legend>
                    {shape.property === "existing" ? (
                      <ExistingRecord
                        type="property"
                        value={property}
                        onPick={setProperty}
                      />
                    ) : (
                      <>
                        <label>
                          Rental street address
                          <input
                            name="address"
                            required
                            maxLength={200}
                            value={address}
                            onChange={(e) => setAddress(e.target.value)}
                          />
                        </label>
                        <RecordMatches
                          type="property"
                          term={address}
                          state={state}
                        />
                        <label>
                          City
                          <input
                            name="city"
                            required
                            maxLength={100}
                            defaultValue={draft.city}
                          />
                        </label>
                        <div className="pair">
                          <label>
                            State
                            <select
                              name="state"
                              value={state}
                              onChange={(e) => setState(e.target.value)}
                              required
                            >
                              <option value="">Select state</option>
                              {states.map(([, code, title]) => (
                                <option key={code} value={code}>
                                  {title}
                                </option>
                              ))}
                            </select>
                          </label>
                          <label>
                            ZIP code
                            <input
                              name="zip"
                              defaultValue={draft.zip}
                              required
                              pattern="[0-9]{5}(-[0-9]{4})?"
                              maxLength={10}
                              placeholder="ZIP or ZIP+4"
                            />
                          </label>
                        </div>
                      </>
                    )}
                  </fieldset>
                )}
                {shape.landlord !== "omit" && shape.property !== "omit" && (
                  <label>
                    Role at this rental
                    <select name="role" required defaultValue="">
                      <option value="" disabled>
                        Select the documented role
                      </option>
                      {roles.map((r) => (
                        <option key={r} value={r}>
                          {label(r)}
                        </option>
                      ))}
                    </select>
                  </label>
                )}
                <label>
                  Public source URL (optional)
                  <input
                    name="source_url"
                    type="url"
                    maxLength={1800}
                    pattern="https://.+"
                    placeholder="https://"
                  />
                </label>
                <label>
                  Supporting details (optional)
                  <textarea
                    name="details"
                    rows={4}
                    maxLength={2000}
                    placeholder="What public information supports this record or relationship?"
                  />
                </label>
                <small>
                  Use the address of the rental itself. Exclude personal mailing
                  addresses, private contact details and tenant documents.
                </small>
                <button className="button dark" disabled={busy}>
                  {busy ? "Submitting…" : "Submit for review"}
                </button>
              </form>
            )}
          </div>
        </>
      )}
      {(error || session.error) && (
        <div className="error" ref={alert} tabIndex={-1} role="alert">
          {error || session.error}
          {expired && (
            <>
              {" "}
              <Link
                target="_blank"
                rel="noopener"
                href="/account?next=/account"
              >
                Sign in in a new tab
              </Link>
              , then retry this form.
            </>
          )}
        </div>
      )}
    </div>
  );
}
