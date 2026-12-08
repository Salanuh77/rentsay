"use client";
import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { ArrowLeft, Star, LockKeyhole } from "lucide-react";
import { api, ApiError } from "@/lib/client";
import { canRateRelationship, label } from "@/lib/format.mjs";
import { propertyCategoryLabel } from "@/lib/submissions.mjs";
import type { Profile, PropertyAddress } from "@/lib/models";
import { useSession, type SessionAccount } from "./Session";
import { VerificationGate } from "./VerificationGate";
import { TenantPhotos } from "./TenantPhotos";
import { EvidenceUpload } from "./EvidenceUpload";
export function ReviewForm({
  initial,
  categories,
  propertyCategories,
  initialProperty,
}: {
  initial: Profile;
  categories: string[];
  propertyCategories: string[];
  initialProperty: PropertyAddress | null;
}) {
  const session = useSession(),
    [rating, setRating] = useState(0),
    [busy, setBusy] = useState(false),
    [expired, setExpired] = useState(false),
    [error, setError] = useState(""),
    [sent, setSent] = useState<number | null>(null),
    [start, setStart] = useState(""),
    [propertyId, setPropertyId] = useState(
      initialProperty ? String(initialProperty.id) : "",
    ),
    [profile, setProfile] = useState(initial);
  const alert = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (error) alert.current?.focus();
  }, [error]);
  const path = "/landlords/" + profile.id;
  const reviewPath =
    path +
    "/review" +
    (initialProperty ? "?property=" + initialProperty.id : "");
  const choices = new Map<number, PropertyAddress>(
    profile.properties.filter(canRateRelationship).map((p) => [p.id, p]),
  );
  if (initialProperty) choices.set(initialProperty.id, initialProperty);
  const month = new Date().toISOString().slice(0, 7);
  async function more() {
    setBusy(true);
    try {
      const d = await api<Profile>(
        "/landlords/" +
          profile.id +
          "?property_cursor=" +
          encodeURIComponent(profile.next_property_cursor!),
      );
      setProfile({
        ...profile,
        properties: [...profile.properties, ...d.properties],
        next_property_cursor: d.next_property_cursor,
      });
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  }
  async function submit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setError("");
    if (!rating) {
      setError("Select an overall rating.");
      return;
    }
    const f = new FormData(e.currentTarget);
    const scores: Record<string, number> = {};
    for (const c of categories) if (f.get(c)) scores[c] = Number(f.get(c));
    const propertyScores: Record<string, number> = {};
    if (propertyId)
      for (const c of propertyCategories)
        if (f.get("property_" + c))
          propertyScores[c] = Number(f.get("property_" + c));
    setBusy(true);
    try {
      if (expired) {
        const current = await api<SessionAccount>("/auth/me");
        setExpired(false);
        if (current.handle !== session.handle) {
          session.setAccount(current);
          setError(
            "The signed-in alias changed. Confirm the public alias before submitting your review.",
          );
          return;
        }
      }
      const r = await api<{ id: number }>(path + "/reviews", {
        rating,
        body: f.get("body"),
        property_id: Number(f.get("property_id")) || undefined,
        start_month: f.get("start_month"),
        end_month: f.get("end_month"),
        would_rent_again: f.get("again") === "yes",
        scores,
        ...(propertyId && Object.keys(propertyScores).length
          ? { property_scores: propertyScores }
          : {}),
      });
      setSent(r.id);
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) setExpired(true);
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="narrow contentPage">
      <Link href={path} className="back">
        <ArrowLeft size={14} />
        Back to profile
      </Link>
      <span className="eyebrow">
        <i className="stroke" />
        Tenant experience
      </span>
      <h1>Write a review</h1>
      <p className="lead">{profile.name}</p>
      {sent ? (
        <div className="formPanel">
          <h2>Review submitted</h2>
          <p role="status">
            Your review is pending moderation. Once approved it will appear
            under your public alias.
          </p>
          <EvidenceUpload review={sent} />
            {propertyId && <TenantPhotos property={Number(propertyId)} review={sent} />}
          <Link className="arrowLink" href={path}>
            Return to profile
          </Link>
        </div>
      ) : session.loading ? (
        <p>Checking session…</p>
      ) : !session.handle ? (
        <div className="formPanel">
          <h3>Sign in to review</h3>
          <p>Your alias appears alongside your published review.</p>
          <Link
            className="button dark"
            href={"/account?next=" + encodeURIComponent(reviewPath)}
          >
            Sign in or create an account
          </Link>
        </div>
      ) : session.account?.verification_required ? (
        <VerificationGate next={reviewPath} />
      ) : (
        <form className="formPanel" onSubmit={submit}>
          <p>
            Posting publicly as <strong>{session.handle}</strong>.
          </p>
          <fieldset>
            <legend>Overall rating</legend>
            <div className="starsInput">
              {[1, 2, 3, 4, 5].map((n) => (
                <label key={n}>
                  <input
                    type="radio"
                    required
                    name="rating"
                    value={n}
                    checked={rating === n}
                    onChange={() => setRating(n)}
                    aria-label={n + " out of 5"}
                  />
                  <Star
                    fill={rating >= n ? "currentColor" : "none"}
                    size={30}
                  />
                </label>
              ))}
            </div>
          </fieldset>
          <label>
            Rental property (optional)
            <select
              name="property_id"
              value={propertyId}
              onChange={(e) => setPropertyId(e.target.value)}
            >
              <option value="">Review the landlord directly</option>
              {Array.from(choices.values()).map((p) => (
                <option key={p.id} value={p.id}>
                  {p.address}, {p.city}, {p.state}
                </option>
              ))}
            </select>
          </label>
          {profile.next_property_cursor && (
            <button
              type="button"
              className="textBtn"
              disabled={busy}
              onClick={more}
            >
              Load more properties
            </button>
          )}
          {propertyId && <p className="smallNote">The rental address and any amenity scores you share will appear with your published review.</p>}
          <fieldset>
            <legend>
              <LockKeyhole size={14} /> Private tenancy period
            </legend>
            <div className="pair">
              <label>
                Start month
                <input
                  type="month"
                  required
                  name="start_month"
                  max={month}
                  value={start}
                  onChange={(e) => setStart(e.target.value)}
                />
              </label>
              <label>
                End or latest month
                <input
                  type="month"
                  required
                  name="end_month"
                  min={start || undefined}
                  max={month}
                />
              </label>
            </div>
          </fieldset>
          <label>
            Your experience
            <textarea
              required
              name="body"
              rows={5}
              minLength={30}
              maxLength={3000}
              placeholder="What should another tenant know before signing a lease?"
            />
          </label>
          <small>
            30–3,000 characters. Leave out addresses of private residences,
            contact details and identifying documents.
          </small>
          <label>
            Would you rent from them again?
            <select name="again" defaultValue="" required>
              <option value="" disabled>
                Select an answer
              </option>
              <option value="yes">Yes</option>
              <option value="no">No</option>
            </select>
          </label>
          <details className="categoryDetails">
            <summary>Category ratings (optional)</summary>
            <div className="categoryGrid">
              {categories.map((c) => (
                <label key={c}>
                  {label(c)}
                  <select name={c}>
                    <option value="">Skip category</option>
                    {[1, 2, 3, 4, 5].map((n) => (
                      <option key={n} value={n}>
                        {n} / 5
                      </option>
                    ))}
                  </select>
                </label>
              ))}
            </div>
          </details>
          {propertyId &&
            (propertyCategories.length ? (
              <details key={propertyId} className="categoryDetails">
                <summary>Property ratings (optional)</summary>
                <p className="smallNote">
                  Rate the rental itself from 1 (very poor) to 5 (excellent).
                  Score the amenities you used. Skip anything you did not use.
                  Published ratings count toward this building’s averages.
                </p>
                <div className="categoryGrid">
                  {propertyCategories.map((c) => (
                    <label key={c}>
                      {propertyCategoryLabel(c)}
                      <select name={"property_" + c}>
                        <option value="">Skip category</option>
                        {[1, 2, 3, 4, 5].map((n) => (
                          <option key={n} value={n}>
                            {n} / 5
                          </option>
                        ))}
                      </select>
                    </label>
                  ))}
                </div>
              </details>
            ) : (
              <p className="smallNote">
                Property rating categories are temporarily unavailable.
              </p>
            ))}
          <button className="button dark" disabled={busy}>
            {busy ? "Please wait…" : "Submit for moderation"}
          </button>
        </form>
      )}
      {(error || session.error) && (
        <div ref={alert} tabIndex={-1} role="alert" className="error">
          {error || session.error}
          {expired && (
            <>
              {" "}
              Your draft stays in this tab.{" "}
              <Link
                href="/account?next=/account"
                target="_blank"
                rel="noopener"
              >
                Sign in in a new tab
              </Link>
              , then submit again.
            </>
          )}
        </div>
      )}
    </div>
  );
}
