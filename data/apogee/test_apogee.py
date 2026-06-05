"""
Harnais de validation du moteur d'apogee (executable : python3 test_apogee.py).

Prouve les 4 garanties produit :
  1. Jamais UNKNOWN  - panel varie, dont vins obscurs sans appellation connue.
  2. Monotonie       - le statut progresse correctement avec l'annee, sans retour arriere.
  3. Non-linearite   - maturite ~100 % au(x) pic(s) ; pic PAS a 50 % pour late/twin.
  4. Cascade         - appellation connue => regle 'appellation', pas le fallback 'type'.

Fail loud : la moindre assertion qui casse arrete le run.
"""

import sys

from apogee import (
    A_GARDER, APOGEE_PROCHE, A_BOIRE_MAINTENANT, A_BOIRE_VITE, SUR_LE_DECLIN, UNKNOWN,
    STATUS_ORDER, PROFILE_PEAKS, LEAD_YEARS, TAIL_FRAC,
    Bottle, Override, ApiEnrichment,
    load_default_table, maturity, resolve_window, maturity_pct,
)

PASS = 0
FAIL = 0
LOG = []


def check(cond, msg):
    global PASS, FAIL
    if cond:
        PASS += 1
        LOG.append("  PASS  " + msg)
    else:
        FAIL += 1
        LOG.append("  FAIL  " + msg)


def section(title):
    LOG.append("")
    LOG.append("== " + title + " ==")


TABLE = load_default_table()


# --------------------------------------------------------------------------
# 1. Garantie "jamais UNKNOWN"
# --------------------------------------------------------------------------

def test_never_unknown():
    section("1. Jamais UNKNOWN (promesse produit centrale)")
    panel = [
        # Vins normaux avec appellation
        Bottle(2015, "rouge", grape="pinot_noir", region="bourgogne",
               appellation="gevrey_chambertin", label="Gevrey-Chambertin 2015"),
        Bottle(2018, "rouge", grape="cabernet_sauvignon", region="bordeaux",
               appellation="medoc_cru_classe", label="Medoc cru classe 2018"),
        # Cepage connu, pas d'appellation
        Bottle(2020, "rouge", grape="gamay", label="Gamay generique 2020"),
        Bottle(2019, "blanc_sec", grape="riesling", label="Riesling 2019"),
        # Region+cepage
        Bottle(2017, "rouge", grape="syrah", region="rhone_nord", label="Rhone Nord syrah 2017"),
        # VINS OBSCURS : aucune appellation/cepage/region connus -> fallback type pur
        Bottle(2021, "rouge", label="Rouge inconnu de garage 2021"),
        Bottle(2022, "blanc_sec", label="Blanc obscur sans cepage 2022"),
        Bottle(2023, "rose", label="Rose de producteur inconnu 2023"),
        Bottle(2020, "petillant", label="Petillant artisanal 2020"),
        Bottle(2016, "doux", label="Liquoreux mysterieux 2016"),
        # Cepage totalement inconnu de la table -> retombe sur le type
        Bottle(2018, "rouge", grape="cepage_imaginaire_xyz",
               region="region_imaginaire", label="Cepage inexistant 2018"),
        # Appellation inconnue -> retombe sur type
        Bottle(2015, "rouge", appellation="appellation_inexistante",
               label="Appellation bidon 2015"),
    ]
    today = 2026
    for b in panel:
        m = maturity(b, today, TABLE)
        check(m.status != UNKNOWN,
              f"{b.label}: statut={m.status} src={m.provenance.source} (non-UNKNOWN)")
        check(m.provenance.drink_from is not None,
              f"{b.label}: fenetre resolue [{m.provenance.drink_from},{m.provenance.drink_to}]")


# --------------------------------------------------------------------------
# 2. Monotonie / coherence dans le temps
# --------------------------------------------------------------------------

def test_monotonicity():
    section("2. Monotonie du statut dans le temps")
    # Bordeaux cru classe : fenetre [8,30], late_bell. Vintage 2000.
    b = Bottle(2000, "rouge", grape="cabernet_sauvignon", region="bordeaux",
               appellation="medoc_cru_classe", label="Medoc cru classe 2000")
    w = resolve_window(b, TABLE)
    LOG.append(f"  (fenetre {w.source} [{w.drink_from},{w.drink_to}] profil={w.profile})")

    prev_rank = -1
    seen = []
    transitions = []
    for year in range(2000, 2045):
        m = maturity(b, year, TABLE)
        rank = STATUS_ORDER[m.status]
        check(rank >= prev_rank,
              f"annee {year} (age {year-2000}): {m.status} ne recule pas (rank {rank} >= {prev_rank})")
        if not seen or seen[-1] != m.status:
            transitions.append((year, m.status))
        seen.append(m.status)
        prev_rank = rank

    LOG.append("  transitions: " + " -> ".join(f"{y}:{s}" for y, s in transitions))
    # On doit voir la sequence complete passer par chaque statut.
    statuses_hit = set(seen)
    for expected in (A_GARDER, APOGEE_PROCHE, A_BOIRE_MAINTENANT, A_BOIRE_VITE, SUR_LE_DECLIN):
        check(expected in statuses_hit, f"sequence traverse le statut {expected}")


# --------------------------------------------------------------------------
# 3. Non-linearite des courbes
# --------------------------------------------------------------------------

def test_nonlinearity():
    section("3. Non-linearite : pic ~100 %, pas a 50 % pour late/twin")
    for profile, peaks in PROFILE_PEAKS.items():
        # 3a. maturite ~100 % a chaque pic
        for p in peaks:
            mp = maturity_pct(p, profile)
            check(abs(mp - 1.0) < 1e-9,
                  f"{profile}: maturite={mp:.4f} ~ 100% au pic {p}")
        # 3b. la maturite au pic est >= a celle aux extremites
        edge_lo = maturity_pct(0.0, profile)
        edge_hi = maturity_pct(1.0, profile)
        peak_val = max(maturity_pct(p, profile) for p in peaks)
        check(peak_val > edge_lo and peak_val > edge_hi,
              f"{profile}: pic({peak_val:.3f}) > bords ({edge_lo:.3f}, {edge_hi:.3f})")

    # 3c. late_bell : le pic n'est PAS a 50 %
    mp_mid_late = maturity_pct(0.5, "late_bell")
    check(mp_mid_late < 1.0 - 1e-6,
          f"late_bell: a windowUsed=0.5 maturite={mp_mid_late:.3f} < 100% (pic decale a 0.70)")
    check(PROFILE_PEAKS["late_bell"] == [0.70], "late_bell: pic configure a 0.70 (pas 0.50)")

    # 3d. twin_peak : deux sommets a 100 %, creux entre les deux
    p1, p2 = PROFILE_PEAKS["twin_peak"]
    trough = maturity_pct((p1 + p2) / 2.0, "twin_peak")
    check(maturity_pct(p1, "twin_peak") == 1.0 and maturity_pct(p2, "twin_peak") == 1.0,
          "twin_peak: deux sommets a 100%")
    check(trough < 1.0 - 1e-3,
          f"twin_peak: creux entre pics maturite={trough:.3f} < 100%")
    mp_mid_twin = maturity_pct(0.5, "twin_peak")
    check(mp_mid_twin < 1.0 - 1e-6,
          f"twin_peak: a windowUsed=0.5 maturite={mp_mid_twin:.3f} < 100%")

    # 3e. coherence du calcul complet (maturity) au pic d'un late_bell reel
    # Hermitage [8,30] late_bell, pic a 0.70 -> age = 8 + 0.70*22 = 23.4 -> annee 23
    b = Bottle(2000, "rouge", grape="syrah", region="rhone_nord",
               appellation="hermitage", label="Hermitage 2000")
    w = resolve_window(b, TABLE)
    peak_age = w.drink_from + 0.70 * (w.drink_to - w.drink_from)
    m = maturity(b, 2000 + round(peak_age), TABLE)
    check(m.maturity_pct is not None and m.maturity_pct > 0.95,
          f"Hermitage au pic (age~{peak_age:.1f}): maturite={m.maturity_pct:.3f} > 0.95")


# --------------------------------------------------------------------------
# 4. Cascade de specificite
# --------------------------------------------------------------------------

def test_cascade():
    section("4. Cascade de specificite (appellation > region+grape > grape > type)")

    # 4a. Appellation connue -> regle 'appellation', PAS 'type'.
    b = Bottle(2015, "rouge", grape="pinot_noir", region="bourgogne",
               appellation="gevrey_chambertin", label="Gevrey 2015")
    w = resolve_window(b, TABLE)
    check(w.source == "reference:appellation",
          f"Gevrey: source={w.source} (attendu reference:appellation)")
    check((w.drink_from, w.drink_to) == (6, 18),
          f"Gevrey: fenetre [{w.drink_from},{w.drink_to}] (attendu [6,18], la regle appellation)")

    # 4b. Pas d'appellation mais region+grape -> regle 'region+grape', pas 'grape' ni 'type'.
    b2 = Bottle(2015, "rouge", grape="syrah", region="rhone_nord", label="Rhone Nord 2015")
    w2 = resolve_window(b2, TABLE)
    check(w2.source == "reference:region+grape",
          f"Rhone Nord syrah: source={w2.source} (attendu reference:region+grape)")
    check((w2.drink_from, w2.drink_to) == (5, 18),
          f"Rhone Nord syrah: fenetre [{w2.drink_from},{w2.drink_to}] (attendu [5,18])")

    # 4c. Cepage connu seul -> regle 'grape', pas 'type'.
    b3 = Bottle(2020, "rouge", grape="gamay", label="Gamay 2020")
    w3 = resolve_window(b3, TABLE)
    check(w3.source == "reference:grape",
          f"Gamay: source={w3.source} (attendu reference:grape)")

    # 4d. Rien de connu -> fallback 'type'.
    b4 = Bottle(2021, "rouge", label="Rouge inconnu 2021")
    w4 = resolve_window(b4, TABLE)
    check(w4.source == "reference:type",
          f"Rouge inconnu: source={w4.source} (attendu reference:type)")

    # 4e. Override > tout.
    b5 = Bottle(2015, "rouge", appellation="gevrey_chambertin",
                user_override=Override(10, 25, "late_bell"), label="Gevrey override")
    w5 = resolve_window(b5, TABLE)
    check(w5.source == "override" and (w5.drink_from, w5.drink_to) == (10, 25),
          f"Override: source={w5.source} fenetre [{w5.drink_from},{w5.drink_to}]")

    # 4f. API externe > table (mais < override).
    api = ApiEnrichment(enabled=True, data={("gevrey_chambertin", 2015): (2021, 2038)})
    b6 = Bottle(2015, "rouge", appellation="gevrey_chambertin", label="Gevrey API")
    w6 = resolve_window(b6, TABLE, api=api)
    check(w6.source == "external" and (w6.drink_from, w6.drink_to) == (6, 23),
          f"API externe: source={w6.source} fenetre [{w6.drink_from},{w6.drink_to}] (2021-2015, 2038-2015)")


# --------------------------------------------------------------------------
# 5. Cas limites reveles par le POC
# --------------------------------------------------------------------------

def test_edge_cases():
    section("5. Cas limites (drink_from==drink_to, millesime futur, fenetre 1 an)")

    # 5a. Fenetre degeneree drink_from == drink_to (override a fenetre nulle).
    b = Bottle(2020, "rouge", user_override=Override(5, 5), label="Fenetre point")
    m_before = maturity(b, 2023, TABLE)   # age 3 < 5
    m_at = maturity(b, 2025, TABLE)       # age 5
    m_after = maturity(b, 2027, TABLE)    # age 7 > 5
    check(m_before.status in (A_GARDER, APOGEE_PROCHE),
          f"fenetre point avant: {m_before.status} (pas de division par zero)")
    check(m_at.status == A_BOIRE_MAINTENANT and m_at.maturity_pct == 1.0,
          f"fenetre point pile: {m_at.status} maturite={m_at.maturity_pct}")
    check(m_after.status == SUR_LE_DECLIN,
          f"fenetre point apres: {m_after.status}")

    # 5b. Millesime futur (age negatif) : a garder, maturite 0, jamais d'erreur.
    b2 = Bottle(2030, "rouge", grape="cabernet_sauvignon",
                appellation="medoc_cru_classe", label="Millesime futur 2030")
    m2 = maturity(b2, 2026, TABLE)  # age = -4
    check(m2.status == A_GARDER and m2.maturity_pct == 0.0,
          f"millesime futur: {m2.status} maturite={m2.maturity_pct}")

    # 5c. Fenetre d'1 an (drink_to - drink_from == 1).
    b3 = Bottle(2024, "rose", user_override=Override(0, 1, "fast_aging"), label="Fenetre 1 an")
    m_lo = maturity(b3, 2024, TABLE)   # age 0, windowUsed 0
    m_hi = maturity(b3, 2025, TABLE)   # age 1, windowUsed 1.0 -> tail
    check(m_lo.window_used == 0.0 and m_hi.window_used == 1.0,
          f"fenetre 1 an: windowUsed {m_lo.window_used} -> {m_hi.window_used}")
    check(m_hi.status == A_BOIRE_VITE,
          f"fenetre 1 an a la fin: {m_hi.status} (dernier 15% = a boire vite)")


# --------------------------------------------------------------------------
# Runner
# --------------------------------------------------------------------------

def main():
    test_never_unknown()
    test_monotonicity()
    test_nonlinearity()
    test_cascade()
    test_edge_cases()

    print("\n".join(LOG))
    print("")
    print(f"RESULTAT : {PASS} passes, {FAIL} echecs sur {PASS + FAIL} assertions.")
    if FAIL:
        print("FAIL LOUD : des assertions ont echoue.")
        sys.exit(1)
    print("OK : toutes les garanties produit sont prouvees.")
    sys.exit(0)


if __name__ == "__main__":
    main()
