// Maths de la courbe d'apogée — réplique fidèle du moteur (Go/Python) pour le
// tracé client. Le backend renvoie le profil + la fenêtre ; le front reconstruit
// l'enveloppe de gaussiennes (max sur les pics, σ=0.28), comme apogee.go.

const SIGMA = 0.28;
export const TAIL_FRAC = 0.15;

export const PROFILE_PEAKS: Record<string, number[]> = {
  fast_aging: [0.15],
  early_bell: [0.35],
  standard_bell: [0.5],
  late_bell: [0.7],
  twin_peak: [0.2, 0.75],
};

export function peaksOf(profile: string): number[] {
  return PROFILE_PEAKS[profile] ?? PROFILE_PEAKS.standard_bell;
}

// maturityPct(u, profile) ∈ [0,1] : enveloppe de cloches gaussiennes centrées sur
// chaque pic, normalisée à 1.0 au pic. Définie pour tout u (y compris hors [0,1]).
export function maturityPctAt(u: number, profile: string): number {
  let best = 0;
  for (const p of peaksOf(profile)) {
    const v = Math.exp(-((u - p) * (u - p)) / (2 * SIGMA * SIGMA));
    if (v > best) best = v;
  }
  return best;
}
