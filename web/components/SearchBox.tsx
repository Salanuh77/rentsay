"use client";
import { useEffect, useId, useState } from "react";
import { Search, ArrowRight } from "lucide-react";
import { useRouter } from "next/navigation";
import { api } from "@/lib/client";
import type { SearchData } from "@/lib/models";
import { discoverUrl } from "@/lib/format.mjs";
export function SearchBox({
  initial = "",
  state = "",
  group = "",
  review = false,
  lat = "",
  lon = "",
  radius_km = "",
  cursor = "",
  placeholder = "Landlord, company or rental address",
}: {
  initial?: string;
  state?: string;
  group?: string;
  review?: boolean;
  lat?: string;
  lon?: string;
  radius_km?: string;
  cursor?: string;
  placeholder?: string;
}) {
  const [q, setQ] = useState(initial),
    [suggestions, setSuggestions] = useState<SearchData["items"]>([]),
    [focus, setFocus] = useState(false),
    [open, setOpen] = useState(false),
    [active, setActive] = useState(-1);
  const listId = useId();
  const expanded = open && focus && suggestions.length > 0;
  const router = useRouter();
  function target(id: number) {
    const back = discoverUrl({
      q,
      state,
      group,
      review,
      lat,
      lon,
      radius_km,
      cursor: q.trim() === initial.trim() ? cursor : "",
    });
    return (
      "/landlords/" +
      id +
      (review ? "/review" : "") +
      "?back=" +
      encodeURIComponent(back)
    );
  }
  useEffect(() => setQ(initial), [initial]);
  useEffect(() => {
    if (!focus || q.trim().length < 3) {
      setSuggestions([]);
      return;
    }
    const c = new AbortController();
    const t = setTimeout(() => {
      api<SearchData>(
        "/landlords?" +
          new URLSearchParams({
            q: q.trim(),
            state,
            ...(group ? { group } : {}),
            limit: "4",
            ...(lat ? { lat, lon, radius_km } : {}),
          }),
        undefined,
        c.signal,
      )
        .then((d) => {
          if (!c.signal.aborted) setSuggestions(d.items || []);
        })
        .catch(() => {
          if (!c.signal.aborted) setSuggestions([]);
        });
    }, 300);
    return () => {
      clearTimeout(t);
      c.abort();
    };
  }, [q, state, group, focus, lat, lon, radius_km]);
  return (
    <div
      className="searchWrap"
      onBlur={(e) => {
        if (!e.currentTarget.contains(e.relatedTarget)) {
          setFocus(false);
          setOpen(false);
          setActive(-1);
        }
      }}
    >
      <form
        action="/discover"
        className="mainSearch"
        onSubmit={(e) => {
          e.preventDefault();
          setFocus(false);
          if (expanded && active >= 0 && suggestions[active]) {
            router.push(target(suggestions[active].id));
            return;
          }
          router.push(
            discoverUrl({ q, state, group, review, lat, lon, radius_km }),
          );
        }}
      >
        <Search size={21} />
        <input
          role="combobox"
          aria-autocomplete="list"
          aria-expanded={expanded}
          aria-controls={listId}
          aria-activedescendant={
            expanded && active >= 0 ? listId + "-" + active : undefined
          }
          aria-label="Search by landlord, company or address"
          name="q"
          autoComplete="off"
          placeholder={placeholder}
          value={q}
          onFocus={() => {
            setFocus(true);
            setOpen(true);
          }}
          onKeyDown={(e) => {
            if (e.key === "Escape") {
              e.preventDefault();
              setOpen(false);
              setActive(-1);
              return;
            }
            if (
              (e.key === "ArrowDown" || e.key === "ArrowUp") &&
              suggestions.length
            ) {
              e.preventDefault();
              setOpen(true);
              const next =
                e.key === "ArrowDown"
                  ? (active + 1) % suggestions.length
                  : active < 1
                    ? suggestions.length - 1
                    : active - 1;
              setActive(next);
            }
          }}
          onChange={(e) => {
            setQ(e.target.value);
            setFocus(true);
            setOpen(true);
            setActive(-1);
            setSuggestions([]);
          }}
        />
        {state && <input type="hidden" name="state" value={state} />}{" "}
        {review && <input type="hidden" name="review" value="1" />}
        {group && <input type="hidden" name="group" value={group} />}
        {lat &&
          Object.entries({ lat, lon, radius_km }).map(([name, value]) => (
            <input key={name} type="hidden" name={name} value={value} />
          ))}
        <button type="submit">
          Search
          <ArrowRight size={16} />
        </button>
      </form>
      <ul
        hidden={!expanded}
        id={listId}
        role="listbox"
        className="suggestions"
        aria-label="Suggested profiles"
      >
        {suggestions.map((s, index) => (
          <li key={s.id} role="presentation">
            <a
              id={listId + "-" + index}
              role="option"
              aria-selected={index === active}
              tabIndex={-1}
              onMouseDown={(e) => e.preventDefault()}
              href={target(s.id)}
            >
              <strong>{s.name}</strong>
              <small>{[s.city, s.state].filter(Boolean).join(", ")}</small>
            </a>
          </li>
        ))}
      </ul>
    </div>
  );
}
