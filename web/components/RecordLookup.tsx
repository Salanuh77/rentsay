"use client";
import Link from "next/link";
import { useEffect, useState } from "react";
import { api } from "@/lib/client";
import type { RecordChoice } from "@/lib/models";
type Result = {
  id: number;
  name?: string;
  address?: string;
  kind?: string;
  city?: string;
  state?: string;
  zip?: string;
};
export function RecordMatches({
  type,
  term,
  state = "",
  onPick,
}: {
  type: "landlord" | "property";
  term: string;
  state?: string;
  onPick?: (r: RecordChoice) => void;
}) {
  const [rows, setRows] = useState<Result[]>([]),
    [status, setStatus] = useState(""),
    [request, setRequest] = useState("");
  const path = type === "landlord" ? "/landlords" : "/properties";
  const key = [path, term.trim(), state].join("/");
  useEffect(() => {
    if (term.trim().length < 2) return;
    const abort = new AbortController();
    const timer = setTimeout(() => {
      setRows([]);
      setStatus("Searching records…");
      setRequest(key);
      api<{ items: Result[] }>(
        path +
          "?" +
          new URLSearchParams({
            q: Array.from(term.trim()).slice(0, 180).join(""),
            state,
            limit: "5",
          }),
        undefined,
        abort.signal,
      )
        .then((resp) => {
          if (!abort.signal.aborted) {
            setRows(resp.items || []);
            setStatus(
              resp.items?.length ? "" : "No matches in the current index.",
            );
          }
        })
        .catch(() => {
          if (!abort.signal.aborted)
            setStatus(
              "Lookup is temporarily unavailable. Try searching again.",
            );
        });
    }, 250);
    return () => {
      clearTimeout(timer);
      abort.abort();
    };
  }, [key, path, state, term]);
  if (term.trim().length < 2 || request !== key) return null;
  return (
    <div className="recordMatches">
      {status ? (
        <small role="status">{status}</small>
      ) : (
        <>
          <small>
            {onPick ? "Choose a matching record" : "Possible existing records"}
          </small>
          <ul>
            {rows.map((r) => {
              const title = r.name || r.address || "Directory record";
              const subtitle = [r.city, r.state, r.zip]
                .filter(Boolean)
                .join(", ");
              return (
                <li key={r.id}>
                  {onPick ? (
                    <button
                      type="button"
                      onClick={() => onPick({ id: r.id, title, subtitle })}
                    >
                      <strong>{title}</strong> <small>{subtitle}</small>
                    </button>
                  ) : (
                    <Link
                      href={path + "/" + r.id}
                      target="_blank"
                      rel="noopener"
                    >
                      <strong>{title}</strong>{" "}
                      <small>{subtitle} · Open record</small>
                    </Link>
                  )}
                </li>
              );
            })}
          </ul>
        </>
      )}
    </div>
  );
}
export function ExistingRecord({
  type,
  value,
  onPick,
}: {
  type: "landlord" | "property";
  value: RecordChoice | null;
  onPick: (r: RecordChoice | null) => void;
}) {
  const [query, setQuery] = useState("");
  return value ? (
    <div className="selectedRecord">
      <strong>{value.title}</strong>
      <small>{value.subtitle}</small>
      <button
        className="textBtn"
        type="button"
        onClick={() => {
          onPick(null);
          setQuery("");
        }}
      >
        Choose a different {type}
      </button>
    </div>
  ) : (
    <>
      <label>
        Find an existing {type}
        <input
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder={
            type === "landlord"
              ? "Search by name or address"
              : "Search by street, city or ZIP code"
          }
        />
      </label>
      <RecordMatches type={type} term={query} onPick={onPick} />
    </>
  );
}
