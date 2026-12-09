package api

const nyOpportunitiesSQL = `COALESCE((SELECT jsonb_agg(jsonb_build_object(
 'id',o.id,'kind',o.kind,'url',o.url,'listed_on',o.listed_on,'deadline',o.deadline,
 'checked_at',o.checked_at,'units',o.units,'income_restricted',o.income_restricted,
 'source_title',o.source_title) ORDER BY o.deadline, o.id)
 FROM current_ny_rental_opportunities o WHERE o.property_id=p.id),'[]'::jsonb)`
