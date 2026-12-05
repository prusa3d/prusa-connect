-- The catalogue fields the first import left out: the maker's page, the
-- photos, the other colours, the RAL code, Shore A hardness, the smallest
-- nozzle and the certifications. A catalogue material now carries what a
-- custom material can.
--
-- photos is the catalogue's list as JSON, an array of {"url", "type"}.
-- photo_url is the first of them the module fetches and serves, '' for
-- none. secondary_colors and certifications are comma-separated, as on
-- custom_materials: neither a colour nor a label holds a comma.

ALTER TABLE materials ADD COLUMN url TEXT NOT NULL DEFAULT '';
ALTER TABLE materials ADD COLUMN photos TEXT NOT NULL DEFAULT '[]';
ALTER TABLE materials ADD COLUMN photo_url TEXT NOT NULL DEFAULT '';
ALTER TABLE materials ADD COLUMN secondary_colors TEXT NOT NULL DEFAULT '';
ALTER TABLE materials ADD COLUMN ral_code TEXT NOT NULL DEFAULT '';
ALTER TABLE materials ADD COLUMN hardness_shore_a DOUBLE PRECISION NULL;
ALTER TABLE materials ADD COLUMN min_nozzle_diameter DOUBLE PRECISION NULL;
ALTER TABLE materials ADD COLUMN certifications TEXT NOT NULL DEFAULT '';

ALTER TABLE materials_next ADD COLUMN url TEXT NOT NULL DEFAULT '';
ALTER TABLE materials_next ADD COLUMN photos TEXT NOT NULL DEFAULT '[]';
ALTER TABLE materials_next ADD COLUMN photo_url TEXT NOT NULL DEFAULT '';
ALTER TABLE materials_next ADD COLUMN secondary_colors TEXT NOT NULL DEFAULT '';
ALTER TABLE materials_next ADD COLUMN ral_code TEXT NOT NULL DEFAULT '';
ALTER TABLE materials_next ADD COLUMN hardness_shore_a DOUBLE PRECISION NULL;
ALTER TABLE materials_next ADD COLUMN min_nozzle_diameter DOUBLE PRECISION NULL;
ALTER TABLE materials_next ADD COLUMN certifications TEXT NOT NULL DEFAULT '';

-- The stored catalogue lacks these fields, so the next download imports the
-- archive again even when its hash is the one already loaded.
UPDATE catalogue_meta SET data_hash = '';
