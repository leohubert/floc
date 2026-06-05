import { useState } from "react";
import type { FormEvent, ReactNode } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ConnectError } from "@connectrpc/connect";
import { Wine } from "lucide-react";

import { iamClient } from "@/lib/connect";
import { Labeled } from "@/components/layout";
import { Button, Field, Spinner } from "@/components/ui";

// Coquille centrée commune aux deux écrans d'authentification.
function AuthShell({ title, subtitle, children }: { title: string; subtitle: string; children: ReactNode }) {
  return (
    <div className="grid min-h-screen place-items-center bg-bg px-4">
      <div className="w-full max-w-[380px]">
        <div className="mb-6 flex items-center gap-2.5">
          <span className="grid size-9 place-items-center rounded-[10px] bg-accent text-accent-ink">
            <Wine size={20} strokeWidth={2.2} />
          </span>
          <div>
            <div className="text-[19px] font-bold tracking-[-0.03em] leading-none">Floc</div>
            <div className="mt-0.5 text-[11px] text-faint">cave intelligente</div>
          </div>
        </div>
        <div className="rounded-xl border border-border bg-surface p-6 shadow-md">
          <h1 className="m-0 text-[19px] font-[680] tracking-[-0.02em]">{title}</h1>
          <p className="mb-5 mt-1 text-[13.5px] text-muted">{subtitle}</p>
          {children}
        </div>
      </div>
    </div>
  );
}

function authError(e: unknown): string {
  return ConnectError.from(e).message.replace(/^\[[^\]]+\]\s*/, "");
}

// Premier lancement : création du compte admin du foyer.
export function Setup() {
  const qc = useQueryClient();
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");

  const setup = useMutation({
    mutationFn: () => iamClient.setup({ name: name.trim(), email: email.trim(), password }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["setup-status"] });
      qc.invalidateQueries({ queryKey: ["me"] });
    },
  });

  const valid = name.trim() && email.trim() && password.length >= 8;
  const onSubmit = (e: FormEvent) => { e.preventDefault(); if (valid) setup.mutate(); };

  return (
    <AuthShell title="Bienvenue dans Floc" subtitle="Créez le compte administrateur de votre foyer pour commencer.">
      <form onSubmit={onSubmit} className="flex flex-col gap-3.5">
        <Labeled label="Votre nom"><Field autoFocus value={name} onChange={(e) => setName(e.target.value)} placeholder="ex. Camille" /></Labeled>
        <Labeled label="E-mail"><Field type="email" autoComplete="username" value={email} onChange={(e) => setEmail(e.target.value)} placeholder="vous@exemple.fr" /></Labeled>
        <Labeled label="Mot de passe (8 caractères min.)"><Field type="password" autoComplete="new-password" value={password} onChange={(e) => setPassword(e.target.value)} placeholder="••••••••" /></Labeled>
        {setup.isError && <p className="m-0 text-xs text-st-decline">{authError(setup.error)}</p>}
        <Button type="submit" disabled={!valid || setup.isPending} className="mt-1">
          {setup.isPending ? <Spinner size={16} /> : null} Créer mon compte
        </Button>
      </form>
    </AuthShell>
  );
}

// Connexion d'un membre du foyer.
export function Login() {
  const qc = useQueryClient();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");

  const login = useMutation({
    mutationFn: () => iamClient.login({ email: email.trim(), password }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["me"] }),
  });

  const valid = email.trim() && password.length > 0;
  const onSubmit = (e: FormEvent) => { e.preventDefault(); if (valid) login.mutate(); };

  return (
    <AuthShell title="Connexion" subtitle="Accédez à la cave partagée de votre foyer.">
      <form onSubmit={onSubmit} className="flex flex-col gap-3.5">
        <Labeled label="E-mail"><Field autoFocus type="email" autoComplete="username" value={email} onChange={(e) => setEmail(e.target.value)} placeholder="vous@exemple.fr" /></Labeled>
        <Labeled label="Mot de passe"><Field type="password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} placeholder="••••••••" /></Labeled>
        {login.isError && <p className="m-0 text-xs text-st-decline">{authError(login.error)}</p>}
        <Button type="submit" disabled={!valid || login.isPending} className="mt-1">
          {login.isPending ? <Spinner size={16} /> : null} Se connecter
        </Button>
      </form>
    </AuthShell>
  );
}
