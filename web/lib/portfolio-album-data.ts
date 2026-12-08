import { read } from "@/lib/server";
import { albumItems } from "./portfolio-album.mjs";
import type { PropertyAddress, PropertyPhoto } from "@/lib/models";

export type AlbumMode = "photos" | "mapped-properties";
export type AlbumScope = "all" | "current" | "historical";
export type AlbumPlace = Omit<PropertyAddress, "photos"> & {
  property_id: number;
  role: string;
  relationship_status: "current" | "historical";
};
export type AlbumPhoto = AlbumPlace & PropertyPhoto;
export type AlbumMap = AlbumPlace & {
  lat: number;
  lon: number;
  coordinate_precision?: string;
  coordinate_source_url?: string;
};
export type AlbumItem = AlbumPhoto | AlbumMap;
export type AlbumPage = {
  landlord_id: number;
  landlord_name: string;
  items: AlbumItem[];
  next_cursor: string | null;
};

export async function loadAlbum(
  id: string,
  mode: AlbumMode,
  scope: AlbumScope,
  limit: number,
) {
  const fetchPage = (view: AlbumMode) =>
    read<AlbumPage>(
      "/landlords/" +
        id +
        "/" +
        view +
        "?" +
        new URLSearchParams({ scope, limit: String(limit) }),
    );
  let response = await fetchPage(mode);
  let items: AlbumItem[] = albumItems(response.data?.items, mode);
  if (
    mode === "photos" &&
    response.data &&
    !items.length &&
    !response.data.next_cursor
  ) {
    mode = "mapped-properties";
    response = await fetchPage(mode);
    items = albumItems(response.data?.items, mode);
  }
  return {
    mode,
    data: response.data ? { ...response.data, items } : null,
    status: response.status,
  };
}
