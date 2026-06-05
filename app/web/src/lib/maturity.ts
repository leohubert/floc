import { MaturityStatus, WineColor, WineType } from "@gen/floc/std/v1/std_pb";

// Métadonnées des 5 paliers de maturité (couleurs = tokens --st-* du design).
export interface StatusMeta {
  label: string;
  cssVar: string; // variable de couleur de premier plan
  order: number; // progression temporelle (tri)
}

export const STATUS_META: Record<number, StatusMeta> = {
  [MaturityStatus.TO_KEEP]: { label: "À garder", cssVar: "--st-keep", order: 0 },
  [MaturityStatus.APPROACHING_PEAK]: { label: "Apogée proche", cssVar: "--st-near", order: 1 },
  [MaturityStatus.DRINK_NOW]: { label: "À boire maintenant", cssVar: "--st-now", order: 2 },
  [MaturityStatus.DRINK_SOON]: { label: "À boire vite", cssVar: "--st-soon", order: 3 },
  [MaturityStatus.PAST_PEAK]: { label: "Sur le déclin", cssVar: "--st-decline", order: 4 },
  [MaturityStatus.UNKNOWN]: { label: "Indéterminé", cssVar: "--text-faint", order: 5 },
};

export function statusMeta(s: MaturityStatus): StatusMeta {
  return STATUS_META[s] ?? STATUS_META[MaturityStatus.UNKNOWN];
}

// Ordre d'affichage des buckets du tableau de bord.
export const BUCKET_ORDER: MaturityStatus[] = [
  MaturityStatus.TO_KEEP,
  MaturityStatus.APPROACHING_PEAK,
  MaturityStatus.DRINK_NOW,
  MaturityStatus.DRINK_SOON,
  MaturityStatus.PAST_PEAK,
];

const TYPE_LABELS: Record<number, string> = {
  [WineType.STILL]: "Tranquille",
  [WineType.SPARKLING]: "Pétillant",
  [WineType.FORTIFIED]: "Muté",
  [WineType.SWEET]: "Doux",
  [WineType.ORANGE]: "Orange",
  [WineType.OTHER]: "Autre",
};
export const typeLabel = (t: WineType): string => TYPE_LABELS[t] ?? "Vin";

// Couleur de rendu d'un casier 2D (par couleur de vin, pétillant = ambré).
export function bottleColor(type: WineType, color: WineColor): string {
  if (type === WineType.SPARKLING) return "oklch(0.78 0.11 92)";
  switch (color) {
    case WineColor.RED: return "oklch(0.50 0.13 18)";
    case WineColor.WHITE: return "oklch(0.86 0.07 95)";
    case WineColor.ROSE: return "oklch(0.74 0.10 12)";
    case WineColor.ORANGE: return "oklch(0.70 0.12 60)";
    default: return "var(--text-faint)";
  }
}

export const slotLabel = (row: number, col: number): string =>
  `${String.fromCharCode(65 + row)}-${col + 1}`;
