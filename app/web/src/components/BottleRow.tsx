import type { ReactNode } from "react";

import type { CellarBottle } from "@gen/floc/bottle/v1/bottle_pb";
import { slotLabel } from "@/lib/maturity";
import { ListRow } from "@/components/layout";
import { ProvenanceBadge, StatusDot, TypePill } from "@/components/bits";

// Ligne de bouteille réutilisable : pastille de statut + identité + sous-ligne
// (emplacement · provenance · quantité) + contenu de fin variable (trailing).
export function BottleRow({ bottle, onClick, trailing }: { bottle: CellarBottle; onClick?: () => void; trailing?: ReactNode }) {
  const w = bottle.wine;
  const mat = bottle.maturity;
  return (
    <ListRow onClick={onClick}>
      {mat && <StatusDot status={mat.status} />}
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-2">
          <span className="truncate text-[14.5px] font-[580]">{w?.displayName ?? "—"}</span>
          <span className="tabular-nums text-[13.5px] text-muted">{bottle.vintage}</span>
          {w && <TypePill type={w.wineType} />}
        </div>
        <div className="mt-[5px] flex items-center gap-2">
          <span className="font-mono text-[11px] text-faint">
            {bottle.placed ? slotLabel(bottle.row, bottle.column) : "sac de réception"}
          </span>
          {mat?.sourceDetail && <ProvenanceBadge source={mat.sourceDetail} confidence={mat.confidence} />}
          {bottle.quantity > 1 && <span className="tabular-nums text-[11px] text-faint">×{bottle.quantity}</span>}
        </div>
      </div>
      {trailing}
    </ListRow>
  );
}
