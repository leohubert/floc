import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ConnectError } from "@connectrpc/connect";
import { Bell, BellPlus, Check, Pencil, Send, Trash2, X } from "lucide-react";

import type { Agent } from "@gen/floc/notification/v1/notification_pb";
import { MaturityStatus } from "@gen/floc/std/v1/std_pb";
import { notificationClient } from "@/lib/connect";
import { useCurrentUser } from "@/lib/auth";
import { StatusDot } from "@/components/bits";
import { Labeled, PageHeader } from "@/components/layout";
import { Button, Card, Centered, EmptyState, Field, Select, Sheet, Spinner, Toggle } from "@/components/ui";
import { BUCKET_ORDER, statusMeta } from "@/lib/maturity";

// Nettoie le préfixe « [code] » des erreurs Connect pour un affichage lisible.
const cleanError = (e: unknown) => ConnectError.from(e).message.replace(/^\[[^\]]+\]\s*/, "");

// Libellés des canaux Shoutrrr proposés (la valeur = hint `kind` côté backend).
const KINDS: { value: string; label: string }[] = [
  { value: "discord", label: "Discord" },
  { value: "telegram", label: "Telegram" },
  { value: "ntfy", label: "ntfy" },
  { value: "pushover", label: "Pushover" },
  { value: "slack", label: "Slack" },
  { value: "gotify", label: "Gotify" },
  { value: "generic", label: "Webhook générique" },
];
const kindLabel = (k: string) => KINDS.find((x) => x.value === k)?.label ?? k;

// Paliers de maturité réellement « surveillables » (on exclut l'indéterminé).
const TRIGGER_OPTIONS = BUCKET_ORDER;

// ── Formulaire guidé par canal ────────────────────────────────────────────
// L'utilisateur ne saisit pas l'URL Shoutrrr cryptique : il remplit des champs
// familiers (topic, webhook, token…) et on assemble l'URL côté front. Formats
// Shoutrrr vérifiés via la doc officielle.
interface FieldSpec { key: string; label: string; placeholder?: string; secret?: boolean; optional?: boolean; help?: string }

const CHANNEL_FIELDS: Record<string, FieldSpec[]> = {
  ntfy: [
    { key: "topic", label: "Topic", placeholder: "ex. ma-cave-7f3a", help: "Un mot secret de votre choix. Installez l'app ntfy et abonnez-vous au même topic." },
    { key: "server", label: "Serveur", placeholder: "ntfy.sh", optional: true, help: "Laissez vide pour le serveur public ntfy.sh." },
  ],
  discord: [
    { key: "webhook", label: "URL du webhook Discord", placeholder: "https://discord.com/api/webhooks/…", help: "Serveur Discord → Paramètres → Intégrations → Webhooks → Copier l'URL." },
  ],
  telegram: [
    { key: "token", label: "Token du bot", placeholder: "123456:ABC-DEF…", secret: true, help: "Créez un bot via @BotFather pour obtenir le token." },
    { key: "chat", label: "Chat ID", placeholder: "ex. 123456789 ou @canal", help: "Obtenez votre chat id via @userinfobot." },
  ],
  pushover: [
    { key: "token", label: "Jeton d'application (API token)", placeholder: "azGD…", secret: true },
    { key: "user", label: "Clé utilisateur (user key)", placeholder: "uQi…", secret: true },
  ],
  slack: [
    { key: "webhook", label: "URL du webhook Slack", placeholder: "https://hooks.slack.com/services/…", help: "Slack → Incoming Webhooks → Copier l'URL." },
  ],
  gotify: [
    { key: "server", label: "Serveur Gotify", placeholder: "gotify.exemple.fr" },
    { key: "token", label: "Token d'application", placeholder: "A…", secret: true },
  ],
  generic: [
    { key: "url", label: "URL du webhook", placeholder: "https://exemple.fr/webhook", help: "Toute URL HTTP(S) ; le message est envoyé en POST." },
  ],
};

// Assemble l'URL Shoutrrr depuis les champs guidés. url vide = rien saisi (en
// édition : conserver l'existant). error = saisie incomplète/non reconnue.
function composeUrl(kind: string, f: Record<string, string>): { url: string; error?: string } {
  const get = (k: string) => (f[k] ?? "").trim();
  const specs = CHANNEL_FIELDS[kind] ?? [];
  const required = specs.filter((s) => !s.optional).map((s) => s.key);
  const filled = required.filter((k) => get(k));
  if (filled.length === 0) return { url: "" };
  if (filled.length < required.length) return { url: "", error: "Complétez les champs du canal." };
  switch (kind) {
    case "ntfy": return { url: `ntfy://${get("server") || "ntfy.sh"}/${get("topic")}` };
    case "telegram": return { url: `telegram://${get("token")}@telegram?chats=${get("chat")}` };
    case "pushover": return { url: `pushover://shoutrrr:${get("token")}@${get("user")}` };
    case "gotify": return { url: `gotify://${get("server").replace(/^https?:\/\//, "").replace(/\/+$/, "")}/${get("token")}` };
    case "discord": {
      const m = get("webhook").match(/\/webhooks\/(\d+)\/([\w-]+)/);
      return m ? { url: `discord://${m[2]}@${m[1]}` } : { url: "", error: "URL de webhook Discord non reconnue." };
    }
    case "slack": {
      const m = get("webhook").match(/\/services\/([^/]+)\/([^/]+)\/([^/?]+)/);
      return m ? { url: `slack://hook:${m[1]}-${m[2]}-${m[3]}@webhook` } : { url: "", error: "URL de webhook Slack non reconnue." };
    }
    case "generic": {
      const u = get("url");
      return { url: /^https?:\/\//.test(u) ? `generic+${u}` : u };
    }
    default: return { url: "" };
  }
}

// `onOpen` est conservé pour compatibilité avec le routeur (App.tsx) mais
// l'écran Alertes gère désormais les agents de notification, pas l'ouverture d'un vin.
export function Alertes(_props: { onOpen?: (id: string) => void } = {}) {
  const qc = useQueryClient();
  const me = useCurrentUser().data;
  const q = useQuery({ queryKey: ["agents"], queryFn: () => notificationClient.listAgents({}) });

  // Formulaire : null = fermé, "new" = création, Agent = édition.
  const [editing, setEditing] = useState<Agent | "new" | null>(null);

  if (q.isLoading) return <Centered><Spinner size={22} /></Centered>;
  if (q.isError) return <Centered>Backend injoignable.</Centered>;

  const agents = q.data?.agents ?? [];

  return (
    <div className="flex flex-col gap-[18px]">
      <PageHeader
        title="Alertes"
        subtitle="Vos canaux de notification d'apogée"
        action={
          <Button onClick={() => setEditing("new")}>
            <BellPlus size={16} /> Ajouter
          </Button>
        }
      />

      {agents.length === 0 ? (
        <EmptyState
          icon={<Bell size={30} />}
          title="Aucun agent"
          body="Ajoutez un canal pour être prévenu quand un vin atteint son apogée."
          action={<Button onClick={() => setEditing("new")}><BellPlus size={16} /> Ajouter un canal</Button>}
        />
      ) : (
        <div className="flex flex-col gap-2.5">
          {agents.map((a) => (
            <AgentCard key={a.id} agent={a} onEdit={() => setEditing(a)} />
          ))}
        </div>
      )}

      <p className="m-0 text-[11.5px] leading-relaxed text-faint">
        Les alertes sont <strong className="text-muted">propres à {me?.name ? `${me.name}` : "chaque utilisateur"}</strong> et
        s'appuient sur Shoutrrr (Discord, Telegram, ntfy…). L'évaluation des paliers est faite côté serveur ; chaque agent
        reçoit une alerte quand un vin entre dans un palier surveillé.
      </p>

      {editing && (
        <AgentForm
          agent={editing === "new" ? null : editing}
          onClose={() => setEditing(null)}
          onSaved={() => { setEditing(null); qc.invalidateQueries({ queryKey: ["agents"] }); }}
        />
      )}
    </div>
  );
}

// Carte d'un agent : état (toggle), paliers surveillés, statut URL, actions.
function AgentCard({ agent, onEdit }: { agent: Agent; onEdit: () => void }) {
  const qc = useQueryClient();
  const invalidate = () => qc.invalidateQueries({ queryKey: ["agents"] });
  const [confirmDel, setConfirmDel] = useState(false);
  const [tested, setTested] = useState<"ok" | "ko" | null>(null);

  const toggle = useMutation({
    mutationFn: () =>
      notificationClient.updateAgent({
        id: agent.id,
        name: agent.name,
        kind: agent.kind,
        url: "", // vide = conserver l'URL existante
        enabled: !agent.enabled,
        triggers: agent.triggers,
      }),
    onSuccess: invalidate,
  });
  const test = useMutation({
    mutationFn: () => notificationClient.testAgent({ id: agent.id }),
    onSuccess: () => setTested("ok"),
    onError: () => setTested("ko"),
  });
  const del = useMutation({
    mutationFn: () => notificationClient.deleteAgent({ id: agent.id }),
    onSuccess: () => { setConfirmDel(false); invalidate(); },
  });

  return (
    <Card className={`flex flex-col gap-3 p-[14px] ${agent.enabled ? "" : "opacity-60"}`}>
      <div className="flex items-center gap-[11px]">
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-2 text-sm font-[560]">
            <span className="truncate">{agent.name}</span>
            <span className="shrink-0 rounded-full bg-surface-3 px-[7px] py-0.5 text-[10.5px] font-semibold text-faint">
              {kindLabel(agent.kind)}
            </span>
          </div>
          <div className={`text-[11.5px] font-[540] ${agent.configured ? "text-st-now" : "text-st-decline"}`}>
            {agent.configured ? "URL enregistrée" : "URL manquante"}
          </div>
        </div>
        <Toggle on={agent.enabled} onClick={() => toggle.mutate()} />
      </div>

      <div className="flex flex-wrap items-center gap-1.5">
        {agent.triggers.length === 0 ? (
          <span className="text-[11.5px] text-faint">Aucun palier surveillé</span>
        ) : (
          agent.triggers.map((t) => <TriggerChip key={t} status={t} />)
        )}
      </div>

      <div className="flex items-center gap-2 border-t border-border pt-3">
        <Button variant="ghost" onClick={() => test.mutate()} disabled={test.isPending} className="flex-1">
          {test.isPending ? <Spinner size={15} /> : <Send size={15} />} Tester
        </Button>
        <Button variant="ghost" onClick={onEdit} className="flex-1">
          <Pencil size={15} /> Éditer
        </Button>
        {confirmDel ? (
          <span className="flex items-center gap-1.5">
            <button onClick={() => del.mutate()} disabled={del.isPending} className="text-[12px] font-[560] text-st-decline">Confirmer</button>
            <button onClick={() => setConfirmDel(false)} className="text-[12px] text-muted">Annuler</button>
          </span>
        ) : (
          <button onClick={() => setConfirmDel(true)} className="text-faint transition hover:text-st-decline" aria-label="Supprimer">
            <Trash2 size={16} />
          </button>
        )}
      </div>

      {tested === "ok" && <p className="m-0 text-xs text-st-now">Notification de test envoyée.</p>}
      {tested === "ko" && <p className="m-0 text-xs text-st-decline">Échec du test : {cleanError(test.error)}</p>}
      {del.isError && <p className="m-0 text-xs text-st-decline">{cleanError(del.error)}</p>}
    </Card>
  );
}

// Puce d'un palier surveillé (lecture seule, dans la carte d'agent).
function TriggerChip({ status }: { status: MaturityStatus }) {
  const m = statusMeta(status);
  return (
    <span
      className="inline-flex items-center gap-1.5 rounded-full px-[9px] py-1 text-[12px] font-[560]"
      style={{ color: `var(${m.cssVar})`, background: `color-mix(in oklch, var(${m.cssVar}) 14%, var(--surface))` }}
    >
      <StatusDot status={status} size={7} />
      {m.label}
    </span>
  );
}

// Formulaire de création / édition d'un agent (dans un Sheet).
function AgentForm({ agent, onClose, onSaved }: { agent: Agent | null; onClose: () => void; onSaved: () => void }) {
  const isEdit = !!agent;
  const configured = !!agent?.configured;
  const [name, setName] = useState(agent?.name ?? "");
  const [kind, setKind] = useState(agent?.kind ?? "ntfy");
  const [fields, setFields] = useState<Record<string, string>>({});
  const [advanced, setAdvanced] = useState(false);
  const [rawUrl, setRawUrl] = useState("");
  const [enabled, setEnabled] = useState(agent?.enabled ?? true);
  // Nouveau agent : DRINK_NOW + DRINK_SOON par défaut.
  const [triggers, setTriggers] = useState<MaturityStatus[]>(
    agent?.triggers ?? [MaturityStatus.DRINK_NOW, MaturityStatus.DRINK_SOON],
  );

  const toggleTrigger = (s: MaturityStatus) =>
    setTriggers((prev) => (prev.includes(s) ? prev.filter((x) => x !== s) : [...prev, s]));
  // Changer de canal réinitialise les champs guidés (formats différents).
  const changeKind = (k: string) => { setKind(k); setFields({}); setRawUrl(""); };

  // URL Shoutrrr finale : saisie brute (mode avancé) ou assemblée depuis les champs.
  const composed = advanced ? { url: rawUrl.trim(), error: undefined } : composeUrl(kind, fields);

  const save = useMutation({
    mutationFn: async () => {
      const url = composed.url; // "" en édition = conserver l'URL existante
      if (isEdit) await notificationClient.updateAgent({ id: agent!.id, name: name.trim(), kind, url, enabled, triggers });
      else await notificationClient.createAgent({ name: name.trim(), kind, url, enabled, triggers });
    },
    onSuccess: onSaved,
  });

  // Nom requis ; en création il faut une URL valide ; en édition on peut conserver.
  const canSave = name.trim().length > 0 && !composed.error && (isEdit || composed.url.length > 0);
  const specs = CHANNEL_FIELDS[kind] ?? [];

  return (
    <Sheet title={isEdit ? "Modifier l'agent" : "Nouvel agent"} onClose={onClose}>
      <div className="flex flex-col gap-3">
        <Labeled label="Nom">
          <Field autoFocus value={name} onChange={(e) => setName(e.target.value)} placeholder="ex. Mon téléphone" />
        </Labeled>

        <Labeled label="Canal">
          <Select value={kind} onChange={(e) => changeKind(e.target.value)}>
            {KINDS.map((k) => (
              <option key={k.value} value={k.value}>{k.label}</option>
            ))}
          </Select>
        </Labeled>

        {isEdit && configured && (
          <p className="m-0 -mt-1 text-[11.5px] text-faint">Laissez les champs vides pour conserver la configuration actuelle.</p>
        )}

        {advanced ? (
          <Labeled label="URL Shoutrrr (avancé)">
            <Field
              autoComplete="off"
              placeholder={configured ? "•••• (laisser vide pour conserver)" : "ex. ntfy://ntfy.sh/topic"}
              value={rawUrl}
              onChange={(e) => setRawUrl(e.target.value)}
            />
          </Labeled>
        ) : (
          specs.map((s) => (
            <Labeled key={s.key} label={s.optional ? `${s.label} (optionnel)` : s.label}>
              <Field
                type={s.secret ? "password" : "text"}
                autoComplete="off"
                placeholder={s.placeholder}
                value={fields[s.key] ?? ""}
                onChange={(e) => setFields((f) => ({ ...f, [s.key]: e.target.value }))}
              />
              {s.help && <span className="mt-1 block text-[11px] leading-snug text-faint">{s.help}</span>}
            </Labeled>
          ))
        )}

        <button
          onClick={() => setAdvanced((a) => !a)}
          className="-mt-1 w-fit text-[12px] font-[520] text-muted transition hover:text-text"
        >
          {advanced ? "← Mode guidé" : "Avancé : coller une URL Shoutrrr"}
        </button>

        {composed.error && <p className="m-0 text-xs text-st-decline">{composed.error}</p>}

        <Card className="flex items-center gap-2.5 px-[14px] py-[13px]">
          <span className="flex-1 text-sm font-[540]">Activé</span>
          <Toggle on={enabled} onClick={() => setEnabled(!enabled)} />
        </Card>

        <div className="flex flex-col gap-1.5">
          <span className="text-xs font-[540] text-muted">Paliers déclencheurs</span>
          <div className="flex flex-wrap gap-1.5">
            {TRIGGER_OPTIONS.map((s) => {
              const on = triggers.includes(s);
              const m = statusMeta(s);
              return (
                <button
                  key={s}
                  onClick={() => toggleTrigger(s)}
                  aria-pressed={on}
                  className="inline-flex items-center gap-1.5 rounded-full border px-[10px] py-[5px] text-[12.5px] font-[560] transition"
                  style={
                    on
                      ? { color: `var(${m.cssVar})`, background: `color-mix(in oklch, var(${m.cssVar}) 14%, var(--surface))`, borderColor: `color-mix(in oklch, var(${m.cssVar}) 40%, var(--surface))` }
                      : { color: "var(--text-muted)", background: "var(--surface)", borderColor: "var(--border-strong)" }
                  }
                >
                  {on ? <Check size={13} /> : <StatusDot status={s} size={7} />}
                  {m.label}
                </button>
              );
            })}
          </div>
        </div>

        {save.isError && <p className="m-0 text-xs text-st-decline">{cleanError(save.error)}</p>}

        <div className="mt-1 flex gap-2">
          <Button variant="ghost" onClick={onClose} className="flex-1"><X size={16} /> Annuler</Button>
          <Button onClick={() => save.mutate()} disabled={!canSave || save.isPending} className="flex-1">
            {save.isPending ? <Spinner size={15} /> : null} {isEdit ? "Enregistrer" : "Créer"}
          </Button>
        </div>
      </div>
    </Sheet>
  );
}
