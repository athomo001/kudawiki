-- Sellados solo del autor (SPEC §6, ADR-0016). Los que tienen contraseña dejan de guardar su DEK
-- envuelta con la MASTER_KEY: sin la contraseña nadie los abre. Los que no tienen (recibidos en
-- una baja y sin abrir) se quedan con ella y los abre la sesión de su autor.
PRAGMA secure_delete = ON;
DELETE FROM sealed_keys WHERE holder_type = 'master'
  AND page_id IN (SELECT page_id FROM sealed_keys WHERE holder_type = 'password');
DROP TABLE sealed_password_resets;

-- Cada autor tiene su propio árbol de sellados, aparte de las páginas y del de los demás: la ruta
-- es única por persona, y una ocupada no delata el sellado de otro.
DROP TRIGGER pages_slug_reserved_insert;
DROP TRIGGER pages_slug_reserved_update;
DROP TRIGGER sealed_slug_reserved_insert;
DROP INDEX sealed_pages_slug;
CREATE UNIQUE INDEX sealed_pages_slug ON sealed_pages(workspace_id, author_id, slug);
PRAGMA secure_delete = OFF;
