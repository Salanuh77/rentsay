export type Summary = {
  id: number;
  name: string;
  kind: string;
  rating: number | null;
  review_count: number;
  property_count: number;
  city: string | null;
  state: string | null;
  location_status?: "current" | "historical" | "upcoming" | "submitted" | null;
};
export type Stats = {
  landlords: number;
  properties: number;
  states: number;
  reviews: number;
};
export type Coverage = {
  state: string;
  datasets: number;
  upstream_records: number;
  indexed_records: number;
  refreshed: string | null;
};
export type Property = {
  reviewable?: boolean;
  id: number;
  address: string;
  city: string;
  state: string;
  zip: string;
  lat: number | null;
  lon: number | null;
  role: string;
  verification: string;
  confidence: number;
  source_url: string;
  source_title: string;
  observed_at: string;
  withdrawn_at: string | null;
  effective_from: string | null;
  effective_to: string | null;
};
export type Review = {
  id: number;
  handle: string;
  rating: number;
  body: string;
  would_rent_again: boolean;
  created_at: string;
  scores: Record<string, number>;
  property_id?: number | null;
  property_scores?: Record<string, number>;
  verified: boolean;
  response: string | null;
};
export type Profile = Omit<Summary, "property_count" | "city" | "state"> & {
  community_submitted?: boolean;
  reviewable?: boolean;
  properties: Property[];
  reviews: Review[];
  violations: { description: string; issued: string; source_url?: string }[];
  listings: { url: string; expires: string }[];
  next_property_cursor?: string;
  next_review_cursor?: string;
};
export type SearchData = { items: Summary[]; next_cursor?: string };
export type PropertyAddress = Pick<
  Property,
  "id" | "address" | "city" | "state" | "zip"
>;
export type RecordChoice = { id: number; title: string; subtitle: string };
export type PropertyProfile = PropertyAddress & {
  next_relationship_cursor?: string | null;
  community_submitted?: boolean;
  relationships: {
    reviewable?: boolean;
    landlord_id: number;
    name: string;
    role: string;
    verification: string;
    source_title?: string;
    source_url?: string;
    effective_from?: string | null;
    effective_to?: string | null;
    withdrawn_at?: string | null;
  }[];
  scores: { category: string; average: number; count: number }[];
};
