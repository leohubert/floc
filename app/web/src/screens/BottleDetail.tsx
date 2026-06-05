import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Minus, PackageOpen, Pencil, Plus, Trash2, Wine } from "lucide-react";

import type { CellarBottle } from "@gen/floc/bottle/v1/bottle_pb";
import { BottleFormat } from "@gen/floc/bottle/v1/bottle_pb";
import { bottleClient, caveClient } from "@/lib/connect";
import { slotLabel } from "@/lib/maturity";
import { ApogeeCurve } from "@/components/ApogeeCurve";
import { WineDetail } from "@/screens/WineDetail";
import { ProvenanceBadge, StatusChip, TypePill } from "@/components/bits";
import { Labeled } from "@/components/layout";
import { Button, Card, Centered, Field, Select, SidePanel, Spinner } from "@/components/ui";

const FORMAT_LABELS: Record<number, string> = {
  [BottleFormat.HALF]: "37,5 cl",
  [BottleFormat.STANDARD]: "75 cl",
  [BottleFormat.MAGNUM]: "Magnum 1,5 L",
  [BottleFormat.JEROBOAM]: "Jéroboam 3 L",
  [BottleFormat.OTHER]: "Autre",
};

export function BottleDetail({ bottleId, today, onClose }: { bottleId: string; today: number; onClose: () => void }) {
  const qc = useQueryClient();
  const [count, setCount] = useState(1);
  const [editing, setEditing] = useState(false);
  const [showWine, setShowWine] = useState(false);
  const { data, isLoading } = useQuery({ queryKey: ["bottle", bottleId], queryFn: () => bottleClient.getBottle({ id: bottleId }) });

  const invalidate = () => {
    qc.invalidateQueries({ queryKey: ["bottles"] });
    qc.invalidateQueries({ queryKey: ["layout"] });
  };
  const open = useMutation({ mutationFn: () => bottleClient.openBottle({ id: bottleId, count }), onSuccess: () => { invalidate(); onClose(); } });
  const unplace = useMutation({ mutationFn: (caveId: string) => caveClient.unplaceBottle({ caveId, bottleId }), onSuccess: () => { invalidate(); qc.invalidateQueries({ queryKey: ["bottle", bottleId] }); } });
  const del = useMutation({ mutationFn: () => bottleClient.deleteBottle({ id: bottleId }), onSuccess: () => { invalidate(); onClose(); } });

  const b = data?.bottle;
  const w = b?.wine;

  return (
    <SidePanel title={editing ? "Éditer la bouteille" : (w?.displayName ?? "Bouteille")} onClose={onClose}>
      {isLoading || !b ? (
        <Centered><Spinner size={22} /></Centered>
      ) : editing ? (
        <BottleEdit bottle={b} onClose={() => setEditing(false)} />
      ) : (
        <div className="flex flex-col gap-4">
          <div className="flex items-start gap-3">
            {/* Vignette : photo scannée de l'exemplaire en priorité, sinon photo catalogue, sinon icône. */}
            {b.scanPhotoUrl || w?.photo?.url ? (
              <img src={b.scanPhotoUrl || w!.photo!.url} alt="" className="h-[68px] w-[52px] shrink-0 rounded-[10px] border border-border object-cover" />
            ) : (
              <div className="grid h-[68px] w-[52px] shrink-0 place-items-center rounded-[10px] border border-border bg-surface-2">
                <Wine size={22} className="text-faint" />
              </div>
            )}
            <div className="min-w-0 flex-1">
              <div className="flex flex-wrap items-center gap-2">
                {w && <TypePill type={w.wineType} />}
                {b.maturity && <StatusChip status={b.maturity.status} />}
              </div>
              <div className="mt-1.5 text-[13.5px] text-muted">{[w?.producer, w?.appellation || w?.region].filter(Boolean).join(" · ") || "—"}</div>
              {w?.grapes?.length ? <div className="mt-[3px] text-[12.5px] text-faint">{w.grapes.join(", ")}</div> : null}
              {b.wine?.wineId && (
                <button onClick={() => setShowWine(true)} className="mt-2 inline-flex items-center gap-1 text-[12.5px] font-[520] text-accent transition active:scale-95">
                  <Wine size={13} /> Fiche du vin
                </button>
              )}
            </div>
          </div>

          {b.maturity && <ApogeeCurve maturity={b.maturity} vintage={b.vintage} today={today} />}
          {b.maturity?.sourceDetail && (
            <div className="-mt-2.5 flex justify-end">
              <ProvenanceBadge source={b.maturity.sourceDetail} confidence={b.maturity.confidence} />
            </div>
          )}

          <div className="grid grid-cols-2 gap-2">
            <Stat label="Millésime" value={String(b.vintage)} />
            <Stat label="Format" value={FORMAT_LABELS[b.format] ?? "—"} />
            <Stat label="Quantité" value={`×${b.quantity}`} />
            <Stat label="Emplacement" value={b.placed ? slotLabel(b.row, b.column) : "Sac de réception"} />
          </div>

          <Card className="flex flex-col gap-2.5 p-[14px]">
            <div className="text-[13.5px] font-[580]">Ouvrir / retirer</div>
            <div className="flex items-center gap-3">
              <Stepper value={count} max={b.quantity} onChange={setCount} />
              <Button onClick={() => open.mutate()} disabled={open.isPending} className="flex-1">
                <PackageOpen size={17} /> Ouvrir {count > 1 ? `${count} bouteilles` : "1 bouteille"}
              </Button>
            </div>
          </Card>

          <div className="flex gap-2">
            <Button variant="ghost" onClick={() => setEditing(true)} className="flex-1">
              <Pencil size={16} /> Éditer
            </Button>
            {b.placed && (
              <Button variant="ghost" onClick={() => unplace.mutate(b.caveId)} disabled={unplace.isPending} className="flex-1">
                Renvoyer au sac
              </Button>
            )}
            <Button variant="ghost" onClick={() => del.mutate()} disabled={del.isPending} className="text-st-decline">
              <Trash2 size={16} /> Supprimer
            </Button>
          </div>

          {showWine && b.wine?.wineId && <WineDetail wineId={b.wine.wineId} onClose={() => setShowWine(false)} />}
        </div>
      )}
    </SidePanel>
  );
}

// BottleEdit : édition millésime/format/quantité + override d'apogée. La fenêtre
// d'override est en années absolues et n'est appliquée par le moteur que si les
// DEUX bornes sont renseignées (cf. service/maturity.go) ; vider une borne efface
// l'override. La note seule ne suffit pas à fixer une fenêtre.
function BottleEdit({ bottle, onClose }: { bottle: CellarBottle; onClose: () => void }) {
  const qc = useQueryClient();
  const [vintage, setVintage] = useState(bottle.vintage);
  const [format, setFormat] = useState<BottleFormat>(bottle.format);
  const [quantity, setQuantity] = useState(bottle.quantity);
  const ov = bottle.override?.window;
  const [from, setFrom] = useState(ov?.drinkFromYear != null ? String(ov.drinkFromYear) : "");
  const [to, setTo] = useState(ov?.drinkToYear != null ? String(ov.drinkToYear) : "");
  const [note, setNote] = useState(bottle.override?.note ?? "");

  const save = useMutation({
    mutationFn: () => {
      const both = from.trim() && to.trim();
      const override = both
        ? { window: { drinkFromYear: Number(from), drinkToYear: Number(to) }, note: note.trim() }
        : undefined; // borne manquante → pas d'override (efface l'existant)
      return bottleClient.updateBottle({ id: bottle.id, vintage, format, quantity, override });
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["bottle", bottle.id] });
      qc.invalidateQueries({ queryKey: ["bottles"] });
      qc.invalidateQueries({ queryKey: ["layout"] });
      onClose();
    },
  });

  return (
    <div className="flex flex-col gap-4">
      <div className="grid grid-cols-2 gap-2">
        <Labeled label="Millésime *"><Field className="tabular-nums" type="number" value={vintage} onChange={(e) => setVintage(Number(e.target.value))} /></Labeled>
        <Labeled label="Quantité *"><Field className="tabular-nums" type="number" min={1} value={quantity} onChange={(e) => setQuantity(Math.max(1, Number(e.target.value)))} /></Labeled>
        <Labeled label="Format *">
          <Select value={format} onChange={(e) => setFormat(Number(e.target.value))}>
            <option value={BottleFormat.HALF}>37,5 cl</option>
            <option value={BottleFormat.STANDARD}>75 cl</option>
            <option value={BottleFormat.MAGNUM}>Magnum 1,5 L</option>
            <option value={BottleFormat.JEROBOAM}>Jéroboam 3 L</option>
          </Select>
        </Labeled>
      </div>

      <Card className="flex flex-col gap-2.5 p-[14px]">
        <div className="text-[13.5px] font-[580]">Apogée — fenêtre manuelle</div>
        <p className="m-0 text-[11.5px] text-faint">Remplacez l'estimation du moteur. Renseignez les deux années pour l'activer ; videz-les pour revenir au calcul automatique.</p>
        <div className="grid grid-cols-2 gap-2">
          <Labeled label="À boire dès"><Field className="tabular-nums" type="number" placeholder="ex. 2026" value={from} onChange={(e) => setFrom(e.target.value)} /></Labeled>
          <Labeled label="Jusqu'à"><Field className="tabular-nums" type="number" placeholder="ex. 2034" value={to} onChange={(e) => setTo(e.target.value)} /></Labeled>
        </div>
        <Labeled label="Note (optionnel)"><Field placeholder="ex. conseil du caviste" value={note} onChange={(e) => setNote(e.target.value)} /></Labeled>
      </Card>

      <div className="flex gap-2">
        <Button variant="ghost" onClick={onClose}>Annuler</Button>
        <Button onClick={() => save.mutate()} disabled={save.isPending} className="flex-1">
          {save.isPending ? <Spinner size={16} /> : null} Enregistrer
        </Button>
      </div>
    </div>
  );
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <Card className="px-3 py-2.5">
      <div className="text-[11px] text-faint">{label}</div>
      <div className="tabular-nums mt-0.5 text-[15px] font-[580]">{value}</div>
    </Card>
  );
}

function Stepper({ value, max, onChange }: { value: number; max: number; onChange: (v: number) => void }) {
  const btn = "grid size-[34px] place-items-center rounded-[10px] border border-border-strong bg-surface text-text active:scale-95";
  return (
    <div className="flex items-center gap-2">
      <button className={btn} onClick={() => onChange(Math.max(1, value - 1))}><Minus size={16} /></button>
      <span className="tabular-nums w-[22px] text-center font-semibold">{value}</span>
      <button className={btn} onClick={() => onChange(Math.min(max, value + 1))}><Plus size={16} /></button>
    </div>
  );
}
