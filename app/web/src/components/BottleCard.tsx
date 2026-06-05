import { MapPin } from "lucide-react";

import type { CellarBottle } from "@gen/floc/bottle/v1/bottle_pb";
import { WineColor, WineType } from "@gen/floc/std/v1/std_pb";
import { slotLabel } from "@/lib/maturity";
import { LabelPlaceholder, MaturityMeter, StatusChip } from "@/components/bits";

// Carte bouteille (grille desktop) : vignette + identité + jauge + statut + emplacement.
export function BottleCard({ bottle, onClick }: { bottle: CellarBottle; onClick: () => void }) {
  const w = bottle.wine;
  const mat = bottle.maturity;
  const loc = bottle.placed ? slotLabel(bottle.row, bottle.column) : "Sac";
  const photo = bottle.scanPhotoUrl || w?.photo?.url;
  return (
    <button
      onClick={onClick}
      className="flex gap-3 rounded-lg border border-border bg-surface p-3.5 text-left shadow-sm transition hover:border-border-strong active:scale-[.99]"
    >
      {photo ? (
        <img src={photo} alt="" className="h-16 w-12 shrink-0 rounded-[9px] border border-border object-cover" />
      ) : (
        <LabelPlaceholder type={w?.wineType ?? WineType.STILL} color={w?.color ?? WineColor.UNSPECIFIED} w={48} h={64} radius={9} />
      )}
      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex items-baseline justify-between gap-2">
          <span className="truncate text-[15px] font-[580] tracking-[-0.015em]">{w?.displayName ?? "—"}</span>
          <span className="tabular-nums shrink-0 font-mono text-[13px] text-muted">{bottle.vintage}</span>
        </div>
        <div className="mt-px truncate text-[12.5px] text-muted">{w?.producer || "—"}</div>
        {mat && (
          <div className="my-2.5">
            <MaturityMeter pct={mat.maturityPct} status={mat.status} />
          </div>
        )}
        <div className="mt-auto flex items-center justify-between gap-1.5">
          {mat && <StatusChip status={mat.status} />}
          <span className="inline-flex items-center gap-1 text-[11.5px] text-faint">
            <MapPin size={12} strokeWidth={1.8} />
            {loc}
            {bottle.quantity > 1 ? ` · ×${bottle.quantity}` : ""}
          </span>
        </div>
      </div>
    </button>
  );
}
