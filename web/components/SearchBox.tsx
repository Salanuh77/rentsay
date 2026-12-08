"use client";
import { useEffect, useState } from "react";
import { Search, ArrowRight } from "lucide-react";
import { useRouter } from "next/navigation";
import { api } from "@/lib/client";
import type { SearchData } from "@/lib/models";
import { discoverUrl } from "@/lib/format.mjs";
export function SearchBox({
  initial = "",
  state = "",
  review = false,
  placeholder = "Landlord, company or rental address",
}: {
  initial?: string;
  state?: string;
  review?: boolean;
  placeholder?: string;
}) {
  const [q, setQ] = useState(initial),
    [suggestions, setSuggestions] = useState<SearchData["items"]>([]),
    [focus, setFocus] = useState(false);
  const router = useRouter();
  useEffect(() => {
    if (!focus || q.trim().length < 3) {
      setSuggestions([]);
      return;
    }
    const c = new AbortController();
    const t = setTimeout(() => {
      api<SearchData>(
        "/landlords?" + new URLSearchParams({ q: q.trim(), state, limit: "4" }),
        undefined,
        c.signal,
      )
        .then((d) => setSuggestions(d.items || []))
        .catch(() => setSuggestions([]));
    }, 300);
    return () => {
      clearTimeout(t);
      c.abort();
    };
  }, [q, state, focus]);
  return (
    <div
      className="searchWrap"
      onBlur={(e) => {
        if (!e.currentTarget.contains(e.relatedTarget)) setFocus(false);
      }}
      onKeyDown={(e) => {
        if (e.key === "Escape") setFocus(false);
      }}
    >
      <form
        action="/discover"
        className="mainSearch"
        onSubmit={(e) => {
          e.preventDefault();
          setFocus(false);
          router.push(discoverUrl({ q, state, review }));
        }}
      >
        <Search size={21} />
        <input
          aria-label="Search by landlord, company or address"
          name="q"
          autoComplete="off"
          placeholder={placeholder}
          value={q}
          onFocus={() => setFocus(true)}
          onChange={(e) => {
            setQ(e.target.value);
            setFocus(true);
          }}
        />
        {state && <input type="hidden" name="state" value={state} />}{" "}
        {review && <input type="hidden" name="review" value="1" />}
        <button type="submit">
          Search
          <ArrowRight size={16} />
        </button>
      </form>
      {focus && suggestions.length > 0 && (
        <ul className="suggestions" aria-label="Suggested profiles">
          {suggestions.map((s) => (
            <li key={s.id}>
              <a href={"/landlords/" + s.id + (review ? "/review" : "")}>
                <strong>{s.name}</strong>
                <small>{[s.city, s.state].filter(Boolean).join(", ")}</small>
              </a>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
