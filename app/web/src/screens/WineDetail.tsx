import { useQuery } from "@tanstack/react-query";
import { Wine } from "lucide-react";

import { syncClient } from "@/lib/connect";
import { typeLabel } from "@/lib/maturity";
import { TypePill } from "@/components/bits";
import { Centered, SidePanel, Spinner } from "@/components/ui";

// Fiche catalogue d'un vin (référence partagée) : identité + millésimes connus.
// Lecture seule, alimentée par SyncService.GetWine. Ouverte depuis une bouteille.
export function WineDetail({ wineId, onClose }: { wineId: string; onClose: () => void }) {
  const { data, isLoading, isError } = useQuery({
    queryKey: ["wine", wineId],
    queryFn: () => syncClient.getWine({ wineId }),
  });
  const w = data?.wine;
  const vintages = [...(data?.vintages ?? [])].sort((a, b) => b.vintage - a.vintage);

  const grapes = (w?.grapes ?? []).map((g) => g.name?.display).filter(Boolean).join(", ");
  const classif = (w?.classifications ?? []).map((c) => [c.scheme, c.rank].filter(Boolean).join(" ")).filter(Boolean).join(" · ");

  return (
    <SidePanel title="Fiche du vin" onClose={onClose}>
      {isLoading ? (
        <Centered><Spinner size={22} /></Centered>
      ) : isError || !w ? (
        <Centered>Vin introuvable dans le catalogue.</Centered>
      ) : (
        <div className="flex flex-col gap-4">
          <div>
            <h2 className="m-0 text-[19px] font-[680] tracking-[-0.02em]">{w.name?.display ?? "—"}</h2>
            {w.producer?.display && <div className="mt-0.5 text-sm text-muted">{w.producer.display}</div>}
            <div className="mt-2 flex flex-wrap items-center gap-2">
              <TypePill type={w.wineType} />
              {w.lwin && <span className="font-mono text-[11px] text-faint">LWIN {w.lwin}</span>}
            </div>
          </div>

          <div className="overflow-hidden rounded-lg border border-border bg-surface [&>*+*]:border-t [&>*+*]:border-border">
            <Row label="Appellation" value={w.appellation?.name?.display} />
            <Row label="Région" value={[w.region?.display, w.subregion?.display].filter(Boolean).join(" · ")} />
            <Row label="Pays" value={w.country} />
            <Row label="Type" value={typeLabel(w.wineType)} />
            <Row label="Cépage(s)" value={grapes} />
            <Row label="Classement" value={classif} />
          </div>

          <section className="flex flex-col gap-2">
            <h3 className="m-0 text-[13px] font-semibold uppercase tracking-[0.03em] text-muted">
              Millésimes connus {vintages.length > 0 && <span className="tabular-nums font-normal text-faint">· {vintages.length}</span>}
            </h3>
            {vintages.length === 0 ? (
              <p className="m-0 text-[13px] text-faint">Aucune donnée par millésime dans le catalogue. Le millésime d'une bouteille reste géré dans votre cave.</p>
            ) : (
              <div className="overflow-hidden rounded-lg border border-border bg-surface [&>*+*]:border-t [&>*+*]:border-border">
                {vintages.map((v) => {
                  const win = v.agingWindow?.window;
                  const window = win?.drinkFromYear && win?.drinkToYear ? `${win.drinkFromYear}–${win.drinkToYear}` : null;
                  return (
                    <div key={v.id || v.vintage} className="flex items-center gap-3 px-[14px] py-2.5">
                      <span className="tabular-nums w-12 text-[15px] font-[620]">{v.vintage}</span>
                      <div className="flex flex-1 flex-wrap items-center gap-x-3 gap-y-1 text-[12.5px] text-muted">
                        {window && <span className="inline-flex items-center gap-1.5"><Wine size={13} className="text-faint" /> apogée {window}</span>}
                        {v.vintageQuality?.score ? <span className="tabular-nums">qualité {v.vintageQuality.score}{v.vintageQuality.scale ? `/${v.vintageQuality.scale}` : ""}</span> : null}
                        {!window && !v.vintageQuality?.score && <span className="text-faint">—</span>}
                      </div>
                      {v.lwin11 && <span className="font-mono text-[10.5px] text-faint">{v.lwin11}</span>}
                    </div>
                  );
                })}
              </div>
            )}
          </section>
        </div>
      )}
    </SidePanel>
  );
}

function Row({ label, value }: { label: string; value?: string }) {
  if (!value) return null;
  return (
    <div className="flex items-baseline gap-3 px-[14px] py-2.5">
      <span className="w-[92px] shrink-0 text-[12.5px] text-faint">{label}</span>
      <span className="flex-1 text-[13.5px]">{value}</span>
    </div>
  );
}
