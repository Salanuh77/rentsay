-- Deliberately synthetic records exclusively for the isolated acceptance schema.
INSERT INTO sources (id,state,feed,title,url,license_url,upstream_count,enabled,publisher_modified,checked,priority,last_success,imported)
VALUES ('test-md','MD','fixture','Test Maryland Register','https://example.org/fixture/md','https://example.org/fixture/md',20,true,now(),current_date,1,now(),1),
       ('test-or','OR','fixture','Test Oregon Register','https://example.org/fixture/or','https://example.org/fixture/or',3,true,now(),current_date,1,now(),1);

INSERT INTO landlords(identity_key,name,kind) VALUES ('fixture:md','Cedar Homes','management organization'),('fixture:or','Cedar Homes','management organization');
INSERT INTO properties(identity_key,address,city,state,zip,point) VALUES
 ('fixture:md','110 Juniper Lane','Baltimore','MD','21201',ST_SetSRID(ST_MakePoint(-76.616,39.293),4326)::geography),
 ('fixture:or','220 Larch Street','Portland','OR','97201',ST_SetSRID(ST_MakePoint(-122.676,45.524),4326)::geography);
INSERT INTO relationships(landlord_id,property_id,source_id,external_id,role,verification,confidence,effective_from)
SELECT l.id,p.id,'test-' || lower(p.state),'unit-' || p.state,'manager','documented',0.95,'2019-01-01'
FROM landlords l JOIN properties p ON p.identity_key=l.identity_key;
