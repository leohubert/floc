import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Search, Wine } from "lucide-react";

import { WineType } from "@gen/floc/std/v1/std_pb";
import { bottleClient } from "@/lib/connect";
import { BUCKET_ORDER, statusMeta, typeLabel } from "@/lib/maturity";
import { BottleRow } from "@/components/BottleRow";
import { ListCard, PageHeader } from "@/components/layout";
import { Centered, EmptyState, Field, Select, Spinner } from "@/components/ui";

// Cellier : inventaire complet, recherche libre + filtres type/maturité.
// Couvre le JTBD « retrouver une bouteille ». Filtrage client (cave perso = petit volume).
export function Cellier({ onOpen }: { onOpen: (id: string) => void }) {
  const [q, setQ] = useState("");
  const [type, setType] = useState(-1); // -1 = tous
  const [status, setStatus] = useState(-1);

  const bottlesQ = useQuery({ queryKey: ["bottles"], queryFn: () => bottleClient.listBottles({}) });
  if (bottlesQ.isLoading) return <Centered><Spinner size={22} /></Centered>;
  if (bottlesQ.isError) return <Centered>Backend injoignable.</Centered>;

  const all = bottlesQ.data?.bottles ?? [];
  const needle = q.trim().toLowerCase();
  const filtered = all.filter((b) => {
    if (type >= 0 && b.wine?.wineType !== type) return false;
    if (status >= 0 && b.maturity?.status !== status) return false;
    if (needle) {
      const hay = [b.wine?.displayName, b.wine?.producer, b.wine?.appellation, b.wine?.region].filter(Boolean).join(" ").toLowerCase();
      if (!hay.includes(needle)) return false;
    }
    return true;
  });
  const total = filtered.reduce((n, b) => n + b.quantity, 0);

  return (
    <div className="flex flex-col gap-4">
      <PageHeader title="Cellier" subtitle={`${total} bouteille${total > 1 ? "s" : ""}`} />

      <div className="flex flex-col gap-2">
        <div className="relative">
          <Search size={17} className="absolute left-3 top-[13px] text-faint" />
          <Field placeholder="Rechercher (nom, domaine, appellation, région)…" value={q} onChange={(e) => setQ(e.target.value)} className="pl-9" />
        </div>
        <div className="grid grid-cols-2 gap-2">
          <Select value={type} onChange={(e) => setType(Number(e.target.value))}>
            <option value={-1}>Tous les types</option>
            {[WineType.STILL, WineType.SPARKLING, WineType.SWEET, WineType.FORTIFIED, WineType.ORANGE].map((t) => (
              <option key={t} value={t}>{typeLabel(t)}</option>
            ))}
          </Select>
          <Select value={status} onChange={(e) => setStatus(Number(e.target.value))}>
            <option value={-1}>Toute maturité</option>
            {BUCKET_ORDER.map((s) => <option key={s} value={s}>{statusMeta(s).label}</option>)}
          </Select>
        </div>
      </div>

      {filtered.length === 0 ? (
        <EmptyState
          icon={<Wine size={40} strokeWidth={1.4} />}
          title={all.length === 0 ? "Cellier vide" : "Aucun résultat"}
          body={all.length === 0 ? "Ajoutez des bouteilles pour les retrouver ici." : "Aucune bouteille ne correspond à ces filtres."}
        />
      ) : (
        <ListCard>
          {filtered.map((b) => (
            <BottleRow
              key={b.id}
              bottle={b}
              onClick={() => onOpen(b.id)}
              trailing={b.maturity ? <span className="tabular-nums text-xs text-muted">{Math.round(b.maturity.maturityPct)}%</span> : undefined}
            />
          ))}
        </ListCard>
      )}
    </div>
  );
}
