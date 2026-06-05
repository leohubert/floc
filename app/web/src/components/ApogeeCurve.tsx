import type { Maturity } from "@gen/floc/bottle/v1/bottle_pb";
import { MaturityStatus } from "@gen/floc/std/v1/std_pb";
import { maturityPctAt, peaksOf, TAIL_FRAC } from "@/lib/apogeeCurve";
import { statusMeta } from "@/lib/maturity";

// Courbe d'apogée : enveloppe non-linéaire + bande de fenêtre de garde + curseur
// "aujourd'hui". Tracé responsive (viewBox, largeur 100 %).
export function ApogeeCurve({ maturity, vintage, today }: { maturity: Maturity; vintage: number; today: number }) {
  const win = maturity.window;
  if (maturity.status === MaturityStatus.UNKNOWN || !win?.drinkFromYear || !win?.drinkToYear) {
    return (
      <div className="grid h-[150px] place-items-center rounded-lg border border-border bg-surface text-faint shadow-sm">
        <span className="font-mono text-[13px]">UNKNOWN · aucune estimation</span>
      </div>
    );
  }

  const from = win.drinkFromYear - vintage;
  const to = win.drinkToYear - vintage;
  const span = Math.max(1, to - from);
  const age = today - vintage;
  const profile = maturity.profile || "standard_bell";
  const peaks = peaksOf(profile);
  const firstPeak = Math.min(...peaks);
  const tail = 1 - TAIL_FRAC;
  const meta = statusMeta(maturity.status);
  const col = `var(${meta.cssVar})`;

  const W = 360, H = 184, padX = 14, padTop = 26, padBot = 34;
  const uMin = -0.35, uMax = 1.38;
  const xOf = (u: number) => padX + ((u - uMin) / (uMax - uMin)) * (W - 2 * padX);
  const yOf = (v: number) => padTop + (1 - v) * (H - padTop - padBot);
  const yr = (u: number) => vintage + from + u * span;

  const N = 90;
  const pts: [number, number][] = [];
  for (let i = 0; i <= N; i++) {
    const u = uMin + (i / N) * (uMax - uMin);
    pts.push([xOf(u), yOf(maturityPctAt(u, profile))]);
  }
  const linePath = pts.map((p, i) => (i ? "L" : "M") + p[0].toFixed(1) + " " + p[1].toFixed(1)).join(" ");
  const areaPath = `${linePath} L${xOf(uMax).toFixed(1)} ${yOf(0)} L${xOf(uMin).toFixed(1)} ${yOf(0)} Z`;

  const uToday = (age - from) / span;
  const uTodayC = Math.max(uMin + 0.01, Math.min(uMax - 0.01, uToday));
  const xToday = xOf(uTodayC);
  const yToday = yOf(maturityPctAt(Math.max(0, Math.min(1, uToday)), profile));
  const pctNow = uToday < 0 ? 0 : Math.round(maturity.maturityPct);

  const g = (u: number) => `${(((u - uMin) / (uMax - uMin)) * 100).toFixed(1)}%`;
  const gid = "ag";

  return (
    <div className="overflow-hidden rounded-lg border border-border bg-surface px-3 pb-2 pt-3.5 shadow-sm">
      <svg width="100%" viewBox={`0 0 ${W} ${H}`} style={{ display: "block", overflow: "visible" }}>
        <defs>
          <linearGradient id={`${gid}f`} x1="0" y1="0" x2="1" y2="0">
            <stop offset={g(uMin)} stopColor="var(--st-keep)" stopOpacity="0.32" />
            <stop offset={g(0)} stopColor="var(--st-near)" stopOpacity="0.42" />
            <stop offset={g(firstPeak)} stopColor="var(--st-now)" stopOpacity="0.5" />
            <stop offset={g(tail)} stopColor="var(--st-now)" stopOpacity="0.5" />
            <stop offset={g(1)} stopColor="var(--st-soon)" stopOpacity="0.42" />
            <stop offset={g(uMax)} stopColor="var(--st-decline)" stopOpacity="0.3" />
          </linearGradient>
          <linearGradient id={`${gid}s`} x1="0" y1="0" x2="1" y2="0">
            <stop offset={g(0)} stopColor="var(--st-near)" />
            <stop offset={g(firstPeak)} stopColor="var(--st-now)" />
            <stop offset={g(tail)} stopColor="var(--st-now)" />
            <stop offset={g(1)} stopColor="var(--st-soon)" />
            <stop offset={g(uMax)} stopColor="var(--st-decline)" />
          </linearGradient>
        </defs>

        <rect x={xOf(0)} y={padTop - 8} width={xOf(1) - xOf(0)} height={H - padTop - padBot + 8} rx="6" fill="var(--accent-soft)" opacity="0.55" />

        {[0, 1].map((u) => (
          <line key={u} x1={xOf(u)} y1={padTop - 8} x2={xOf(u)} y2={H - padBot} strokeDasharray="3 3" stroke="var(--border-strong)" strokeWidth="1" />
        ))}

        <path d={areaPath} fill={`url(#${gid}f)`} />
        <path d={linePath} fill="none" stroke={`url(#${gid}s)`} strokeWidth="2.5" strokeLinecap="round" />

        {peaks.map((p, i) => (
          <g key={i}>
            <line x1={xOf(p)} y1={yOf(maturityPctAt(p, profile))} x2={xOf(p)} y2={H - padBot} strokeDasharray="2 3" stroke="var(--st-now)" strokeWidth="1" opacity="0.45" />
            <circle cx={xOf(p)} cy={yOf(maturityPctAt(p, profile))} r="2.6" fill="var(--st-now)" opacity="0.7" />
          </g>
        ))}

        <line x1={xToday} y1={padTop - 14} x2={xToday} y2={H - padBot} stroke={col} strokeWidth="2" />
        <circle cx={xToday} cy={yToday} r="5.5" fill={col} stroke="var(--surface)" strokeWidth="2.5" />

        {[0, 1].map((u) => (
          <text key={u} x={xOf(u)} y={H - padBot + 16} textAnchor="middle" style={{ fontFamily: "var(--font-mono)", fontSize: 10.5, fill: "var(--text-muted)" }}>
            {Math.round(yr(u))}
          </text>
        ))}
        <text x={xToday} y={padTop - 19} textAnchor="middle" style={{ fontFamily: "var(--font-mono)", fontSize: 10, fontWeight: 600, fill: col }}>
          {Math.round(yr(uTodayC))}
        </text>
      </svg>

      <div className="flex items-center justify-between px-1 pb-1 pt-0.5">
        <span className="font-mono text-[11px] text-faint">profil {profile}</span>
        <div className="text-right">
          <span className="tabular-nums text-[19px] font-[640] tracking-[-0.02em]" style={{ color: col }}>{pctNow}%</span>
          <span className="ml-1 text-[11px] text-faint">maturité</span>
        </div>
      </div>
    </div>
  );
}
