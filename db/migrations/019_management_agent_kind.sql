-- The USDA active-projects workbook identifies a management agent without always providing its legal entity type.
ALTER TABLE landlords DROP CONSTRAINT landlords_kind_check;
ALTER TABLE landlords ADD CONSTRAINT landlords_kind_check CHECK (kind IN
 ('individual','corporation','LLC','housing authority','management organization','management agent','recorded owner','leasing agent'));

-- House numbers, ranges, directional prefixes and unit designators remain significant.
CREATE FUNCTION atlas_site_street(v text) RETURNS text LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE AS $$
 SELECT regexp_replace(regexp_replace(regexp_replace(regexp_replace(regexp_replace(
        regexp_replace(regexp_replace(regexp_replace(lower(btrim(v)), '[[:space:]]+', ' ', 'g'),
        ' street$',' st'),' avenue$',' ave'),' road$',' rd'),' drive$',' dr'),' place$',' pl'),' lane$',' ln'),' terrace$',' ter')
$$;
