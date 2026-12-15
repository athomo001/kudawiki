-- Botón de patrocinio: la identidad de esta instalación, que firma el autor para quitar el botón,
-- y los intentos fallidos de desbloqueo. Tabla propia de una sola fila: "Borrar todo" no la toca,
-- así un desbloqueo no se pierde; una instalación nueva nace con otra identidad (64 hexadecimales).
CREATE TABLE sponsor (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    instance_id TEXT NOT NULL,
    unlocked_at DATETIME,
    failed_attempts INTEGER NOT NULL DEFAULT 0,
    locked_until DATETIME
);
INSERT INTO sponsor (id, instance_id) VALUES (1, lower(hex(randomblob(32))));
