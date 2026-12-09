"use client";
import { useEffect, useId, useRef, useState } from "react";
import { Search } from "lucide-react";
import { useRouter } from "next/navigation";
import { api } from "@/lib/client";
import type { PropertyAddress, SearchData } from "@/lib/models";
import { discoverUrl } from "@/lib/format.mjs";
import { propertySearchUrl } from "@/lib/submissions.mjs";
type Suggestion = {
  id: number;
  name: string;
  city?: string | null;
  state?: string | null;
};
export function SearchBox({
  initial = "",
  state = "",
  group = "",
  review = false,
  lat = "",
  lon = "",
  radius_km = "",
  search = "",
  area = "",
  has_photo = "",
  cursor = "",
  placeholder = "Landlord, company or rental address",
  property = false,
}: {
  initial?: string;
  state?: string;
  group?: string;
  review?: boolean;
  lat?: string;
  lon?: string;
  radius_km?: string;
  search?: string;
  area?: string;
  has_photo?: string;
  cursor?: string;
  placeholder?: string;
  property?: boolean;
}) {
  const [q, setQ] = useState(initial),
    [suggestions, setSuggestions] = useState<Suggestion[]>([]),
    [focus, setFocus] = useState(false),
    [open, setOpen] = useState(false),
    [active, setActive] = useState(-1);
  const listId = useId();
  const inputRef = useRef<HTMLInputElement>(null);
  const expanded = open && focus && suggestions.length > 0;
  const router = useRouter();
  function target(id: number) {
    if (property) return "/properties/" + id;
    const back = discoverUrl({
      q,
      state,
      group,
      review,
      lat,
      lon,
      radius_km,
      search,
      area,
      has_photo,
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
  useEffect(() => {
    // The server-rendered field can already contain a renter's input at hydration.
    const input = inputRef.current;
    if (!input) return;
    setQ(input.value);
    if (document.activeElement === input) {
      setFocus(true);
      setOpen(true);
    }
  }, []);
  useEffect(() => {
    if (!focus || q.trim().length < (property ? 2 : 3)) {
      setSuggestions([]);
      return;
    }
    const c = new AbortController();
    const t = setTimeout(() => {
      const params = new URLSearchParams({
        q: q.trim(),
        state,
        ...(!property && group ? { group } : {}),
        limit: "4",
        ...(!property && has_photo === "1" ? { has_photo } : {}),
        ...(!property && lat ? { lat, lon, radius_km } : {}),
      });
      const results = property
        ? api<{ items: PropertyAddress[] }>(
            "/properties?" + params,
            undefined,
            c.signal,
          ).then((d) =>
            d.items.map((p) => ({
              id: p.id,
              name: p.address,
              city: p.city,
              state: p.state,
            })),
          )
        : api<SearchData>("/landlords?" + params, undefined, c.signal).then(
            (d) => d.items,
          );
      results
        .then((items) => {
          if (!c.signal.aborted) setSuggestions(items);
        })
        .catch(() => {
          if (!c.signal.aborted) setSuggestions([]);
        });
    }, 300);
    return () => {
      clearTimeout(t);
      c.abort();
    };
  }, [q, state, group, focus, lat, lon, radius_km, property, has_photo]);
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
        action={property ? "/properties" : "/discover"}
        className="mainSearch"
        onSubmit={(e) => {
          e.preventDefault();
          setFocus(false);
          if (expanded && active >= 0 && suggestions[active]) {
            router.push(target(suggestions[active].id));
            return;
          }
          router.push(
            property
              ? propertySearchUrl({ q, state })
              : discoverUrl({
                  q,
                  state,
                  group,
                  review,
                  lat,
                  lon,
                  radius_km,
                  search,
                  area,
                  has_photo,
                }),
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
          aria-label={
            property
              ? "Search by street address, city or ZIP code"
              : "Search by landlord, company or address"
          }
          name="q"
          maxLength={180}
          minLength={property ? 2 : undefined}
          autoComplete="off"
          placeholder={placeholder}
          ref={inputRef}
          defaultValue={initial}
          onFocus={(event) => {
            setQ(event.currentTarget.value);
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
        {!property && group && (
          <input type="hidden" name="group" value={group} />
        )}
        {!property && has_photo === "1" && (
          <input type="hidden" name="has_photo" value="1" />
        )}
        {!property && search === "landlord" && (
          <input type="hidden" name="search" value="landlord" />
        )}
        {!property &&
          lat &&
          Object.entries({
            lat,
            lon,
            radius_km,
            ...(area ? { area } : {}),
          }).map(([name, value]) => (
            <input key={name} type="hidden" name={name} value={value} />
          ))}
        <button type="submit">Search</button>
      </form>
      <ul
        hidden={!expanded}
        id={listId}
        role="listbox"
        className="suggestions"
        aria-label={
          property ? "Suggested rental properties" : "Suggested profiles"
        }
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
