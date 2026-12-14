-- Condiciones de uso (SPEC §8.8, revisión KC-04): qué versión aceptó cada persona y cuándo. La
-- versión es un hash del texto: si el superadmin lo cambia, se vuelve a pedir. El evento queda
-- además en la auditoría, con la IP.
ALTER TABLE users ADD COLUMN terms_rev TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN terms_accepted_at TIMESTAMP;
