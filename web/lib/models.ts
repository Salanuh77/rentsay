export type Summary = {
  id: number;
  name: string;
  kind: string;
  rating: number | null;
  review_count: number;
  property_count: number;
  photo_property?:
    (PropertyAddress & { role: string; relationship_status: string }) | null;
  album_url?: string | null;
  representative_property?: (PropertyAddress & { role: string; relationship_status: string }) | null;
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
export type PropertyPhoto = {
  id: number;
  url: string;
  source_url: string;
  address_evidence_url?: string;
  license: string;
  license_url: string;
  attribution: string;
  caption: string;
};
export type Property = {
  coordinate_precision?: string | null;
  coordinate_source_url?: string | null;
  photos?: PropertyPhoto[];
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
  property?: PropertyAddress | null;
  property_scores?: Record<string, number>;
  verified: boolean;
  response: string | null;
};
export type RentalListing = { id: number; url: string; expires?: string | null; address?: string; source_title?: string; source_url?: string; source_terms_url?: string; unit_label?: string | null; bedrooms?: number | null; bathrooms?: number | null; monthly_usd_cents?: number | null };
export type Profile = Omit<Summary, "property_count" | "city" | "state"> & {
  community_submitted?: boolean;
  reviewable?: boolean;
  properties: Property[];
  reviews: Review[];
  violations: { description: string; issued: string; source_url?: string }[];
  listings: RentalListing[];
  rental_reports?: RentalAddressReport[];
  next_property_cursor?: string;
  next_review_cursor?: string;
};
export type SearchData = { items: Summary[]; next_cursor?: string };
export type PropertyAddress = Pick<
  Property,
  "id" | "address" | "city" | "state" | "zip" | "photos"
> & Partial<Pick<Property, "lat" | "lon">>;
export type RecordChoice = { id: number; title: string; subtitle: string };
export type BuildingReview = Pick<
  Review,
  | "id"
  | "handle"
  | "rating"
  | "body"
  | "created_at"
  | "would_rent_again"
  | "response"
> & {
  landlord_id: number;
  landlord_name: string;
};
export type MetrolistOpportunity = {
  id: string;
  kind: "first" | "lottery" | "waitlist";
  url: string;
  source_title?: string;
  income_restricted?: boolean | null;
  listed_on: string | null;
  deadline: string | null;
  checked_at: string;
  units: {
    bedrooms: number | null;
    monthly_usd_cents: number | null;
    ami_percent: number | null;
  }[];
};
export type RentalOpportunity = Omit<MetrolistOpportunity, "kind" | "units"> & {
  kind: MetrolistOpportunity["kind"] | "advertised";
  units: (MetrolistOpportunity["units"][number] & {
    unit_label?: string | null;
    bathrooms?: number | null;
  })[];
  expires?: string | null;
  source_terms_url?: string | null;
  source_title: string;
  address: string;
  city: string;
  state: string;
  property_id: number | null;
  landlords: { id: number; name: string; role: string }[];
};
export type RuralProject = {
  project_id: string;
  project_name: string;
  report_date: string;
  total_units: number;
  vacant_units: number | null;
  unit_mix: { bedrooms: number; units: number }[];
  source_url: string;
};
export type RentalReports = {
  metrolist_opportunities?: MetrolistOpportunity[];
  ny_opportunities?: MetrolistOpportunity[];
  usda_projects?: RuralProject[];
};
export type RentalAddressReport = Pick<PropertyAddress, "id" | "address" | "city" | "state"> & RentalReports;
export type PropertyProfile = PropertyAddress & RentalReports & {
  listings?: RentalListing[];
  assessment?: {fiscal_year: number; parcel: string; year_built: number | null; building_sqft: number | null; units: number | null} | null;
  amenity_facts?: {category: string; detail: string; source_title: string; source_url: string; observed_at: string; date_kind?: "checked" | "publisher_updated" | null}[];
  tenant_reviews?: BuildingReview[];
  coordinate_precision?: string | null;
  coordinate_source_url?: string | null;
  lat?: number | null;
  lon?: number | null;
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
