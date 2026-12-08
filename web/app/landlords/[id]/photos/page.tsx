import Link from "next/link";
import { notFound } from "next/navigation";
import { PortfolioAlbum } from "@/components/PortfolioAlbum";
import { ServiceState } from "@/components/ServiceState";
import { albumScope } from "@/lib/portfolio-album.mjs";
import {
  loadAlbum,
  type AlbumMode,
  type AlbumScope,
} from "@/lib/portfolio-album-data";
import styles from "@/components/portfolio-album.module.css";

export default async function Page({
  params,
  searchParams,
}: {
  params: Promise<{ id: string }>;
  searchParams: Promise<{ view?: string; scope?: string; photo?: string }>;
}) {
  const { id } = await params;
  if (!/^[1-9]\d*$/.test(id)) notFound();
  const query = await searchParams;
  const scope = albumScope(query.scope) as AlbumScope;
  const requested = query.view === "mapped" ? "mapped-properties" : "photos";
  const { data, mode, status } = await loadAlbum(id, requested, scope, 12);
  if (status === 404) notFound();
  if (!data)
    return (
      <div className="frame contentPage">
        <ServiceState
          pageHeading
          title="Portfolio imagery is temporarily unavailable"
          href={"/landlords/" + id}
          label="Return to landlord"
        />
      </div>
    );
  function href(view: AlbumMode, selected: AlbumScope) {
    const p = new URLSearchParams();
    if (view === "mapped-properties") p.set("view", "mapped");
    if (selected !== "all") p.set("scope", selected);
    return "/landlords/" + id + "/photos" + (p.size ? "?" + p : "");
  }
  return (
    <div className={"frame contentPage " + styles.album}>
      <Link className={styles.back} href={"/landlords/" + id}>
        ← {data.landlord_name}
      </Link>
      <h1>Portfolio photos</h1>
      <div className={styles.filters}>
        <nav aria-label="Imagery type">
          <Link
            prefetch={false}
            aria-current={mode === "photos" ? "page" : undefined}
            href={href("photos", scope)}
          >
            Property photos
          </Link>
          <Link
            prefetch={false}
            aria-current={mode === "mapped-properties" ? "page" : undefined}
            href={href("mapped-properties", scope)}
          >
            Mapped views
          </Link>
        </nav>
        <nav aria-label="Relationship period">
          {(["all", "current", "historical"] as const).map((s) => (
            <Link
              prefetch={false}
              key={s}
              href={href(requested, s)}
              aria-current={scope === s ? "page" : undefined}
            >
              {s === "all"
                ? "All relationships"
                : s === "current"
                  ? "Current"
                  : "Historical"}
            </Link>
          ))}
        </nav>
      </div>
      {requested === "photos" &&
        mode === "mapped-properties" &&
        data.items.length > 0 && (
          <p className={styles.notice}>
            No exact property photos are available for these relationships.
            Showing mapped locations.
          </p>
        )}
      <PortfolioAlbum
        key={id + mode + scope + (query.photo || "")}
        first={data}
        mode={mode}
        scope={scope}
        initialPhoto={Number(query.photo)}
        checkedPhotos={requested === "photos"}
        embedKey={process.env.MAPS_EMBED_BROWSER_KEY}
      />
    </div>
  );
}
