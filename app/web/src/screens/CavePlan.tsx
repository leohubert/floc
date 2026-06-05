import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Archive, Grid3x3, Move, PackageOpen, Plus, Settings2 } from "lucide-react";

import type { SlotView } from "@gen/floc/cave/v1/cave_pb";
import { WineColor, WineType } from "@gen/floc/std/v1/std_pb";
import { bottleClient, caveClient } from "@/lib/connect";
import { slotLabel } from "@/lib/maturity";
import { useIsDesktop } from "@/lib/useMediaQuery";
import { LabelPlaceholder, StatusChip } from "@/components/bits";
import { PageHeader, SectionHeader } from "@/components/layout";
import { Button, Centered, EmptyState, Select, Spinner } from "@/components/ui";
import { CaveFormSheet } from "@/screens/CaveFormSheet";

function colorByWineColor(c: WineColor): string {
  switch (c) {
    case WineColor.RED: return "oklch(0.50 0.13 18)";
    case WineColor.WHITE: return "oklch(0.84 0.08 95)";
    case WineColor.ROSE: return "oklch(0.74 0.10 12)";
    case WineColor.ORANGE: return "oklch(0.70 0.12 60)";
    default: return "var(--text-faint)";
  }
}

export function CavePlan({ onOpen }: { onOpen: (id: string) => void }) {
  const qc = useQueryClient();
  const desktop = useIsDesktop();
  const [selected, setSelected] = useState<string | null>(null);
  const [activeId, setActiveId] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const [editing, setEditing] = useState(false);
  // Mode déplacement : on choisit une bouteille rangée (moveSrc) puis un casier libre.
  const [moveMode, setMoveMode] = useState(false);
  const [moveSrc, setMoveSrc] = useState<string | null>(null);

  const cavesQ = useQuery({ queryKey: ["caves"], queryFn: () => caveClient.listCaves({}) });
  const caves = cavesQ.data?.caves ?? [];
  const caveId = activeId && caves.some((c) => c.id === activeId) ? activeId : caves[0]?.id;

  const layoutQ = useQuery({ queryKey: ["layout", caveId], queryFn: () => caveClient.getCaveLayout({ caveId: caveId! }), enabled: !!caveId });
  // Le sac n'est PAS lié à une cave : toutes les bouteilles non placées y sont
  // disponibles, depuis n'importe quelle cave, pour être rangées ici.
  const bottlesQ = useQuery({ queryKey: ["bottles", "all"], queryFn: () => bottleClient.listBottles({}), enabled: !!caveId });

  const place = useMutation({
    mutationFn: ({ bottleId, row, column }: { bottleId: string; row: number; column: number }) => caveClient.placeBottle({ caveId: caveId!, bottleId, row, column }),
    onSuccess: () => {
      setSelected(null);
      qc.invalidateQueries({ queryKey: ["layout", caveId] });
      qc.invalidateQueries({ queryKey: ["bottles"] });
    },
  });

  const move = useMutation({
    mutationFn: ({ bottleId, row, column }: { bottleId: string; row: number; column: number }) => caveClient.moveBottle({ caveId: caveId!, bottleId, row, column }),
    onSuccess: () => {
      setMoveSrc(null);
      qc.invalidateQueries({ queryKey: ["layout", caveId] });
      qc.invalidateQueries({ queryKey: ["bottles"] });
    },
  });

  const toggleMove = () => { setMoveMode((on) => !on); setMoveSrc(null); setSelected(null); };

  if (cavesQ.isLoading) return <Centered><Spinner size={22} /></Centered>;
  if (cavesQ.isError) return <Centered>Backend injoignable.</Centered>;

  if (!caveId) {
    return (
      <>
        <EmptyState
          icon={<Grid3x3 size={40} strokeWidth={1.4} />}
          title="Aucune cave"
          body="Créez votre première cave pour visualiser et ranger vos bouteilles en 2D."
          action={<Button onClick={() => setCreating(true)}><Plus size={17} /> Créer ma première cave</Button>}
        />
        {creating && <CaveFormSheet onClose={() => setCreating(false)} onSaved={(id) => setActiveId(id)} />}
      </>
    );
  }

  const cave = caves.find((c) => c.id === caveId);
  const slots = layoutQ.data?.layout?.slots ?? [];
  const bag = (bottlesQ.data?.bottles ?? []).filter((b) => !b.placed);
  const occupied = slots.filter((s) => s.occupied).length;

  // Casier : peut-on y déposer (place depuis le sac, ou cible d'un déplacement) ?
  const canDrop = (s: SlotView) => !s.occupied && (moveMode ? !!moveSrc : !!selected);
  const onSlot = (s: SlotView) => {
    if (moveMode) {
      if (s.occupied) setMoveSrc(s.bottleId === moveSrc ? null : s.bottleId);
      else if (moveSrc) move.mutate({ bottleId: moveSrc, row: s.row, column: s.column });
    } else if (canDrop(s)) {
      place.mutate({ bottleId: selected!, row: s.row, column: s.column });
    } else if (s.occupied) {
      onOpen(s.bottleId);
    }
  };

  // Casier réutilisé par les deux layouts ; `fixed` impose une taille (grille labellisée desktop).
  function Slot({ s, fixed }: { s: SlotView; fixed?: boolean }) {
    const isSrc = moveMode && s.occupied && s.bottleId === moveSrc;
    const drop = canDrop(s);
    const clickable = s.occupied || drop;
    return (
      <button
        disabled={!clickable}
        title={s.occupied ? s.label : slotLabel(s.row, s.column)}
        onClick={() => onSlot(s)}
        className={`grid place-items-center rounded-sm border transition active:scale-[.97] ${fixed ? "size-14" : "aspect-square"} ${
          drop ? "border-accent ring-[3px] ring-accent-soft" : isSrc ? "border-accent ring-[3px] ring-accent" : "border-border"
        } ${clickable ? "cursor-pointer" : "cursor-default"}`}
        style={{ background: s.occupied ? colorByWineColor(s.color) : "var(--surface-2)", opacity: isSrc ? 0.6 : 1 }}
      >
        <span className="font-mono text-[9px]" style={{ color: s.occupied ? "rgba(255,255,255,0.85)" : "var(--text-faint)" }}>
          {slotLabel(s.row, s.column)}
        </span>
      </button>
    );
  }

  const actions = (
    <div className="flex flex-wrap items-center gap-2">
      {caves.length > 1 && (
        <div className="min-w-[160px]">
          <Select value={caveId} onChange={(e) => setActiveId(e.target.value)}>
            {caves.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
          </Select>
        </div>
      )}
      <Button variant="ghost" className="px-3 py-2 text-sm" onClick={() => setEditing(true)}><Settings2 size={16} /> Grille</Button>
      <Button variant="ghost" className="px-3 py-2 text-sm" onClick={() => setCreating(true)}><Plus size={16} /> Cave</Button>
      <Button variant={moveMode ? "primary" : "ghost"} className="px-3 py-2 text-sm" onClick={toggleMove}><Move size={16} /> Déplacer</Button>
    </div>
  );

  const hint = selected
    ? "Choisissez un emplacement libre pour ranger la bouteille sélectionnée."
    : moveMode
      ? (moveSrc ? "Choisissez le nouvel emplacement (libre)." : "Touchez une bouteille rangée à déplacer.")
      : null;

  // Carte du sac (rail desktop / chips mobile partagent la sélection `selected`).
  const bagCard = (b: (typeof bag)[number]) => {
    const active = selected === b.id;
    return (
      <button
        key={b.id}
        onClick={() => setSelected(active ? null : b.id)}
        className={`flex w-full items-center gap-3 rounded-lg border bg-surface p-2.5 text-left transition active:scale-[.99] ${
          active ? "border-accent ring-[3px] ring-accent-soft" : "border-border hover:border-border-strong"
        }`}
      >
        <LabelPlaceholder type={b.wine?.wineType ?? WineType.STILL} color={b.wine?.color ?? WineColor.UNSPECIFIED} w={36} h={46} radius={8} />
        <div className="min-w-0 flex-1">
          <div className="truncate text-[14px] font-[560]">
            {b.wine?.displayName ?? "—"} <span className="tabular-nums font-mono text-[12px] text-muted">{b.vintage}</span>
          </div>
          {b.quantity > 1 && <div className="mt-0.5 text-[11.5px] text-muted">×{b.quantity}</div>}
          {b.maturity && <div className="mt-1.5"><StatusChip status={b.maturity.status} /></div>}
        </div>
        <Move size={16} className={active ? "text-accent" : "text-faint"} />
      </button>
    );
  };

  // ── Desktop : grille labellisée + rail de réception ───────────────────────
  if (desktop) {
    return (
      <div className="flex flex-col gap-[18px]">
        <PageHeader title={cave?.name ?? "Plan de cave"} subtitle="Cliquez un casier pour ouvrir la fiche · sélectionnez dans le rail pour ranger" action={<Legend />} />
        {actions}
        {hint && (
          <div className="rounded-md border border-accent-line bg-accent-soft px-[14px] py-2.5 text-[13.5px] text-accent animate-[floc-fade_.25s_ease]">{hint}</div>
        )}

        <div className="flex items-start gap-6">
          <div className="rounded-lg border border-border bg-surface p-6 shadow-sm">
            <div className="mb-4 flex items-center justify-between gap-4">
              <div>
                <div className="text-base font-[620] tracking-[-0.02em]">{cave?.name}</div>
                <div className="mt-0.5 font-mono text-xs text-faint">{cave?.rows}×{cave?.columns} · {occupied}/{slots.length} occupés</div>
              </div>
            </div>
            {/* en-têtes de colonnes (alignées sur la gouttière de la lettre de rangée) */}
            <div className="mb-[7px] ml-[22px] flex gap-2">
              {Array.from({ length: cave?.columns ?? 0 }).map((_, c) => (
                <span key={c} className="tabular-nums w-14 text-center font-mono text-[11px] text-faint">{c + 1}</span>
              ))}
            </div>
            <div className="flex flex-col gap-2">
              {Array.from({ length: cave?.rows ?? 0 }).map((_, r) => (
                <div key={r} className="flex items-center gap-2">
                  <span className="w-[14px] text-center font-mono text-[11.5px] text-faint">{String.fromCharCode(65 + r)}</span>
                  {Array.from({ length: cave?.columns ?? 0 }).map((_, c) => {
                    const s = slots.find((x) => x.row === r && x.column === c);
                    return s ? <Slot key={c} s={s} fixed /> : <span key={c} className="size-14" />;
                  })}
                </div>
              ))}
            </div>
          </div>

          <aside className="w-[320px] shrink-0">
            <div className="mb-3"><SectionHeader icon={<Archive size={16} />} title="Sac de réception" count={bag.length} /></div>
            {bag.length === 0 ? (
              <p className="m-0 text-[13.5px] text-faint">Tout est rangé.</p>
            ) : (
              <div className="flex flex-col gap-2.5">{bag.map(bagCard)}</div>
            )}
          </aside>
        </div>

        {creating && <CaveFormSheet onClose={() => setCreating(false)} onSaved={(id) => setActiveId(id)} />}
        {editing && cave && <CaveFormSheet cave={cave} onClose={() => setEditing(false)} />}
      </div>
    );
  }

  // ── Mobile : grille pleine largeur + sac en cartes empilées ───────────────
  return (
    <div className="flex flex-col gap-[18px]">
      <PageHeader title={cave?.name ?? "Plan"} subtitle={cave ? `${cave.rows} × ${cave.columns}` : ""} action={<Legend />} />
      {actions}
      {hint && (
        <div className="rounded-md border border-accent-line bg-accent-soft px-[14px] py-2.5 text-[13.5px] text-accent animate-[floc-fade_.25s_ease]">{hint}</div>
      )}

      <div className="grid gap-[7px]" style={{ gridTemplateColumns: `repeat(${cave?.columns ?? 1}, 1fr)` }}>
        {slots.map((s) => <Slot key={`${s.row}-${s.column}`} s={s} />)}
      </div>

      <section className="flex flex-col gap-2">
        <SectionHeader icon={<PackageOpen size={17} />} title="Sac de réception" count={bag.length} />
        {bag.length === 0 ? (
          <p className="m-0 text-[13.5px] text-faint">Toutes les bouteilles sont rangées.</p>
        ) : (
          <div className="flex flex-col gap-2.5">{bag.map(bagCard)}</div>
        )}
      </section>

      {creating && <CaveFormSheet onClose={() => setCreating(false)} onSaved={(id) => setActiveId(id)} />}
      {editing && cave && <CaveFormSheet cave={cave} onClose={() => setEditing(false)} />}
    </div>
  );
}

function Legend() {
  const items: [string, WineColor][] = [["Rouge", WineColor.RED], ["Blanc", WineColor.WHITE], ["Rosé", WineColor.ROSE]];
  return (
    <div className="flex items-center gap-3">
      {items.map(([label, c]) => (
        <span key={label} className="inline-flex items-center gap-[5px] text-xs text-muted">
          <span className="size-2.5 rounded-[3px]" style={{ background: colorByWineColor(c) }} /> {label}
        </span>
      ))}
    </div>
  );
}
