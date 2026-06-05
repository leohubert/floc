import { useId } from "react";

import type { MaturityStatus, WineColor, WineType } from "@gen/floc/std/v1/std_pb";
import { bottleColor, statusMeta, typeLabel } from "@/lib/maturity";

// La couleur d'un palier est dynamique (runtime) → portée par style inline via la
// variable CSS du token ; la mise en page reste en utilities Tailwind.
export function StatusDot({ status, size = 9 }: { status: MaturityStatus; size?: number }) {
  const m = statusMeta(status);
  return <span className="inline-block shrink-0 rounded-full" style={{ width: size, height: size, background: `var(${m.cssVar})` }} />;
}

export function StatusChip({ status }: { status: MaturityStatus }) {
  const m = statusMeta(status);
  return (
    <span
      className="inline-flex items-center gap-1.5 rounded-full px-[9px] py-1 text-[12.5px] font-[560]"
      style={{ color: `var(${m.cssVar})`, background: `color-mix(in oklch, var(${m.cssVar}) 14%, var(--surface))` }}
    >
      <StatusDot status={status} size={7} />
      {m.label}
    </span>
  );
}

export function TypePill({ type }: { type: WineType }) {
  return (
    <span className="inline-flex items-center rounded-full border border-border bg-surface-2 px-2 py-0.5 text-[11.5px] font-[560] text-muted">
      {typeLabel(type)}
    </span>
  );
}

// Vignette d'étiquette : rayures discrètes teintées par couleur de vin + mini-bouteille.
// Tient lieu de visuel quand aucune photo (scannée ou catalogue) n'est disponible.
export function LabelPlaceholder({
  type,
  color,
  w = 56,
  h = 72,
  radius = 10,
  caption,
}: {
  type: WineType;
  color: WineColor;
  w?: number;
  h?: number;
  radius?: number;
  caption?: string;
}) {
  const tint = bottleColor(type, color);
  const pid = useId().replace(/:/g, "");
  return (
    <div
      className="relative shrink-0 overflow-hidden border border-border bg-surface-2"
      style={{ width: w, height: h, borderRadius: radius }}
    >
      <svg width="100%" height="100%" viewBox={`0 0 ${w} ${h}`} preserveAspectRatio="none" className="absolute inset-0">
        <defs>
          <pattern id={pid} width="7" height="7" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
            <rect width="7" height="7" fill={tint} fillOpacity="0.10" />
            <line x1="0" y1="0" x2="0" y2="7" stroke={tint} strokeOpacity="0.20" strokeWidth="2.5" />
          </pattern>
        </defs>
        <rect width={w} height={h} fill={`url(#${pid})`} />
      </svg>
      <div className="absolute inset-0 grid place-items-center">
        <span
          className="opacity-85"
          style={{
            width: 18,
            height: 26,
            borderRadius: "3px 3px 5px 5px",
            background: tint,
            boxShadow: `inset 0 -7px 0 color-mix(in oklch, ${tint} 60%, black)`,
          }}
        />
      </div>
      {caption && (
        <span className="absolute inset-x-0 bottom-[3px] text-center font-mono text-[8px] text-faint">{caption}</span>
      )}
    </div>
  );
}

export function MaturityMeter({ pct, status, height = 6 }: { pct: number; status: MaturityStatus; height?: number }) {
  const m = statusMeta(status);
  const clamped = Math.max(0, Math.min(100, pct));
  return (
    <div className="w-full overflow-hidden rounded-full bg-surface-3" style={{ height }}>
      <div className="h-full rounded-full transition-[width] duration-300" style={{ width: `${clamped}%`, background: `var(${m.cssVar})` }} />
    </div>
  );
}

const CONF_LABELS: Record<number, string> = { 1: "officiel", 2: "élevé", 3: "moyen", 4: "faible", 5: "inféré" };

export function ProvenanceBadge({ source, confidence }: { source: string; confidence: number }) {
  const pretty = source.replace("reference:", "réf. ").replace("region+grape", "région+cépage").replace("external", "API");
  const conf = CONF_LABELS[confidence];
  return (
    <span className="font-mono text-[11px] text-faint">
      {pretty}
      {conf ? ` · ${conf}` : ""}
    </span>
  );
}
