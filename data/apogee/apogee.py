"""
Floc - Moteur d'apogee (POC executable).

Implemente fidelement le pseudo-code de l'Annexe A du README (architecture a 2 etages) :

  Etage 1 - resolveWindow(bottle) : resout la fenetre [drink_from, drink_to]
            (annees depuis le millesime) par cascade de provenance etiquetee
            override > API externe (mock) > table de reference (du + specifique
            au + generique : appellation > region+grape > grape > type).

  Etage 2 - maturity(bottle, today) : convertit la position dans la fenetre en
            statut + % de maturite via une courbe NON-LINEAIRE dont le pic n'est
            pas au milieu pour late_bell / twin_peak.

Stdlib uniquement. Python 3.

----------------------------------------------------------------------------
DECISIONS DE PARAMETRAGE (leve le point ouvert O-2 sur la forme des courbes)
----------------------------------------------------------------------------

PROFILS (peaks = ratio(s) de la position du/des pic(s) dans la fenetre, [0,1]) :

    fast_aging     peaks = [0.15]          declin rapide, pic tres precoce
    early_bell     peaks = [0.35]          cloche precoce
    standard_bell  peaks = [0.50]          cloche centree
    late_bell      peaks = [0.70]          pic tardif (Bordeaux, Rhone Nord, Rioja)
    twin_peak      peaks = [0.20, 0.75]    double pic (Rhone Sud, Riesling, Champagne)

LEAD_YEARS = 1      annees avant l'ouverture de fenetre ou le statut passe
                    "A garder" -> "Apogee proche".

TAIL_FRAC  = 0.15   dernier 15 % de la fenetre = "A boire vite".

SEUILS DE STATUT (a l'interieur de la fenetre, sur windowUsed in [0,1]) :
    windowUsed >= 1 - TAIL_FRAC          -> A_BOIRE_VITE
    sinon, si proche/au-dela d'un pic    -> A_BOIRE_MAINTENANT
    sinon (en approche du 1er pic)       -> APOGEE_PROCHE
Hors fenetre :
    age < from - LEAD_YEARS              -> A_GARDER
    from - LEAD_YEARS <= age < from      -> APOGEE_PROCHE
    age > to                             -> SUR_LE_DECLIN

% DE MATURITE (courbe non-lineaire, en plus du windowUsed lineaire de l'Annexe A) :
    Modele = enveloppe de cloches gaussiennes centrees sur chaque pic, normalisee
    pour que maturity_pct == 1.0 (100 %) exactement au(x) pic(s).
    SIGMA = 0.28 (largeur de cloche, fraction de fenetre). Avant la fenetre la
    maturite croit depuis une valeur de seuil ; apres la fenetre elle decroit.
    Pour late_bell le max est a 0.70 (pas 0.50) ; pour twin_peak il y a deux
    sommets a 100 % (0.20 et 0.75) avec un creux entre les deux.
"""

import csv
import math
import os
from dataclasses import dataclass, field
from typing import Optional


# --------------------------------------------------------------------------
# Parametres globaux (a inscrire dans la spec, levee de O-2)
# --------------------------------------------------------------------------

LEAD_YEARS = 1
TAIL_FRAC = 0.15
SIGMA = 0.28  # largeur des cloches gaussiennes (fraction de fenetre)

PROFILE_PEAKS = {
    "fast_aging": [0.15],
    "early_bell": [0.35],
    "standard_bell": [0.50],
    "late_bell": [0.70],
    "twin_peak": [0.20, 0.75],
}

# Niveaux de cle, du + specifique au + generique (cascade etage 1).
KEY_LEVELS = ["appellation", "region+grape", "grape", "type"]

CONFIDENCE_FLOAT = {
    "OFFICIAL": 1.0,
    "HIGH": 0.85,
    "MEDIUM": 0.65,
    "LOW": 0.45,
    "INFERRED": 0.30,
}


# --------------------------------------------------------------------------
# Statuts (enum-like, calcule dynamiquement, jamais fige en base)
# --------------------------------------------------------------------------

A_GARDER = "A_GARDER"
APOGEE_PROCHE = "APOGEE_PROCHE"
A_BOIRE_MAINTENANT = "A_BOIRE_MAINTENANT"
A_BOIRE_VITE = "A_BOIRE_VITE"
SUR_LE_DECLIN = "SUR_LE_DECLIN"
UNKNOWN = "UNKNOWN"

# Ordre de progression dans le temps (sert aux tests de monotonie).
STATUS_ORDER = {
    A_GARDER: 0,
    APOGEE_PROCHE: 1,
    A_BOIRE_MAINTENANT: 2,
    A_BOIRE_VITE: 3,
    SUR_LE_DECLIN: 4,
}


# --------------------------------------------------------------------------
# Donnees
# --------------------------------------------------------------------------

@dataclass(frozen=True)
class ReferenceRule:
    key_level: str
    key: str
    drink_from: int
    drink_to: int
    profile: str
    source: str
    confidence: str


@dataclass
class Window:
    drink_from: Optional[int]
    drink_to: Optional[int]
    profile: Optional[str]
    source: str
    confidence: float


@dataclass
class Override:
    drink_from: int
    drink_to: int
    profile: Optional[str] = None


@dataclass
class Bottle:
    """Exemplaire. Les cles servent a la cascade de l'etage 1."""
    vintage: int
    wine_type: str                       # rouge|blanc_sec|rose|petillant|doux
    grape: Optional[str] = None          # ex: pinot_noir
    region: Optional[str] = None         # ex: bourgogne, rhone_nord
    appellation: Optional[str] = None    # ex: gevrey_chambertin
    user_override: Optional[Override] = None
    vintage_quality: Optional[float] = None  # modulateur optionnel (ex 1.1 grand millesime)
    label: str = ""                      # pour les messages de test


# --------------------------------------------------------------------------
# Table de reference (chargee depuis le CSV)
# --------------------------------------------------------------------------

class ReferenceTable:
    def __init__(self, rules):
        # index par (key_level, key)
        self._index = {}
        for r in rules:
            self._index[(r.key_level, r.key)] = r

    @classmethod
    def from_csv(cls, path):
        rules = []
        with open(path, newline="", encoding="utf-8") as f:
            reader = csv.DictReader(f)
            for row in reader:
                rules.append(
                    ReferenceRule(
                        key_level=row["key_level"].strip(),
                        key=row["key"].strip(),
                        drink_from=int(row["drink_from"]),
                        drink_to=int(row["drink_to"]),
                        profile=row["profile"].strip(),
                        source=row["source"].strip(),
                        confidence=row["confidence"].strip(),
                    )
                )
        return cls(rules)

    def lookup(self, key_level, key):
        return self._index.get((key_level, key))


def candidate_keys(bottle):
    """Cles candidates, du + specifique au + generique (Annexe A)."""
    keys = []
    if bottle.appellation:
        keys.append(("appellation", bottle.appellation))
    if bottle.region and bottle.grape:
        keys.append(("region+grape", f"{bottle.region}+{bottle.grape}"))
    if bottle.grape:
        keys.append(("grape", bottle.grape))
    # Le type est le socle : couverture 100 %, jamais de trou.
    keys.append(("type", bottle.wine_type))
    return keys


# --------------------------------------------------------------------------
# Mock d'enrichissement API externe (BYO-key). Jamais une dependance dure.
# --------------------------------------------------------------------------

class ApiEnrichment:
    """
    Etage 1 step 2. Mock : fenetre par bouteille indexee par (cle_vin, millesime).
    Renvoie des annees ABSOLUES (open/close), converties en annees-depuis-millesime
    par l'appelant, comme dans le pseudo-code.
    """
    def __init__(self, enabled=False, data=None):
        self.enabled = enabled
        self._data = data or {}  # {(wine_key, vintage): (open_year, close_year)}

    def has(self, wine_key, vintage):
        return self.enabled and (wine_key, vintage) in self._data

    def fetch(self, wine_key, vintage):
        return self._data[(wine_key, vintage)]


def default_profile(bottle):
    """Profil par defaut si aucun n'est fourni (override ou API sans profil)."""
    mapping = {
        "rouge": "standard_bell",
        "blanc_sec": "early_bell",
        "rose": "fast_aging",
        "petillant": "early_bell",
        "doux": "late_bell",
    }
    return mapping.get(bottle.wine_type, "standard_bell")


def apply_vintage_quality(drink_from, drink_to, bottle):
    """
    Modulateur optionnel (etage 1) : etire (grand millesime) ou retrecit (faible)
    la fenetre. Applique uniquement si vintage_quality est present.
    Le pivot est drink_from (l'ouverture ne bouge pas, la fin s'etire).
    """
    if bottle.vintage_quality is None:
        return drink_from, drink_to
    q = bottle.vintage_quality
    span = (drink_to - drink_from) * q
    return drink_from, drink_from + span


# --------------------------------------------------------------------------
# ETAGE 1 : resolveWindow
# --------------------------------------------------------------------------

def resolve_window(bottle, table, api=None):
    # 1. Override utilisateur (declaratif). Confiance max.
    if bottle.user_override is not None:
        ov = bottle.user_override
        return Window(
            drink_from=ov.drink_from,
            drink_to=ov.drink_to,
            profile=ov.profile or default_profile(bottle),
            source="override",
            confidence=1.0,
        )

    # 2. Donnee externe par bouteille (API BYO-key, mise en cache). Confiance haute.
    if api is not None and api.enabled:
        wine_key = bottle.appellation or bottle.grape or bottle.wine_type
        if api.has(wine_key, bottle.vintage):
            open_year, close_year = api.fetch(wine_key, bottle.vintage)
            return Window(
                drink_from=open_year - bottle.vintage,
                drink_to=close_year - bottle.vintage,
                profile=default_profile(bottle),
                source="external",
                confidence=0.9,
            )

    # 3. Table de reference seedee, du + specifique au + generique.
    for key_level, key in candidate_keys(bottle):
        rule = table.lookup(key_level, key)
        if rule is not None:
            df, dt = apply_vintage_quality(rule.drink_from, rule.drink_to, bottle)
            return Window(
                drink_from=df,
                drink_to=dt,
                profile=rule.profile,
                source="reference:" + rule.key_level,
                confidence=CONFIDENCE_FLOAT.get(rule.confidence, 0.5),
            )

    # Fail loud : aucune estimation. En pratique inatteignable car 'type' couvre 100 %.
    return Window(None, None, None, source="unknown", confidence=0.0)


# --------------------------------------------------------------------------
# ETAGE 2 : courbe non-lineaire de maturite
# --------------------------------------------------------------------------

def _bell_envelope(x, peaks, sigma=SIGMA):
    """
    Enveloppe de cloches gaussiennes : max sur les pics.
    Normalisee a 1.0 a chaque pic (chaque gaussienne vaut 1 a son centre).
    Avec twin_peak on prend le max des deux cloches -> deux sommets a 100 %,
    creux entre les deux. Garantit maturity_pct == 1.0 exactement a un pic.
    """
    return max(math.exp(-((x - p) ** 2) / (2 * sigma ** 2)) for p in peaks)


def maturity_pct(window_used, profile):
    """
    % de maturite non-lineaire pour une position window_used in [0,1] DANS la
    fenetre. Renvoie une valeur dans [0,1]. ~1.0 au(x) pic(s) du profil.
    """
    peaks = PROFILE_PEAKS[profile]
    return _bell_envelope(window_used, peaks)


# --------------------------------------------------------------------------
# ETAGE 2 : maturity(bottle, today)
# --------------------------------------------------------------------------

@dataclass
class Maturity:
    status: str
    window_used: Optional[float]
    maturity_pct: Optional[float]
    provenance: Window
    confidence: float


def maturity(bottle, today_year, table, api=None):
    w = resolve_window(bottle, table, api)
    if w.drink_from is None:
        return Maturity(UNKNOWN, None, None, w, w.confidence)

    age = today_year - bottle.vintage
    span = w.drink_to - w.drink_from

    # --- Cas limite : fenetre degeneree (drink_from == drink_to, span == 0) ---
    # Resolu : on traite la fenetre comme un point unique. Avant -> selon LEAD,
    # pile -> A_BOIRE_MAINTENANT (pic = 100 %), apres -> SUR_LE_DECLIN.
    if span <= 0:
        if age < w.drink_from:
            status = APOGEE_PROCHE if age >= w.drink_from - LEAD_YEARS else A_GARDER
            return Maturity(status, 0.0, 0.0, w, w.confidence)
        if age > w.drink_to:
            return Maturity(SUR_LE_DECLIN, 1.0, 0.0, w, w.confidence)
        return Maturity(A_BOIRE_MAINTENANT, 1.0, 1.0, w, w.confidence)

    # --- Avant la fenetre ---
    if age < w.drink_from:
        if age >= w.drink_from - LEAD_YEARS:
            status = APOGEE_PROCHE
        else:
            status = A_GARDER
        window_used = 0.0
        # Maturite avant fenetre : croit de 0 vers la valeur de seuil (window_used=0).
        # Future vintage (age < 0) gere ici aussi : statut A_GARDER, maturite 0.
        mpct = 0.0
        return Maturity(status, window_used, mpct, w, w.confidence)

    # --- Apres la fenetre ---
    if age > w.drink_to:
        return Maturity(SUR_LE_DECLIN, 1.0, _decline_pct(w), w, w.confidence)

    # --- Dans la fenetre ---
    window_used = (age - w.drink_from) / span  # 0..1 lineaire (base CellarTracker)
    peaks = PROFILE_PEAKS[w.profile]
    nearest_peak = min(peaks, key=lambda p: abs(p - window_used))
    mpct = maturity_pct(window_used, w.profile)

    if window_used >= 1 - TAIL_FRAC:
        status = A_BOIRE_VITE
    elif window_used >= nearest_peak:
        # au pic ou juste apres (pour twin_peak : passe le 1er pic compte)
        status = A_BOIRE_MAINTENANT
    else:
        status = APOGEE_PROCHE  # en approche du (premier) pic

    return Maturity(status, window_used, mpct, w, w.confidence)


def _decline_pct(window):
    """Maturite affichee au-dela de la fenetre : 100 % (pleine maturite atteinte/passee).
    Choix : sur le declin on plafonne a 100 % (le dashboard montre 'maturite 100 %')."""
    return 1.0


# --------------------------------------------------------------------------
# Chargement par defaut
# --------------------------------------------------------------------------

def load_default_table():
    here = os.path.dirname(os.path.abspath(__file__))
    return ReferenceTable.from_csv(os.path.join(here, "reference_table.csv"))
