"use client";

import Link from "next/link";
import { useEffect, useState, type FormEvent } from "react";
import { api } from "@/lib/client";
import { useSession } from "./Session";

type Photo = { id: number; caption: string; status: string };
type Page = { items: Photo[] };

async function photoPage(path: string, signal?: AbortSignal) {
  const page = await api<Page>(path, undefined, signal);
  if (!Array.isArray(page?.items)) throw new Error("Invalid photo list");
  return page.items;
}

export function TenantPhotos({
  property,
  review,
}: {
  property: number;
  review?: number;
}) {
  const session = useSession();
  const [open, setOpen] = useState(false);
  const [gallery, setGallery] = useState<Photo[]>([]);
  const [mine, setMine] = useState<Photo[]>([]);
  const [more, setMore] = useState(false);
  const [moreMine, setMoreMine] = useState(false);
  const [refresh, setRefresh] = useState(0);
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const path = "/properties/" + property + "/tenant-photos";
  useEffect(() => {
    const controller = new AbortController();
    if (!review) {
      photoPage(path, controller.signal)
        .then((items) => {
          if (controller.signal.aborted) return;
          setGallery(items);
          setMore(items.length === 30);
        })
        .catch(() => {
          if (!controller.signal.aborted)
            setError("Tenant photos could not be loaded.");
        });
    }
    if (session.handle && !session.account?.verification_required) {
      photoPage(path + "?mine=1", controller.signal)
        .then((items) => {
          if (controller.signal.aborted) return;
          setMine(items);
          setMoreMine(items.length === 30);
        })
        .catch(() => {
          if (!controller.signal.aborted)
            setError("Your photos could not be loaded.");
        });
    } else {
      setMine([]);
      setMoreMine(false);
    }
    return () => controller.abort();
  }, [
    path,
    review,
    session.handle,
    session.account?.verification_required,
    refresh,
  ]);

  async function loadMore(own: boolean) {
    const previous = own ? mine : gallery;
    setBusy(true);
    setError("");
    try {
      const items = await photoPage(
        path +
          "?before=" +
          previous[previous.length - 1].id +
          (own ? "&mine=1" : ""),
      );
      if (own) {
        setMine([...previous, ...items]);
        setMoreMine(items.length === 30);
      } else {
        setGallery([...previous, ...items]);
        setMore(items.length === 30);
      }
    } catch {
      setError("More photos could not be loaded.");
    } finally {
      setBusy(false);
    }
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const data = new FormData(form);
    const file = data.get("photo");
    setError("");
    setNotice("");
    if (
      !(file instanceof File) ||
      !["image/jpeg", "image/png"].includes(file.type) ||
      !file.size ||
      file.size > 5 * 1024 * 1024
    ) {
      setError("Choose a JPG or PNG up to 5 MiB.");
      return;
    }
    setBusy(true);
    try {
      const intent = await api<{ id: number; upload_url: string }>(path, {
        content_type: file.type,
        bytes: file.size,
        caption: data.get("caption"),
        rights: data.has("rights"),
        ...(review ? { review_id: review } : {}),
      });
      if (!intent.upload_url.startsWith("/tenant-upload/"))
        throw Error("Photo storage is unavailable.");
      const result = await fetch(intent.upload_url, {
        method: "PUT",
        body: file,
        credentials: "omit",
        redirect: "error",
        referrerPolicy: "no-referrer",
        headers: { "content-type": file.type },
      });
      if (!result.ok)
        throw Error("The upload did not finish. Try again with a new upload.");
      await api("/tenant-photos/" + intent.id + "/complete", {});
      form.reset();
      setOpen(false);
      setNotice("Photo submitted for moderation.");
      setRefresh((n) => n + 1);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Unable to submit the photo.");
    } finally {
      setBusy(false);
    }
  }

  async function remove(id: number) {
    if (!window.confirm("Remove this photo from RentSay?")) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const response = await fetch("/api/tenant-photos/" + id, {
        method: "DELETE",
        headers: { "content-type": "application/json" },
        body: "{}",
      });
      if (!response.ok) throw Error();
      setNotice("Photo removed.");
      setRefresh((n) => n + 1);
    } catch {
      setError("Unable to remove the photo.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="profileSection" id="tenant-photos">
      <h2>Tenant photos</h2>
      {gallery.map((photo) => (
        <figure key={photo.id}>
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img
            src={"/api/tenant-photos/" + photo.id + "/image"}
            alt={photo.caption}
            loading="lazy"
            style={{ maxWidth: "100%", maxHeight: 360 }}
          />
          <figcaption>{photo.caption} · Tenant-submitted</figcaption>
        </figure>
      ))}
      {more && (
        <button type="button" disabled={busy} onClick={() => loadMore(false)}>
          More tenant photos
        </button>
      )}
      {session.loading ? null : !session.handle ||
        session.account?.verification_required ? (
        <Link
          href={
            "/account?next=" +
            encodeURIComponent("/properties/" + property + "#tenant-photos")
          }
        >
          {session.handle ? "Verify your account" : "Sign in"} to add a property
          photo
        </Link>
      ) : !open ? (
        <button
          type="button"
          className="button light"
          onClick={() => setOpen(true)}
        >
          Add a property photo
        </button>
      ) : (
        <form onSubmit={submit}>
          <p>
            Use a photo you took of this rental. Leave out people, paperwork,
            unit numbers and personal belongings that identify someone.
          </p>
          <p>
            <label>
              Property photo (JPG or PNG, up to 5 MiB){" "}
              <input
                type="file"
                name="photo"
                accept="image/jpeg,image/png"
                required
              />
            </label>
          </p>
          <p>
            <label>
              Caption <input name="caption" maxLength={240} required />
            </label>
          </p>
          <p>
            <label>
              <input type="checkbox" name="rights" required /> I took this
              photo, have permission to share it, and allow RentSay to display
              it with this rental after moderation.
            </label>
          </p>
          <button type="submit" className="button dark" disabled={busy}>
            {busy ? "Submitting…" : "Submit for moderation"}
          </button>{" "}
          <button type="button" disabled={busy} onClick={() => setOpen(false)}>
            Cancel
          </button>
        </form>
      )}
      {mine.length > 0 && (
        <div>
          <h3>Your photos</h3>
          <ul>
            {mine.map((photo) => (
              <li key={photo.id}>
                {photo.caption} ·{" "}
                {photo.status === "uploading"
                  ? "Upload incomplete"
                  : photo.status}{" "}
                <button
                  type="button"
                  disabled={busy}
                  aria-label={"Remove " + photo.caption}
                  onClick={() => remove(photo.id)}
                >
                  Remove
                </button>
              </li>
            ))}
          </ul>
          {moreMine && (
            <button
              type="button"
              disabled={busy}
              onClick={() => loadMore(true)}
            >
              More of your photos
            </button>
          )}
        </div>
      )}
      {notice && <p role="status">{notice}</p>}
      {error && <p role="alert">{error}</p>}
    </section>
  );
}
