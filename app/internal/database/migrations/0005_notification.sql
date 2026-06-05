-- Notifications (§7.5, O-15/O-16) : agents Shoutrrr par utilisateur + ledger
-- anti-doublon de l'évaluateur de maturité. Ajout de tables uniquement (non
-- destructif) : ne touche pas aux bases existantes.

-- notification_agent : un canal Shoutrrr configuré par un utilisateur du foyer.
-- url est un SECRET (cf. clé VLM) : stockée ici mais JAMAIS renvoyée au client
-- (seul configured = url != "" l'indique). triggers = liste de paliers
-- MaturityStatus surveillés, sérialisée en CSV d'entiers (ex. "2,3" = apogée
-- proche + a boire maintenant) ; vide = aucun palier (agent muet).
CREATE TABLE notification_agent (
  id         TEXT PRIMARY KEY,
  user_id    TEXT NOT NULL,
  name       TEXT NOT NULL,
  kind       TEXT NOT NULL,
  url        TEXT NOT NULL,
  enabled    INTEGER NOT NULL DEFAULT 1,
  triggers   TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL
);
CREATE INDEX idx_notification_agent_user ON notification_agent(user_id);

-- notified : ledger anti-doublon de l'evaluateur periodique. Une ligne par
-- (user, bouteille, palier) deja notifie : empeche de re-alerter pour le meme
-- triplet (idempotence → pas de spam quotidien).
CREATE TABLE notified (
  user_id     TEXT NOT NULL,
  bottle_id   TEXT NOT NULL,
  status      INTEGER NOT NULL,
  notified_at INTEGER NOT NULL,
  PRIMARY KEY (user_id, bottle_id, status)
);
