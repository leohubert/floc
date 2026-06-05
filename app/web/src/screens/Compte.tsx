import type { ReactNode } from "react";
import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ConnectError } from "@connectrpc/connect";
import { Globe, KeyRound, LogOut, Moon, RefreshCw, ScanLine, Trash2, User, UserPlus, Users } from "lucide-react";

import { SyncState } from "@gen/floc/sync/v1/sync_pb";
import { iamClient, settingsClient, syncClient } from "@/lib/connect";
import { useCurrentUser } from "@/lib/auth";
import { Labeled, PageHeader } from "@/components/layout";
import { Button, Card, Field, Select, Spinner, Toggle } from "@/components/ui";

export function Compte({ theme, setTheme }: { theme: "light" | "dark"; setTheme: (t: "light" | "dark") => void }) {
  const qc = useQueryClient();
  const status = useQuery({ queryKey: ["datasetStatus"], queryFn: () => syncClient.getDatasetStatus({}) });
  const sync = useMutation({ mutationFn: () => syncClient.syncNow({}), onSuccess: () => qc.invalidateQueries() });

  const st = status.data?.status;
  const synced = st?.state === SyncState.UP_TO_DATE;

  return (
    <div className="flex flex-col gap-[18px]">
      <PageHeader title="Compte" />

      <Section icon={<Moon size={15} />} title="Apparence">
        <Card className="flex items-center gap-2.5 px-[14px] py-[13px]">
          <span className="flex-1 text-sm font-[540]">Thème sombre</span>
          <Toggle on={theme === "dark"} onClick={() => setTheme(theme === "dark" ? "light" : "dark")} />
        </Card>
      </Section>

      <Section icon={<User size={15} />} title="Mon compte">
        <AccountCard />
      </Section>

      <Section icon={<Users size={15} />} title="Foyer">
        <HouseholdCard />
      </Section>

      <Section icon={<Globe size={15} />} title="Catalogue de référence">
        <Card className="p-[14px]">
          <div className="flex items-center gap-2.5">
            <span className={`inline-flex items-center gap-1.5 text-[12.5px] font-semibold ${synced ? "text-st-now" : "text-muted"}`}>
              <span className="size-2 rounded-full" style={{ background: synced ? "var(--st-now)" : "var(--text-faint)" }} />
              {synced ? "Synchronisé" : "—"}
            </span>
            <span className="ml-auto font-mono text-[11.5px] text-faint">
              {st ? `${st.installedVersion || "?"} · ${Number(st.wineCount).toLocaleString("fr-FR")} vins` : "…"}
            </span>
          </div>
          <div className="mt-2 font-mono text-[11.5px] text-faint">schéma {st?.schemaVersion || "?"} · offline-first</div>
          <Button variant="ghost" onClick={() => sync.mutate()} disabled={sync.isPending} className="mt-3 w-full">
            {sync.isPending ? <Spinner size={15} /> : <RefreshCw size={16} />} Synchroniser maintenant
          </Button>
        </Card>
      </Section>

      <Section icon={<ScanLine size={15} />} title="Scan d'étiquette">
        <ScanSettingsCard />
      </Section>

      <div className="rounded-md border border-border bg-surface-2 px-[15px] py-[13px]">
        <div className="font-mono text-[11px] leading-relaxed text-muted">
          Contains LWIN data © Liv-ex (CC BY 4.0)
          <br />
          Floc — open source · MIT · self-hosted
        </div>
      </div>
    </div>
  );
}

// ScanSettingsCard : configuration du VLM cloud (provider + clé + modèle). La clé
// n'est jamais renvoyée par le backend — on n'affiche que l'état « configuré ».
function ScanSettingsCard() {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["vlmSettings"], queryFn: () => settingsClient.getVlmSettings({}) });
  const s = q.data?.settings;

  const [provider, setProvider] = useState("anthropic");
  const [model, setModel] = useState("");
  const [apiKey, setApiKey] = useState("");

  // Synchronise les champs (hors clé) avec la config chargée.
  useEffect(() => {
    if (s) { setProvider(s.provider || "anthropic"); setModel(s.model); }
  }, [s?.provider, s?.model]);

  const invalidate = () => { setApiKey(""); qc.invalidateQueries({ queryKey: ["vlmSettings"] }); };
  const save = useMutation({
    mutationFn: () => settingsClient.updateVlmSettings({ provider, model, apiKey, clearApiKey: false }),
    onSuccess: invalidate,
  });
  const clear = useMutation({
    mutationFn: () => settingsClient.updateVlmSettings({ provider, model, apiKey: "", clearApiKey: true }),
    onSuccess: invalidate,
  });

  if (q.isLoading) return <Card className="grid place-items-center p-6"><Spinner size={18} /></Card>;

  const configured = !!s?.configured;
  const busy = save.isPending || clear.isPending;

  return (
    <Card className="flex flex-col gap-3 p-[14px]">
      <span className={`inline-flex items-center gap-1.5 text-[12.5px] font-semibold ${configured ? "text-st-now" : "text-muted"}`}>
        <span className="size-2 rounded-full" style={{ background: configured ? "var(--st-now)" : "var(--text-faint)" }} />
        {configured ? "Clé enregistrée — scan cloud actif" : "Aucune clé — scan cloud indisponible"}
      </span>

      <Labeled label="Fournisseur">
        <Select value={provider} onChange={(e) => setProvider(e.target.value)}>
          <option value="anthropic">Anthropic (Claude)</option>
          <option value="openai">OpenAI (GPT)</option>
        </Select>
      </Labeled>
      <Labeled label="Modèle (optionnel)">
        <Field placeholder="modèle vision par défaut" value={model} onChange={(e) => setModel(e.target.value)} />
      </Labeled>
      <Labeled label="Clé API">
        <Field
          type="password"
          autoComplete="off"
          placeholder={configured ? "•••••••• (laisser vide pour conserver)" : "Collez votre clé API"}
          value={apiKey}
          onChange={(e) => setApiKey(e.target.value)}
        />
      </Labeled>

      <div className="flex gap-2">
        <Button onClick={() => save.mutate()} disabled={busy} className="flex-1">
          {save.isPending ? <Spinner size={15} /> : null} Enregistrer
        </Button>
        {configured && (
          <Button variant="ghost" onClick={() => clear.mutate()} disabled={busy}>
            {clear.isPending ? <Spinner size={15} /> : null} Effacer la clé
          </Button>
        )}
      </div>

      {(save.isError || clear.isError) && <p className="m-0 text-xs text-st-decline">Échec de l'enregistrement.</p>}
      <p className="m-0 text-[11.5px] leading-relaxed text-faint">
        La clé est stockée sur votre instance et n'est jamais renvoyée par le serveur. Elle alimente le scan d'étiquette (BYO-key).
      </p>
    </Card>
  );
}

function Avatar({ name }: { name: string }) {
  return <span className="grid size-[34px] shrink-0 place-items-center rounded-full bg-surface-3 text-sm font-semibold">{(name[0] || "?").toUpperCase()}</span>;
}

const iamError = (e: unknown) => ConnectError.from(e).message.replace(/^\[[^\]]+\]\s*/, "");

// Mon compte : identité + changement de mot de passe + déconnexion.
function AccountCard() {
  const qc = useQueryClient();
  const me = useCurrentUser().data;
  const [pwOpen, setPwOpen] = useState(false);
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");

  const change = useMutation({
    mutationFn: () => iamClient.changePassword({ currentPassword: current, newPassword: next }),
    onSuccess: () => { setCurrent(""); setNext(""); setPwOpen(false); },
  });
  const logout = useMutation({
    mutationFn: () => iamClient.logout({}),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["me"] }),
  });

  if (!me) return null;

  return (
    <Card className="flex flex-col gap-3 p-[14px]">
      <div className="flex items-center gap-[11px]">
        <Avatar name={me.name} />
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-2 text-sm font-[560]">{me.name}{me.isAdmin && <span className="rounded-full bg-accent-soft px-1.5 py-0.5 text-[10px] font-[600] text-accent">admin</span>}</div>
          <div className="truncate text-xs text-faint">{me.email}</div>
        </div>
      </div>

      {pwOpen ? (
        <div className="flex flex-col gap-2 border-t border-border pt-3">
          <Labeled label="Mot de passe actuel"><Field type="password" autoComplete="current-password" value={current} onChange={(e) => setCurrent(e.target.value)} /></Labeled>
          <Labeled label="Nouveau (8 caractères min.)"><Field type="password" autoComplete="new-password" value={next} onChange={(e) => setNext(e.target.value)} /></Labeled>
          {change.isError && <p className="m-0 text-xs text-st-decline">{iamError(change.error)}</p>}
          <div className="flex gap-2">
            <Button variant="ghost" onClick={() => { setPwOpen(false); change.reset(); }} className="flex-1">Annuler</Button>
            <Button onClick={() => change.mutate()} disabled={change.isPending || current.length < 1 || next.length < 8} className="flex-1">
              {change.isPending ? <Spinner size={15} /> : null} Enregistrer
            </Button>
          </div>
        </div>
      ) : (
        <div className="flex gap-2 border-t border-border pt-3">
          <Button variant="ghost" onClick={() => setPwOpen(true)} className="flex-1"><KeyRound size={15} /> Mot de passe</Button>
          <Button variant="ghost" onClick={() => logout.mutate()} disabled={logout.isPending} className="flex-1 text-st-decline">
            {logout.isPending ? <Spinner size={15} /> : <LogOut size={15} />} Déconnexion
          </Button>
        </div>
      )}
    </Card>
  );
}

// Foyer : membres de l'instance. L'admin peut ajouter / retirer un membre.
function HouseholdCard() {
  const qc = useQueryClient();
  const me = useCurrentUser().data;
  const usersQ = useQuery({ queryKey: ["users"], queryFn: () => iamClient.listUsers({}) });
  const users = usersQ.data?.users ?? [];
  const isAdmin = !!me?.isAdmin;

  const [adding, setAdding] = useState(false);
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [confirmId, setConfirmId] = useState<string | null>(null);

  const invalidate = () => qc.invalidateQueries({ queryKey: ["users"] });
  const create = useMutation({
    mutationFn: () => iamClient.createUser({ name: name.trim(), email: email.trim(), password }),
    onSuccess: () => { setName(""); setEmail(""); setPassword(""); setAdding(false); invalidate(); },
  });
  const del = useMutation({
    mutationFn: (id: string) => iamClient.deleteUser({ id }),
    onSuccess: () => { setConfirmId(null); invalidate(); },
  });

  if (usersQ.isLoading) return <Card className="grid place-items-center p-6"><Spinner size={18} /></Card>;

  const canAdd = name.trim() && email.trim() && password.length >= 8;

  return (
    <Card className="flex flex-col gap-3 p-[14px]">
      <div className="[&>*+*]:border-t [&>*+*]:border-border">
        {users.map((u) => (
          <div key={u.id} className="flex items-center gap-[11px] py-[11px] first:pt-0">
            <Avatar name={u.name} />
            <div className="min-w-0 flex-1">
              <div className="flex items-center gap-2 text-sm font-[560]">{u.name}{u.isAdmin && <span className="rounded-full bg-accent-soft px-1.5 py-0.5 text-[10px] font-[600] text-accent">admin</span>}</div>
              <div className="truncate text-xs text-faint">{u.email}</div>
            </div>
            {u.id === me?.id ? (
              <span className="text-[11px] font-semibold text-st-now">vous</span>
            ) : isAdmin && confirmId === u.id ? (
              <span className="flex items-center gap-1.5">
                <button onClick={() => del.mutate(u.id)} disabled={del.isPending} className="text-[12px] font-[560] text-st-decline">Confirmer</button>
                <button onClick={() => setConfirmId(null)} className="text-[12px] text-muted">Annuler</button>
              </span>
            ) : isAdmin ? (
              <button onClick={() => setConfirmId(u.id)} className="text-faint transition hover:text-st-decline" aria-label="Retirer"><Trash2 size={16} /></button>
            ) : null}
          </div>
        ))}
      </div>

      {del.isError && <p className="m-0 text-xs text-st-decline">{iamError(del.error)}</p>}

      {isAdmin && (adding ? (
        <div className="flex flex-col gap-2 border-t border-border pt-3">
          <Labeled label="Nom"><Field autoFocus value={name} onChange={(e) => setName(e.target.value)} placeholder="ex. Alex" /></Labeled>
          <Labeled label="E-mail"><Field type="email" value={email} onChange={(e) => setEmail(e.target.value)} placeholder="alex@exemple.fr" /></Labeled>
          <Labeled label="Mot de passe initial (8 car. min.)"><Field type="password" autoComplete="new-password" value={password} onChange={(e) => setPassword(e.target.value)} /></Labeled>
          {create.isError && <p className="m-0 text-xs text-st-decline">{iamError(create.error)}</p>}
          <div className="flex gap-2">
            <Button variant="ghost" onClick={() => { setAdding(false); create.reset(); }} className="flex-1">Annuler</Button>
            <Button onClick={() => create.mutate()} disabled={!canAdd || create.isPending} className="flex-1">
              {create.isPending ? <Spinner size={15} /> : null} Ajouter
            </Button>
          </div>
        </div>
      ) : (
        <Button variant="ghost" onClick={() => setAdding(true)} className="w-full border-t border-border pt-3"><UserPlus size={16} /> Ajouter un membre</Button>
      ))}
    </Card>
  );
}

function Section({ icon, title, children }: { icon: ReactNode; title: string; children: ReactNode }) {
  return (
    <section className="flex flex-col gap-2.5">
      <div className="flex items-center gap-[7px] text-muted">
        {icon}
        <h2 className="m-0 text-[13px] font-semibold uppercase tracking-[0.03em]">{title}</h2>
      </div>
      {children}
    </section>
  );
}
