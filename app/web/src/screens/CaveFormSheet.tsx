import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ConnectError } from "@connectrpc/connect";

import type { Cave } from "@gen/floc/cave/v1/cave_pb";
import { caveClient } from "@/lib/connect";
import { Labeled } from "@/components/layout";
import { Button, Field, Sheet, Spinner } from "@/components/ui";

const clamp = (n: number, lo: number, hi: number) => Math.max(lo, Math.min(hi, Number.isFinite(n) ? n : lo));

// Sheet réutilisable : création (cave absent) OU édition de grille (cave fourni).
export function CaveFormSheet({ cave, onClose, onSaved }: { cave?: Cave; onClose: () => void; onSaved?: (id: string) => void }) {
  const qc = useQueryClient();
  const editing = !!cave;
  const [name, setName] = useState(cave?.name ?? "");
  const [rows, setRows] = useState<number>(cave?.rows ?? 4);
  const [cols, setCols] = useState<number>(cave?.columns ?? 6);

  const [confirmDel, setConfirmDel] = useState(false);

  const save = useMutation({
    mutationFn: async (): Promise<string> => {
      const res = editing
        ? await caveClient.updateCave({ id: cave!.id, name: name.trim(), rows, columns: cols })
        : await caveClient.createCave({ name: name.trim(), rows, columns: cols });
      return res.cave?.id ?? "";
    },
    onSuccess: (id) => {
      qc.invalidateQueries({ queryKey: ["caves"] });
      qc.invalidateQueries({ queryKey: ["layout"] });
      if (id) onSaved?.(id);
      onClose();
    },
  });

  const del = useMutation({
    mutationFn: () => caveClient.deleteCave({ id: cave!.id }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["caves"] });
      qc.invalidateQueries({ queryKey: ["layout"] });
      qc.invalidateQueries({ queryKey: ["bottles"] }); // bouteilles renvoyées au sac
      onClose();
    },
  });

  const pRows = clamp(rows, 1, 12);
  const pCols = clamp(cols, 1, 12);
  const valid = name.trim().length > 0 && rows >= 1 && cols >= 1;

  return (
    <Sheet title={editing ? "Éditer la cave" : "Nouvelle cave"} onClose={onClose}>
      <div className="flex flex-col gap-4">
        <Labeled label="Nom *">
          <Field autoFocus placeholder="ex. Cellier principal" value={name} onChange={(e) => setName(e.target.value)} />
        </Labeled>
        <div className="grid grid-cols-2 gap-2">
          <Labeled label="Rangées *"><Field className="tabular-nums" type="number" min={1} max={26} value={rows} onChange={(e) => setRows(clamp(Number(e.target.value), 1, 26))} /></Labeled>
          <Labeled label="Colonnes *"><Field className="tabular-nums" type="number" min={1} max={26} value={cols} onChange={(e) => setCols(clamp(Number(e.target.value), 1, 26))} /></Labeled>
        </div>

        <div className="rounded-md border border-border bg-surface-2 p-3">
          <div className="mb-2 text-xs text-muted">{rows} × {cols} = {rows * cols} emplacements</div>
          <div className="grid gap-[3px]" style={{ gridTemplateColumns: `repeat(${pCols}, 1fr)` }}>
            {Array.from({ length: pRows * pCols }).map((_, i) => (
              <div key={i} className="aspect-square rounded-[3px] bg-surface-3" />
            ))}
          </div>
          {(rows > 12 || cols > 12) && <div className="mt-1.5 text-[11px] text-faint">Aperçu tronqué à 12 × 12.</div>}
        </div>

        <Button onClick={() => save.mutate()} disabled={!valid || save.isPending}>
          {save.isPending ? <Spinner size={16} /> : null} {editing ? "Enregistrer" : "Créer la cave"}
        </Button>

        {editing && (
          confirmDel ? (
            <div className="flex flex-col gap-2 rounded-md border border-st-decline/40 bg-surface-2 p-3">
              <p className="m-0 text-[12.5px] text-muted">Supprimer « {cave!.name} » ? Ses bouteilles seront renvoyées au sac de réception (non perdues).</p>
              {del.isError && <p className="m-0 text-[12px] text-st-decline">{ConnectError.from(del.error).message.replace(/^\[[^\]]+\]\s*/, "")}</p>}
              <div className="flex gap-2">
                <Button variant="ghost" onClick={() => setConfirmDel(false)} className="flex-1">Annuler</Button>
                <Button variant="ghost" onClick={() => del.mutate()} disabled={del.isPending} className="flex-1 text-st-decline">
                  {del.isPending ? <Spinner size={15} /> : null} Confirmer
                </Button>
              </div>
            </div>
          ) : (
            <Button variant="quiet" onClick={() => setConfirmDel(true)} className="text-st-decline">Supprimer la cave</Button>
          )
        )}
      </div>
    </Sheet>
  );
}
