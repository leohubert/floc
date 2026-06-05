#!/usr/bin/env python3
"""Consolide les lignes de seed (recherche multi-régions) dans reference_table.csv.

- Préserve les lignes existantes (clés déjà présentes : non écrasées).
- Dédup par (key_level, key) ; en cas de collision entre nouvelles lignes, garde la confiance la plus haute.
- Normalise : key_level valides {type, grape, region+grape, appellation} ; clés ASCII/underscore.
"""
import csv, os, sys

HERE = os.path.dirname(os.path.abspath(__file__))
CSV = os.path.join(HERE, "reference_table.csv")
CONF_RANK = {"OFFICIAL": 5, "HIGH": 4, "MEDIUM": 3, "LOW": 2, "INFERRED": 1}
VALID_LEVELS = {"type", "grape", "region+grape", "appellation"}

# (key_level, key, drink_from, drink_to, profile, source, confidence)
NEW_ROWS = [
    # ---- Bordeaux & Sud-Ouest (CIVB / Guide Hachette / refs publiées) ----
    ("appellation","pauillac",8,25,"late_bell","CIVB / Bordeaux Top Growth : Pauillac, garde 15-25 ans","HIGH"),
    ("appellation","saint_estephe",8,25,"late_bell","Bordeaux Top Growth : Saint-Estephe, structure robuste, longue garde","HIGH"),
    ("appellation","saint_julien",8,20,"late_bell","Guide Hachette : Saint-Julien, remarquable aptitude au vieillissement","HIGH"),
    ("appellation","margaux",8,20,"late_bell","Bordeaux Top Growth : Margaux, garde 10-20 ans (50+ grands crus)","HIGH"),
    ("appellation","haut_medoc",5,15,"late_bell","Goutdivin : Haut-Medoc, apogee 8-15 ans","MEDIUM"),
    ("appellation","listrac",5,15,"late_bell","Chateau Lamouline : Listrac-Medoc, apogee 8-15 ans","MEDIUM"),
    ("appellation","moulis",5,15,"late_bell","Guide Hachette : Moulis-en-Medoc, bon potentiel de garde","MEDIUM"),
    ("appellation","graves",4,15,"late_bell","La Grande Cave : Graves rouge, garde 5-15 ans","MEDIUM"),
    ("appellation","pessac_leognan_rouge",7,20,"late_bell","Les Passionnes du Vin : Pessac-Leognan rouge, garde 7-20 ans","HIGH"),
    ("appellation","pessac_leognan_blanc",3,15,"early_bell","Vinispi : Pessac-Leognan blanc, garde 10-15 ans (bu jeune 2-5)","MEDIUM"),
    ("appellation","saint_emilion",5,15,"late_bell","La Grande Cave : Saint-Emilion, garde 10-15 ans","HIGH"),
    ("appellation","saint_emilion_grand_cru",8,25,"late_bell","Guide Hachette : Saint-Emilion Grand Cru, apogee 8-25 ans","HIGH"),
    ("appellation","pomerol",6,20,"late_bell","Bordeaux.com : Pomerol (Merlot), grande aptitude au vieillissement","HIGH"),
    ("appellation","fronsac",5,15,"late_bell","Bordeaux.com : Fronsac, tres bon potentiel de garde","MEDIUM"),
    ("appellation","cotes_de_bordeaux",3,10,"standard_bell","Ma-cave-a-vin : Cotes de Bordeaux, garde 3-10 ans","MEDIUM"),
    ("appellation","barsac",5,30,"late_bell","La Grande Cave : Barsac (liquoreux), apogee 5-30 ans","MEDIUM"),
    ("appellation","cahors",5,15,"late_bell","Wine Enthusiast : Cahors (Malbec), 8-15 ans","HIGH"),
    ("appellation","madiran",5,20,"late_bell","Sommelier Update : Madiran (Tannat), longue garde tannique","HIGH"),
    ("appellation","jurancon",3,15,"late_bell","Vinatis : Jurancon moelleux, 2-15 ans voire decennies","MEDIUM"),
    ("appellation","monbazillac",6,20,"late_bell","Les Passionnes du Vin : Monbazillac (liquoreux), 6-20 ans","HIGH"),
    ("appellation","bergerac",2,8,"early_bell","La Grande Cave : Bergerac, garde courte 2-8 ans","MEDIUM"),
    ("region+grape","bordeaux+malbec",4,12,"standard_bell","Wine Enthusiast : Malbec d'appoint bordelais, 4-12 ans","INFERRED"),
    ("grape","tannat",5,20,"late_bell","Sommelier Update : Tannat, tannins puissants, longue garde","MEDIUM"),
    ("grape","petit_verdot",5,15,"late_bell","Goutdivin : Petit Verdot, cepage tannique d'assemblage medocain","INFERRED"),
    ("grape","semillon",3,15,"early_bell","Les Passionnes du Vin : Semillon (sec et liquoreux), 3-15 ans","INFERRED"),
    # ---- Bourgogne, Beaujolais, Chablis, Jura (BIVB / refs publiees) ----
    ("appellation","bourgogne_premier_cru_rouge",4,15,"standard_bell","BIVB : Premiers Crus rouges, garde ~5-15 ans","HIGH"),
    ("appellation","bourgogne_premier_cru_blanc",3,12,"early_bell","BIVB : Premier Cru blanc Chardonnay, ~3-12 ans","MEDIUM"),
    ("appellation","nuits_saint_georges",5,15,"standard_bell","vins-bourgogne.fr : village 5-10, 1er cru 10-30","HIGH"),
    ("appellation","chambolle_musigny",3,15,"standard_bell","Total Grand Cru : Chambolle village 3-15 ans","HIGH"),
    ("appellation","vosne_romanee",6,20,"late_bell","Total Grand Cru : village 10-20, 1er cru 15-30","HIGH"),
    ("appellation","morey_saint_denis",5,15,"standard_bell","Cote de Nuits : Morey-Saint-Denis, structure de garde","MEDIUM"),
    ("appellation","vougeot",6,18,"late_bell","Clos de Vougeot : garde 10-30 grand cru","MEDIUM"),
    ("appellation","pommard",5,20,"late_bell","vins-bourgogne.fr : 5-8 ans, jusqu'a 20-25 grands millesimes","HIGH"),
    ("appellation","volnay",4,12,"standard_bell","Club Amphores : Volnay rouge 5-10 ans","HIGH"),
    ("appellation","beaune",4,12,"standard_bell","Cote de Beaune : Beaune rouge, garde moyenne","MEDIUM"),
    ("appellation","aloxe_corton",5,15,"standard_bell","vins-bourgogne.fr : rouge 5-10, jusqu'a 15","HIGH"),
    ("appellation","meursault",4,12,"early_bell","BBR : Meursault village ~5 ans, 1er cru 10-15+","HIGH"),
    ("appellation","puligny_montrachet",5,15,"late_bell","Decanter / BBR : Puligny blanc 5-15 ans+","HIGH"),
    ("appellation","chassagne_montrachet",4,14,"late_bell","bourgogne-wines.com : style entre Puligny et Meursault","MEDIUM"),
    ("appellation","corton_charlemagne",6,25,"late_bell","Decanter : grand cru blanc, garde 20-25 ans","HIGH"),
    ("appellation","montrachet",8,30,"twin_peak","Decanter : grand cru blanc, ouvre ~10 ans, garde 30+","HIGH"),
    ("appellation","chablis_premier_cru",5,15,"early_bell","chablis.fr : apogee 5-10, jusqu'a 15","HIGH"),
    ("appellation","pouilly_fuisse",4,15,"early_bell","Guide Hachette : vin de garde, jusqu'a ~20 grands millesimes","HIGH"),
    ("appellation","saint_veran",2,6,"early_bell","vins-bourgogne.fr : Maconnais Chardonnay, garde courte","MEDIUM"),
    ("appellation","macon",2,5,"early_bell","bourgogne-wines.com : Macon, consommation jeune 2-5 ans","MEDIUM"),
    ("appellation","mercurey",3,10,"standard_bell","idealwine : rouge 6-8, 1er cru 15-20","HIGH"),
    ("appellation","givry",3,8,"standard_bell","idealwine / Hachette : Givry rouge 5-8 ans","HIGH"),
    ("appellation","morgon",4,12,"standard_bell","Toutlevin : cru du Beaujolais de garde, ~10 ans","HIGH"),
    ("appellation","moulin_a_vent",5,15,"standard_bell","Toutlevin : cru le plus de garde, 8-15 ans","HIGH"),
    ("appellation","fleurie",2,5,"fast_aging","beaujolais.com : Fleurie, ideal 2-4 ans","HIGH"),
    ("appellation","brouilly",2,6,"fast_aging","beaujolaisandco.fr : Brouilly 3-5 ans, 10 grands millesimes","HIGH"),
    ("appellation","cremant_de_bourgogne",1,4,"fast_aging","cremantbourgogne.fr : brut, 2-5 ans apres mise","HIGH"),
    ("appellation","cotes_du_jura",3,8,"standard_bell","jura-vins.com : rouge/blanc 3-5 ans, ouilles un peu plus","MEDIUM"),
    ("appellation","arbois",3,10,"standard_bell","jura-vins.com / Hachette : rouge 3-5, bons millesimes 10","MEDIUM"),
    ("appellation","vin_jaune",8,50,"late_bell","Percee du Vin Jaune : garde plusieurs decennies","HIGH"),
    # ---- Rhone & Provence (Inter Rhone / CIVP / refs publiees) ----
    ("appellation","cote_rotie",4,18,"late_bell","Inter Rhone : Cote-Rotie ~15 ans de garde","HIGH"),
    ("appellation","condrieu",1,4,"early_bell","Inter Rhone (Viognier) : a boire jeune <3-4 ans","HIGH"),
    ("appellation","saint_joseph_rouge",3,10,"standard_bell","Negoce specialise : Saint-Joseph rouge ~4-8 ans","MEDIUM"),
    ("appellation","saint_joseph_blanc",1,5,"early_bell","Marsanne/Roussanne : blancs a boire jeunes <5 ans","MEDIUM"),
    ("appellation","crozes_hermitage",2,8,"standard_bell","Caves specialisees : Crozes-Hermitage rouge max ~8 ans","MEDIUM"),
    ("appellation","cornas",5,15,"late_bell","Negoce : apogee Cornas ~12 ans, garde 15+","HIGH"),
    ("appellation","hermitage_blanc",4,20,"twin_peak","Inter Rhone (Marsanne) : Hermitage blanc garde des decennies","HIGH"),
    ("appellation","saint_peray",3,15,"twin_peak","The Buyer : Saint-Peray 100% Marsanne ~12-15 ans","MEDIUM"),
    ("appellation","gigondas",4,15,"twin_peak","Inter Rhone : Gigondas 10-15 ans","HIGH"),
    ("appellation","vacqueyras",3,12,"twin_peak","Crus Sud Rhone : Vacqueyras 10-15 ans","HIGH"),
    ("appellation","lirac",3,10,"twin_peak","Cru Sud Rhone : Lirac, garde 10-15 ans","MEDIUM"),
    ("appellation","rasteau",4,12,"twin_peak","Cru Sud Rhone (Grenache) : garde 10-15 ans","MEDIUM"),
    ("appellation","cairanne",3,12,"twin_peak","Cru Sud Rhone (Grenache) : garde 10-15 ans","MEDIUM"),
    ("appellation","cotes_du_rhone",1,3,"standard_bell","Inter Rhone : Cotes du Rhone generique, jeune 1-3 ans","HIGH"),
    ("appellation","cotes_du_rhone_villages",2,6,"standard_bell","Inter Rhone : Cotes du Rhone Villages 3-6 ans","HIGH"),
    ("appellation","tavel",1,4,"fast_aging","CIVP / Tavel : rose de garde 2-4 ans","HIGH"),
    ("appellation","cotes_de_provence_rose",0,2,"fast_aging","CIVP : roses de Provence dans les 2 ans","HIGH"),
    ("appellation","bandol_rouge",5,20,"late_bell","Maison des Vins de Bandol (Mourvedre) : garde 10-20+ ans","HIGH"),
    ("appellation","bandol_rose",1,5,"fast_aging","Bandol rose : garde atypique 2-5 ans","MEDIUM"),
    ("grape","viognier",1,5,"early_bell","Vins Rhone : Viognier a boire jeune 2-5 ans","HIGH"),
    ("grape","grenache",2,10,"twin_peak","Vins Rhone : Grenache, bonne aptitude a la garde en assemblage","MEDIUM"),
    ("grape","mourvedre",5,18,"late_bell","Vins Rhone : Mourvedre tannique, longue garde","HIGH"),
    # ---- Loire, Alsace, Champagne (InterLoire / CIVA / refs publiees) ----
    ("appellation","vouvray_sec",3,15,"early_bell","Vignerons de Vouvray : sec pret 4-5 ans, jusqu'a 15-20","MEDIUM"),
    ("appellation","vouvray_moelleux",8,40,"late_bell","Vignerons de Vouvray : moelleux vieillit des decennies","MEDIUM"),
    ("appellation","savennieres",5,20,"early_bell","InterLoire : Chenin sec schiste, blanc structure de garde","MEDIUM"),
    ("appellation","coteaux_du_layon",5,40,"late_bell","Vins de Loire : 5 ans a plusieurs decennies","MEDIUM"),
    ("appellation","quarts_de_chaume",8,50,"late_bell","Quarts de Chaume Grand Cru (botrytis Chenin), multi-decennies","HIGH"),
    ("appellation","chinon",3,15,"standard_bell","French Wine Explorers : Cab Franc, 5-10, top sites 10-15","MEDIUM"),
    ("appellation","bourgueil",3,20,"standard_bell","WineWiki : Bourgueil tuffeau 20+ ans, graviers plus tot","MEDIUM"),
    ("appellation","saumur_champigny",2,15,"standard_bell","BBR : styles concentres jusqu'a ~20 ans","MEDIUM"),
    ("appellation","muscadet",2,10,"early_bell","Vinous : cuvees de qualite vieillissent comme bourgogne village","MEDIUM"),
    ("appellation","pouilly_fume",2,8,"early_bell","Vinous / Decanter : 2-3 ans, meilleurs 20-30 ans","MEDIUM"),
    ("appellation","anjou",2,6,"fast_aging","Vins de Loire : Anjou blanc, quelques annees","MEDIUM"),
    ("appellation","alsace_gewurztraminer",2,10,"twin_peak","CIVA : expressif jeune, styles secs gardent plus","MEDIUM"),
    ("appellation","alsace_pinot_gris",3,12,"twin_peak","CIVA : developpe miel/fume avec l'age","MEDIUM"),
    ("appellation","alsace_grand_cru",3,15,"twin_peak","CIVA Grands Crus : meilleurs 5-10, Riesling GC 10-15+","HIGH"),
    ("appellation","alsace_vendanges_tardives",5,20,"late_bell","CIVA VT : 5-10 ans, Riesling/Pinot Gris VT plus","MEDIUM"),
    ("appellation","cremant_d_alsace",1,5,"fast_aging","BBR : Cremant 12 mois lies min, boire 1-5 ans","MEDIUM"),
    ("appellation","champagne_blanc_de_blancs",5,20,"twin_peak","The Finest Bubble / Decanter : BdB apogee 15-20 ans","HIGH"),
    ("appellation","champagne_rose",3,15,"twin_peak","The Finest Bubble : rose vintage 15-20 ans optimal","MEDIUM"),
    ("appellation","champagne_prestige_cuvee",7,25,"late_bell","Decanter : cuvee prestige vieillit des decennies","HIGH"),
    ("appellation","cremant",1,5,"fast_aging","BBR / Decanter : methode traditionnelle, boire 1-5 ans","MEDIUM"),
    ("grape","chenin_blanc",3,20,"twin_peak","InterLoire / Wine Folly : sec precoce, moelleux longue garde","INFERRED"),
    ("grape","sauvignon_blanc",2,8,"early_bell","Vinous : Loire SB surtout jeune, meilleurs vieillissent","INFERRED"),
    ("grape","cabernet_franc",3,15,"standard_bell","Grape Guru : Loire CF 2-4 ans simple, top 10-20 ans","INFERRED"),
    # ---- Italie (Consorzi / refs publiees) ----
    ("appellation","barolo",8,30,"late_bell","Consorzio Barolo (min 3 ans) ; maturite 10-30 ans (BBR)","HIGH"),
    ("appellation","barbaresco",5,20,"late_bell","Decanter / Vintec : 5-10 min, top 15-20 ans","HIGH"),
    ("appellation","barbera_d_alba",2,8,"early_bell","Italian Wine Guide : 3-6 ans, Superiore 8-10","MEDIUM"),
    ("appellation","dolcetto_d_alba",1,4,"fast_aging","WineWiki : meilleur 1-3 ans, Superiore 5","MEDIUM"),
    ("appellation","langhe_nebbiolo",2,8,"standard_bell","Profil Nebbiolo declasse / early-drinking","INFERRED"),
    ("appellation","brunello_di_montalcino",8,25,"late_bell","Consorzio Brunello (min 4 ans) ; maturite 10-25+ (Wine Folly)","HIGH"),
    ("appellation","rosso_di_montalcino",3,10,"standard_bell","Consorzio : Sangiovese early-drinking (1 an min)","MEDIUM"),
    ("appellation","chianti_classico",4,12,"standard_bell","Consorzio Chianti Classico : Annata 4-12 ans (WSET)","HIGH"),
    ("appellation","chianti_classico_riserva",6,15,"late_bell","Consorzio (Riserva min 24 mois) : 10-15 ans","HIGH"),
    ("appellation","chianti_classico_gran_selezione",8,25,"late_bell","Consorzio (Gran Selezione min 30 mois) : 15-30 ans","HIGH"),
    ("appellation","chianti",1,6,"early_bell","Chianti DOCG de base, fruite, boire jeune","MEDIUM"),
    ("appellation","vino_nobile_di_montepulciano",4,15,"late_bell","Min 2 ans ; 10-20 ans grands millesimes","MEDIUM"),
    ("appellation","bolgheri_superiore",5,20,"late_bell","Profil Super Tuscan (assemblage bordelais), 5-15+ ans","MEDIUM"),
    ("appellation","amarone_della_valpolicella",8,25,"late_bell","Consorzio Valpolicella : 15-20 ans typique, top 30","HIGH"),
    ("appellation","valpolicella",1,5,"fast_aging","Corvina, style frais, boire jeune","MEDIUM"),
    ("appellation","valpolicella_ripasso",3,10,"standard_bell","Ripasso, milieu entre Valpolicella et Amarone","MEDIUM"),
    ("appellation","prosecco",0,3,"fast_aging","Prosecco DOC/DOCG : ~1 an, hill wines 3-5","HIGH"),
    ("appellation","franciacorta",2,15,"late_bell","Franciacorta DOCG (min 18 mois lies) : top 15 ans","MEDIUM"),
    ("appellation","taurasi",8,25,"late_bell","Min 3 ans, 'Barolo du Sud' (Aglianico), 10-30 ans","HIGH"),
    ("appellation","etna_rosso",4,15,"standard_bell","Nerello Mascalese : 5-15 ans selon producteur","MEDIUM"),
    ("appellation","montepulciano_d_abruzzo",3,10,"standard_bell","Meilleurs jusqu'a 15 ans, typique 4-7","MEDIUM"),
    ("grape","sangiovese",3,12,"standard_bell","Profil varietal Sangiovese, garde moyenne","INFERRED"),
    ("grape","aglianico",6,20,"late_bell","Profil Aglianico, tannin/acidite eleves, longue garde","INFERRED"),
    ("grape","corvina",2,6,"early_bell","Profil Corvina (hors appassimento)","INFERRED"),
    ("grape","barbera",2,8,"early_bell","Profil Barbera, acidite haute / tannin bas","INFERRED"),
    # ---- Espagne, Portugal, Allemagne, Nouveau Monde + fallbacks ----
    ("type","orange",1,8,"standard_bell","WSET : tannins de maceration = conservateur ; styles serieux sortis ~7 ans","MEDIUM"),
    ("appellation","rioja_crianza",3,8,"standard_bell","Consejo Regulador Rioja : Crianza, cave 3-5 ans post-sortie","HIGH"),
    ("appellation","rioja_reserva",5,15,"late_bell","Consejo Regulador Rioja : Reserva, cave 8-10 ans","HIGH"),
    ("appellation","rioja_gran_reserva",8,30,"late_bell","Consejo Regulador Rioja : Gran Reserva 10-30 ans","HIGH"),
    ("appellation","ribera_del_duero",5,20,"late_bell","Wine Scholar Guild : Reserva 10-15, Gran Reserva 20-25","HIGH"),
    ("appellation","priorat",5,20,"late_bell","Decanter : Garnacha/Carinena puissants, longue structure","MEDIUM"),
    ("appellation","toro",5,18,"late_bell","Tinta de Toro : rouges tanniques intenses","MEDIUM"),
    ("appellation","rias_baixas",1,6,"early_bell","DO Rias Baixas : Albarino sur lies, quelques annees","MEDIUM"),
    ("appellation","cava",1,5,"early_bell","Methode traditionnelle ; Reserva gagne en complexite","MEDIUM"),
    ("appellation","jerez_fino",0,2,"fast_aging","Consejo Jerez : fino (vieillissement biologique) frais, sur sortie","HIGH"),
    ("appellation","jerez_oloroso",2,20,"late_bell","Consejo Jerez : oloroso (oxydatif), tres longue vie","MEDIUM"),
    ("appellation","port_vintage",10,50,"late_bell","IVDP Porto : embouteille 2-3 ans, developpe 10-50 ans","OFFICIAL"),
    ("appellation","port_lbv",2,15,"standard_bell","IVDP Porto : LBV sorti an 4-6, non filtre cave des decennies","HIGH"),
    ("appellation","port_tawny",0,2,"fast_aging","IVDP Porto : tawny eleve en fut, pret a boire","OFFICIAL"),
    ("appellation","douro",5,15,"late_bell","Wine Folly : Douro reds, tannins fermes 10-15 ans+","HIGH"),
    ("appellation","madeira",5,50,"late_bell","IVM Madeira : estufagem/canteiro, longevite extreme","MEDIUM"),
    ("appellation","vinho_verde",1,5,"early_bell","The Wine Society : surtout jeune, Alvarinho 5-10 ans","MEDIUM"),
    ("appellation","alentejo",3,10,"standard_bell","Wine Enthusiast : rouges souples, moyen terme","MEDIUM"),
    ("region+grape","germany+riesling",4,20,"twin_peak","VDP / Wines of Germany : Riesling (Kabinett->Auslese) jeune puis seconde apogee, 15-30 ans+","HIGH"),
    ("region+grape","napa+cabernet_sauvignon",5,20,"late_bell","Wine Spectator / Jordan : Napa Cab premium 7-20 ans","HIGH"),
    ("region+grape","barossa+shiraz",5,30,"late_bell","Yalumba / Elderton : Shiraz structure 10-50 ans","HIGH"),
    ("region+grape","marlborough+sauvignon_blanc",0,3,"fast_aging","NZ Wine : style signature, meilleur jeune et frais","HIGH"),
    ("region+grape","central_otago+pinot_noir",3,12,"standard_bell","Decanter / NZ Wine : meilleur 2-5, top 10 ans+","HIGH"),
    ("region+grape","oregon+pinot_noir",3,12,"standard_bell","Profils Oregon Pinot : climat frais, moyen terme","MEDIUM"),
    ("region+grape","mendoza+malbec",3,15,"standard_bell","Wine Folly : Mendoza Malbec 5-10, altitude 15-25","HIGH"),
    ("region+grape","stellenbosch+cabernet_sauvignon",5,18,"late_bell","Profils Stellenbosch Cab : structure, 10-20 ans","MEDIUM"),
    ("grape","albarino",1,6,"early_bell","Wine Folly : Albarino haute acidite sur lies, quelques annees","MEDIUM"),
    ("grape","garnacha",2,10,"standard_bell","Profil Garnacha : tannin moyen, moyen terme","INFERRED"),
    ("grape","touriga_nacional",5,15,"late_bell","Profils Douro/Dao : tannin ferme, longue vie","MEDIUM"),
    ("grape","gruner_veltliner",2,12,"early_bell","Decanter : GV classique 2 ans, top Wachau 5-20 ans+","HIGH"),
    ("grape","malbec",3,12,"standard_bell","Wine Folly : Malbec 5-10 ans typique, premium plus","HIGH"),
    ("grape","zinfandel",2,10,"early_bell","Profil Zinfandel : fruite, meilleur dans la 1re decennie","INFERRED"),
]


def main():
    with open(CSV, newline="", encoding="utf-8") as f:
        reader = csv.DictReader(f)
        header = reader.fieldnames
        existing = {(r["key_level"], r["key"]): r for r in reader}

    existing_keys = set(existing.keys())
    merged = dict(existing)  # start from existing (authoritative)
    added, skipped_existing, conflicts = 0, 0, 0

    for row in NEW_ROWS:
        kl, key, df, dt, prof, src, conf = row
        assert kl in VALID_LEVELS, f"key_level invalide: {kl}"
        assert conf in CONF_RANK, f"confidence invalide: {conf}"
        k = (kl, key)
        if k in existing_keys:
            skipped_existing += 1
            continue
        if k in merged and merged[k] not in existing.values():
            # collision entre deux nouvelles lignes -> garde la meilleure confiance
            conflicts += 1
            if CONF_RANK[conf] <= CONF_RANK[merged[k]["confidence"]]:
                continue
        elif k not in merged:
            added += 1
        merged[k] = {"key_level": kl, "key": key, "drink_from": df,
                     "drink_to": dt, "profile": prof, "source": src, "confidence": conf}

    order = {"appellation": 0, "region+grape": 1, "grape": 2, "type": 3}
    rows = sorted(merged.values(), key=lambda r: (order.get(r["key_level"], 9), r["key"]))

    with open(CSV, "w", newline="", encoding="utf-8") as f:
        w = csv.DictWriter(f, fieldnames=header, quoting=csv.QUOTE_MINIMAL)
        w.writeheader()
        w.writerows(rows)

    from collections import Counter
    by_level = Counter(r["key_level"] for r in rows)
    print(f"Lignes existantes preservees : {len(existing)}")
    print(f"Nouvelles ajoutees : {added} | dup cle existante ignorees : {skipped_existing} | collisions resolues : {conflicts}")
    print(f"TOTAL : {len(rows)} lignes")
    print("Par niveau :", dict(by_level))


if __name__ == "__main__":
    main()
