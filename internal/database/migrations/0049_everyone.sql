-- Área para toda la empresa (§3.6, decisión del dueño del 2026-12-14): toda cuenta activa es
-- lectora. Se guarda como membresía de verdad, no como excepción de la frontera de área: así la
-- contención (MembershipBySlug) no cambia y quien tiene un rol mayor lo conserva.
ALTER TABLE workspaces ADD COLUMN everyone INTEGER NOT NULL DEFAULT 0;

-- Cada cuenta nueva entra como lectora, se cree por donde se cree (init, invitación, alta del
-- superadmin o el directorio): un solo lugar en vez de uno por cada INSERT INTO users.
CREATE TRIGGER users_join_everyone AFTER INSERT ON users BEGIN
    INSERT OR IGNORE INTO workspace_members (workspace_id, user_id, role, manual_role)
    SELECT id, NEW.id, 'viewer', 'viewer' FROM workspaces WHERE everyone = 1 AND kind = 'area';
END;
