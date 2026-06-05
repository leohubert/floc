import { useState } from "react";
import type { ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Droplet, Grid3x3, Plus, Sparkles, Wine } from "lucide-react";

import type { CellarBottle } from "@gen/floc/bottle/v1/bottle_pb";
import { MaturityStatus, WineType } from "@gen/floc/std/v1/std_pb";
import { bottleClient, caveClient } from "@/lib/connect";
import { seedDemo } from "@/lib/demo";
import { BUCKET_ORDER, statusMeta, typeLabel } from "@/lib/maturity";
import { useIsDesktop } from "@/lib/useMediaQuery";
import { BottleRow } from "@/components/BottleRow";
import { BottleCard } from "@/components/BottleCard";
import { MaturityMeter, StatusDot } from "@/components/bits";
import { ListCard, PageHeader, SectionHeader } from "@/components/layout";
import { Button, Centered, EmptyState, Spinner } from "@/components/ui";
import { CaveFormSheet } from "@/screens/CaveFormSheet";

// Types proposés au filtre (mêmes que le catalogue, ordre stable).
const TYPE_FILTERS: WineType[] = [WineType.STILL, WineType.SPARKLING, WineType.SWEET, WineType.FORTIFIED, WineType.ORANGE];

export function Dashboard({ onOpen, onAdd }: { onOpen: (id: string) => void; onAdd: () => void }) {
  const qc = useQueryClient();
  const [creating, setCreating] = useState(false);
  const [bucket, setBucket] = useState<MaturityStatus | null>(null);
  const [type, setType] = useState<WineType | null>(null);
  const bottlesQ = useQuery({ queryKey: ["bottles"], queryFn: () => bottleClient.listBottles({}) });
  const cavesQ = useQuery({ queryKey: ["caves"], queryFn: () => caveClient.listCaves({}) });
  const seed = useMutation({ mutationFn: seedDemo, onSuccess: () => qc.invalidateQueries() });

  if (bottlesQ.isLoading) return <Centered><Spinner size={22} /></Centered>;
  if (bottlesQ.isError) return <Centered>Backend injoignable. Lancez le serveur Floc (:8080).</Centered>;

  const allBottles = bottlesQ.data?.bottles ?? [];
  const caves = cavesQ.data?.caves ?? [];

  if (allBottles.length === 0) {
    const noCave = caves.length === 0;
    const demoBtn = (
      <Button variant="ghost" onClick={() => seed.mutate()} disabled={seed.isPending}>
        {seed.isPending ? <Spinner size={16} /> : <Sparkles size={17} />} Données de démo
      </Button>
    );
    return (
      <>
        <EmptyState
          icon={noCave ? <Grid3x3 size={40} strokeWidth={1.4} /> : <Wine size={40} strokeWidth={1.4} />}
          title={noCave ? "Bienvenue dans Floc" : "Votre cave est vide"}
          body={
            noCave
              ? "Créez votre première cave pour commencer à ranger vos bouteilles — ou chargez un jeu de démonstration."
              : "Ajoutez une bouteille, ou générez un jeu de démonstration à partir du catalogue réel."
          }
          action={
            <div className="flex flex-wrap justify-center gap-2">
              {noCave ? (
                <Button onClick={() => setCreating(true)}><Grid3x3 size={17} /> Créer ma première cave</Button>
              ) : (
                <Button onClick={onAdd}><Plus size={17} strokeWidth={2.2} /> Ajouter</Button>
              )}
              {demoBtn}
            </div>
          }
        />
        {creating && <CaveFormSheet onClose={() => setCreating(false)} onSaved={() => qc.invalidateQueries({ queryKey: ["caves"] })} />}
      </>
    );
  }

  // Filtre par type appliqué avant tout comptage : les tuiles reflètent le filtre actif.
  const bottles = type == null ? allBottles : allBottles.filter((b) => b.wine?.wineType === type);
  const byStatus = (s: MaturityStatus) => bottles.filter((b) => b.maturity?.status === s);
  const count = (arr: CellarBottle[]) => arr.reduce((n, b) => n + b.quantity, 0);
  const total = count(bottles);
  const ready = count([...byStatus(MaturityStatus.DRINK_NOW), ...byStatus(MaturityStatus.DRINK_SOON)]);

  return (
    <div className="flex flex-col gap-[22px]">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="m-0 text-[26px] font-[680] tracking-[-0.02em] md:text-3xl md:tracking-[-0.03em]">Tableau de bord</h1>
          <p className="mt-1 text-sm text-muted">
            <span className="tabular-nums font-semibold text-text">{total}</span> bouteille{total > 1 ? "s" : ""}
            {" · "}
            <span className="font-semibold text-st-now">{ready} prête{ready > 1 ? "s" : ""} à boire</span>
          </p>
        </div>
        <div className="flex flex-wrap gap-1.5">
          <TypePill label="Tout" active={type == null} onClick={() => setType(null)} />
          {TYPE_FILTERS.map((t) => (
            <TypePill key={t} label={typeLabel(t)} active={type === t} onClick={() => setType(type === t ? null : t)} />
          ))}
        </div>
      </div>

      <div className="grid grid-cols-5 gap-2 md:flex md:gap-3.5">
        {BUCKET_ORDER.map((s) => (
          <StatTile key={s} status={s} value={count(byStatus(s))} active={bucket === s} onClick={() => setBucket(bucket === s ? null : s)} />
        ))}
      </div>

      {bucket != null ? (
        <BottleSection title={statusMeta(bucket).label} status={bucket} bottles={byStatus(bucket)} onOpen={onOpen} alwaysShow />
      ) : (
        <>
          <BottleSection
            title="À boire maintenant"
            icon={<Sparkles size={16} className="text-st-now" />}
            status={MaturityStatus.DRINK_NOW}
            bottles={[...byStatus(MaturityStatus.DRINK_NOW), ...byStatus(MaturityStatus.DRINK_SOON)]}
            onOpen={onOpen}
            alwaysShow
          />
          <BottleSection
            title="Sur le déclin"
            icon={<Droplet size={16} className="text-st-decline" />}
            status={MaturityStatus.PAST_PEAK}
            bottles={byStatus(MaturityStatus.PAST_PEAK)}
            onOpen={onOpen}
          />
        </>
      )}
      {creating && <CaveFormSheet onClose={() => setCreating(false)} onSaved={() => qc.invalidateQueries({ queryKey: ["caves"] })} />}
    </div>
  );
}

function TypePill({ label, active, onClick }: { label: string; active: boolean; onClick: () => void }) {
  return (
    <button
      onClick={onClick}
      className={`rounded-full border px-3 py-[7px] text-[13px] font-[520] transition active:scale-95 ${
        active ? "border-transparent bg-accent text-accent-ink" : "border-border-strong bg-surface text-muted hover:text-text"
      }`}
    >
      {label}
    </button>
  );
}

function StatTile({ status, value, active, onClick }: { status: MaturityStatus; value: number; active: boolean; onClick: () => void }) {
  const m = statusMeta(status);
  return (
    <button
      onClick={onClick}
      className="rounded-lg border bg-surface px-2.5 py-3 text-center shadow-sm transition active:scale-[.98] md:flex-1 md:px-[18px] md:py-4 md:text-left"
      style={{
        borderColor: active ? `var(${m.cssVar})` : "var(--border)",
        background: active ? `color-mix(in oklch, var(${m.cssVar}) 13%, var(--surface))` : undefined,
        boxShadow: active ? "none" : undefined,
      }}
    >
      <div className="hidden items-center gap-2 md:flex">
        <StatusDot status={status} size={9} />
        <span className="text-[12.5px] font-[540] text-muted">{m.label}</span>
      </div>
      <div className="tabular-nums text-[22px] font-[680] md:mt-2 md:text-[32px] md:tracking-[-0.03em]" style={{ color: active ? `var(${m.cssVar})` : "var(--text)" }}>
        {value}
      </div>
      <div className="mt-0.5 text-[10.5px] leading-tight text-muted md:hidden">{m.label}</div>
    </button>
  );
}

function BottleSection({
  title,
  icon,
  status,
  bottles,
  onOpen,
  alwaysShow,
}: {
  title: string;
  icon?: ReactNode;
  status: MaturityStatus;
  bottles: CellarBottle[];
  onOpen: (id: string) => void;
  alwaysShow?: boolean;
}) {
  const desktop = useIsDesktop();
  if (bottles.length === 0 && !alwaysShow) return null;
  return (
    <section className="flex flex-col gap-2.5">
      <SectionHeader icon={icon ?? <StatusDot status={status} />} title={title} count={bottles.length} />
      {bottles.length === 0 ? (
        <p className="m-0 text-[13.5px] text-faint">Aucune bouteille dans cet état.</p>
      ) : desktop ? (
        <div className="grid gap-3.5" style={{ gridTemplateColumns: "repeat(auto-fill, minmax(248px, 1fr))" }}>
          {bottles.map((b) => (
            <BottleCard key={b.id} bottle={b} onClick={() => onOpen(b.id)} />
          ))}
        </div>
      ) : (
        <ListCard>
          {bottles.map((b) => (
            <BottleRow
              key={b.id}
              bottle={b}
              onClick={() => onOpen(b.id)}
              trailing={
                b.maturity ? (
                  <div className="flex w-[92px] flex-col items-end gap-1">
                    <span className="tabular-nums text-xs text-muted">{Math.round(b.maturity.maturityPct)}%</span>
                    <MaturityMeter pct={b.maturity.maturityPct} status={b.maturity.status} />
                  </div>
                ) : undefined
              }
            />
          ))}
        </ListCard>
      )}
    </section>
  );
}
