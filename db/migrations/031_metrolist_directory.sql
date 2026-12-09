-- A City application can outlive its optional local directory link.
ALTER TABLE metrolist_opportunities
    DROP CONSTRAINT metrolist_opportunities_property_id_fkey,
    ALTER COLUMN property_id DROP NOT NULL,
    ADD CONSTRAINT metrolist_opportunities_property_id_fkey
        FOREIGN KEY (property_id) REFERENCES properties(id) ON DELETE SET NULL,
    ADD COLUMN display_address text,
    ADD COLUMN display_city text,
    ADD COLUMN income_restricted boolean NOT NULL DEFAULT true;

-- Keep the existing view's leading columns for deployed API readers. Recheck
-- identity here so address changes and new duplicate properties detach promptly.
CREATE OR REPLACE VIEW current_metrolist_opportunities AS
SELECT m.id,p.id AS property_id,m.kind,m.url,m.listed_on,m.deadline,m.checked_at,m.units,
       coalesce(m.display_address,p.address,m.street) address,
       coalesce(m.display_city,p.city,m.city) city,'MA'::text state,
       coalesce((
         SELECT jsonb_agg(to_jsonb(person) ORDER BY person.name,person.id,person.role)
         FROM (
           SELECT DISTINCT l.id,l.name,x.role
           FROM relationships x JOIN sources s ON s.id=x.source_id AND s.enabled
           JOIN directory_landlords l ON l.id=x.landlord_id
           WHERE x.property_id=p.id AND x.verification IN ('verified','documented')
             AND x.role IN ('manager','owner','recorded owner','landlord','housing authority')
             AND x.withdrawn_at IS NULL
             AND (x.effective_from IS NULL OR x.effective_from<=current_date)
             AND (x.effective_to IS NULL OR x.effective_to>=current_date)
         ) person
       ),'[]'::jsonb) landlords,m.income_restricted
FROM metrolist_opportunities m
LEFT JOIN properties p ON p.id=m.property_id
    AND p.state='MA' AND upper(btrim(p.city))=m.city AND metrolist_street(p.address)=m.street
    AND NOT EXISTS (SELECT FROM properties other WHERE other.state='MA'
          AND upper(btrim(other.city))=m.city AND metrolist_street(other.address)=m.street
          AND other.id<>m.property_id)
WHERE m.checked_at > now()-interval '30 hours' AND m.checked_at<=now()
    AND m.listed_on <= (now() AT TIME ZONE 'America/New_York')::date
    AND (m.deadline IS NULL OR m.deadline >= (now() AT TIME ZONE 'America/New_York')::date);

-- Schedule the first complete publication even if a matches-only run just finished.
UPDATE metrolist_refresh SET next_due='-infinity';
