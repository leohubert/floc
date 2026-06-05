import { useEffect, useRef, useState } from "react";
import type { ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ConnectError } from "@connectrpc/connect";
import { Camera, ChevronLeft, ChevronRight, Gauge, PencilLine, ScanBarcode, Search, Sparkles, Wine } from "lucide-react";

import { BottleFormat, ExtractionMode } from "@gen/floc/bottle/v1/bottle_pb";
import type { ApogeeOverride } from "@gen/floc/bottle/v1/bottle_pb";
import type { Wine as CatalogWine } from "@gen/floc/dataset/v1/dataset_pb";
import type { LabelFields } from "@gen/floc/std/v1/std_pb";
import { WineColor, WineType } from "@gen/floc/std/v1/std_pb";
import { bottleClient, caveClient, syncClient } from "@/lib/connect";
import { detectBarcode } from "@/lib/barcode";
import { downscaleToJpeg } from "@/lib/image";
import { typeLabel } from "@/lib/maturity";
import { ApogeeCurve } from "@/components/ApogeeCurve";
import { LabelPlaceholder, StatusChip } from "@/components/bits";
import { Labeled } from "@/components/layout";
import { Button, Field, Select, Sheet, Spinner } from "@/components/ui";

interface ManualDraft {
  displayName: string;
  producer: string;
  wineType: WineType;
  color: WineColor;
  appellation: string;
}

type Step = "method" | "search" | "barcode" | "analyse" | "confirm";

// Identité commune (vin du catalogue OU saisie manuelle) → oneof des requêtes RPC.
type WineRef =
  | { case: "wineId"; value: string }
  | { case: "manualWine"; value: { displayName: string; producer: string; wineType: WineType; color: WineColor; appellation: string } };

export function AddFlow({ onClose, onDone }: { onClose: () => void; onDone: (msg: string) => void }) {
  const qc = useQueryClient();
  const today = new Date().getFullYear();
  const [step, setStep] = useState<Step>("method");
  const [query, setQuery] = useState("");
  const [wine, setWine] = useState<CatalogWine | null>(null);
  const [manual, setManual] = useState<ManualDraft | null>(null);

  // Scan d'étiquette (voie principale §7.2) : VLM cloud côté serveur.
  const fileRef = useRef<HTMLInputElement>(null);
  const [scanError, setScanError] = useState<string | null>(null);
  const [scanned, setScanned] = useState<LabelFields | null>(null);
  const [scanHint, setScanHint] = useState<string | null>(null);
  // Photo scannée conservée pour l'enregistrer comme image de l'exemplaire après l'ajout.
  const [scanFile, setScanFile] = useState<File | null>(null);

  // Code-barres : saisie/scan d'un GTIN → lookup Open Food Facts (live).
  const [gtin, setGtin] = useState("");
  const [barcodeError, setBarcodeError] = useState<string | null>(null);
  const [barcodeBusy, setBarcodeBusy] = useState(false);

  // Millésime requis sans valeur connue : on ne devine PAS (un défaut plausible serait
  // validé sans réflexion → donnée fausse). Vide tant que le VLM/l'utilisateur ne l'a pas fixé.
  const [vintage, setVintage] = useState<number | "">("");
  const [format, setFormat] = useState<BottleFormat>(BottleFormat.STANDARD);
  const [quantity, setQuantity] = useState(1);
  const [caveId, setCaveId] = useState("");
  const [slot, setSlot] = useState("");
  // Override d'apogée saisi sur l'écran de confirmation (années absolues) : appliqué
  // seulement si les DEUX bornes sont remplies (sinon estimation du moteur).
  const [adjFrom, setAdjFrom] = useState("");
  const [adjTo, setAdjTo] = useState("");

  const search = useQuery({ queryKey: ["search", query], queryFn: () => syncClient.searchCatalog({ query, pageSize: 8 }), enabled: query.trim().length >= 2 });
  const caves = useQuery({ queryKey: ["caves"], queryFn: () => caveClient.listCaves({}) }).data?.caves ?? [];
  const effectiveCave = caveId || caves[0]?.id || "";

  const wineRef: WineRef | null = wine
    ? { case: "wineId", value: wine.id }
    : manual
      ? { case: "manualWine", value: { displayName: manual.displayName, producer: manual.producer, wineType: manual.wineType, color: manual.color, appellation: manual.appellation } }
      : null;
  // Borne haute = today + 1 (millésimes en primeur). Bloque l'enregistrement tant que vide/aberrant.
  const vintageValid = typeof vintage === "number" && vintage >= 1900 && vintage <= today + 1;
  const override: ApogeeOverride | undefined =
    adjFrom.trim() && adjTo.trim()
      ? ({ window: { drinkFromYear: Number(adjFrom), drinkToYear: Number(adjTo) }, note: "" } as ApogeeOverride)
      : undefined;

  const add = useMutation({
    mutationFn: async () => {
      const parsed = parseSlot(slot);
      const res = await bottleClient.addBottle({
        wine: wineRef!,
        vintage: Number(vintage), format, quantity, caveId: effectiveCave, row: parsed?.row, column: parsed?.col, override,
      });
      // Photo scannée → image de l'exemplaire (best-effort : n'invalide pas l'ajout).
      const id = res.bottle?.id;
      if (id && scanFile) {
        try {
          const photo = await downscaleToJpeg(scanFile, 1024);
          await bottleClient.setBottlePhoto({ bottleId: id, photo });
        } catch (e) {
          console.error("échec enregistrement photo scannée", e);
        }
      }
      return res;
    },
    onSuccess: () => { qc.invalidateQueries(); onDone(`${quantity}× ${title()} ajoutée`); onClose(); },
  });

  const title = () => wine?.name?.display ?? manual?.displayName ?? "Bouteille";
  const manualFromScan = (f: LabelFields | null, q: string): ManualDraft =>
    f
      ? {
          displayName: [f.producer, f.cuvee].filter(Boolean).join(" ") || q,
          producer: f.producer,
          wineType: f.wineType || WineType.STILL,
          color: f.color || WineColor.RED,
          appellation: f.appellation,
        }
      : { displayName: q, producer: "", wineType: WineType.STILL, color: WineColor.RED, appellation: "" };
  const goManual = (f: LabelFields | null = scanned, q: string = query) => {
    setManual(manualFromScan(f, q));
    setWine(null);
    setStep("confirm");
  };
  const pick = (w: CatalogWine) => { setWine(w); setManual(null); setStep("confirm"); };

  // Vin (catalogue ou résultat OFF) → brouillon manuel pré-rempli.
  const manualFromWine = (w: CatalogWine): ManualDraft => ({
    displayName: w.name?.display || "",
    producer: w.producer?.display || "",
    wineType: w.wineType || WineType.STILL,
    color: w.color || WineColor.RED,
    appellation: w.appellation?.name?.display || "",
  });

  // Lookup d'un GTIN via SyncService.LookupBarcode (Open Food Facts live).
  // Match catalogue (id présent) → vin catalogue ; sinon résultat OFF → saisie
  // manuelle pré-remplie (pas d'id → l'apogée passera par manual_wine).
  async function lookupGtin(code: string) {
    const g = code.replace(/\D/g, "");
    if (g.length < 8) { setBarcodeError("Code-barres invalide (8 à 14 chiffres)."); return; }
    setBarcodeError(null);
    setBarcodeBusy(true);
    try {
      const res = await syncClient.lookupBarcode({ gtin: g });
      if (res.found && res.wine) {
        if (res.wine.id) pick(res.wine);
        else { setWine(null); setManual(manualFromWine(res.wine)); setStep("confirm"); }
      } else {
        setBarcodeError("Aucun vin pour ce code. Essayez la recherche ou la saisie manuelle.");
      }
    } catch (e) {
      setBarcodeError(`Échec du lookup : ${ConnectError.from(e).message}`);
    } finally {
      setBarcodeBusy(false);
    }
  }

  // Lit la photo → extraction VLM → cascade de matching (§7.2) :
  //   top-1 ≥ 0,72 et marge ≥ 0,10 → confirmation directe ;
  //   0,45 ≤ top-1 < 0,72        → écran de recherche pré-rempli (« est-ce l'un de ces vins ? ») ;
  //   top-1 < 0,45               → saisie manuelle pré-remplie.
  async function onScanFile(file: File) {
    setScanError(null);
    setScanHint(null);
    setScanFile(file);
    setStep("analyse");
    try {
      const image = new Uint8Array(await file.arrayBuffer());
      const res = await bottleClient.extractLabelFields({ image, mode: ExtractionMode.CLOUD_VLM });
      const f = res.fields ?? null;
      setScanned(f);
      if (f?.vintage) setVintage(f.vintage);
      const q = f ? [f.producer, f.cuvee, f.appellation].filter(Boolean).join(" ").trim() : "";
      setQuery(q);

      const cands = q ? (await syncClient.searchCatalog({ query: q, pageSize: 5 })).candidates : [];
      const top1 = cands[0]?.score ?? 0;
      const top2 = cands[1]?.score ?? 0;
      if (cands[0]?.wine && top1 >= 0.72 && top1 - top2 >= 0.1) {
        pick(cands[0].wine); // correspondance nette → confirmation directe
      } else if (top1 >= 0.45) {
        setScanHint("Est-ce l'un de ces vins ? Sinon, complétez à la main.");
        setStep("search");
      } else {
        goManual(f, q); // aucune correspondance fiable → saisie manuelle pré-remplie
      }
    } catch (e) {
      const msg = ConnectError.from(e).message;
      setScanError(msg.includes("non configuré")
        ? "Scan non configuré : ajoutez une clé VLM dans Compte → Scan d'étiquette."
        : `Échec du scan : ${msg}`);
      setStep("method");
    }
  }

  const titles: Record<Step, string> = { method: "Ajouter une bouteille", search: "Rechercher", barcode: "Code-barres", analyse: "Analyse", confirm: "Confirmer" };

  return (
    <Sheet title={titles[step]} onClose={onClose}>
      <input ref={fileRef} type="file" accept="image/*" capture="environment" className="hidden" onChange={(e) => { const f = e.target.files?.[0]; if (f) onScanFile(f); e.target.value = ""; }} />

      {step === "method" && (
        <div className="flex flex-col gap-2.5">
          <MethodButton primary icon={<Camera size={20} strokeWidth={1.9} />} title="Scanner l'étiquette" sub="Voie principale · VLM cloud" badge="Recommandé" onClick={() => fileRef.current?.click()} />
          <MethodButton icon={<ScanBarcode size={20} strokeWidth={1.9} />} title="Code-barres" sub="Lookup Open Food Facts (en direct)" onClick={() => { setBarcodeError(null); setStep("barcode"); }} />
          <MethodButton icon={<Search size={20} strokeWidth={1.9} />} title="Rechercher dans le catalogue" sub="Nom, domaine, appellation" onClick={() => setStep("search")} />
          <MethodButton icon={<PencilLine size={20} strokeWidth={1.9} />} title="Saisie manuelle" sub="Filet de sécurité — jamais bloqué" onClick={() => goManual(null, "")} />
          {scanError && <p className="m-0 mt-1 text-xs text-st-decline">{scanError}</p>}
        </div>
      )}

      {step === "analyse" && (
        <div className="flex flex-col items-center justify-center gap-4 py-16 animate-[floc-fade_.25s_ease]">
          <span className="grid size-14 place-items-center rounded-2xl bg-accent-soft text-accent animate-pulse">
            <Sparkles size={28} strokeWidth={1.8} />
          </span>
          <div className="text-center">
            <div className="text-[15px] font-[600]">Analyse de l'étiquette…</div>
            <div className="mt-1.5 font-mono text-[11.5px] text-faint">VLM cloud · extraction structurée</div>
          </div>
        </div>
      )}

      {step === "barcode" && (
        <div className="flex flex-col gap-3">
          <BackButton onClick={() => setStep("method")} />
          <p className="m-0 text-[12.5px] text-faint">Scannez ou saisissez le code-barres (EAN-13). Résolu en direct via Open Food Facts.</p>
          <BarcodeScanner onDetected={lookupGtin} busy={barcodeBusy} />
          <div className="flex gap-2">
            <Field className="font-mono tabular-nums" inputMode="numeric" placeholder="ex. 3760040510101" value={gtin} onChange={(e) => setGtin(e.target.value)} />
            <Button onClick={() => lookupGtin(gtin)} disabled={barcodeBusy || gtin.replace(/\D/g, "").length < 8} className="shrink-0">
              {barcodeBusy ? <Spinner size={16} /> : <Search size={16} />} Chercher
            </Button>
          </div>
          {barcodeError && <p className="m-0 text-xs text-st-decline">{barcodeError}</p>}
          <button onClick={() => goManual(null, "")} className="flex items-center gap-2 rounded-md border border-dashed border-border-strong px-3 py-[11px] text-[13.5px] text-muted transition active:scale-[.99]">
            <PencilLine size={16} /> Saisie manuelle
          </button>
        </div>
      )}

      {step === "search" && (
        <div className="flex flex-col gap-3">
          <BackButton onClick={() => setStep("method")} />
          {scanHint && <div className="flex items-center gap-2 rounded-md bg-accent-soft px-3 py-2.5 text-[12.5px] font-[500] text-accent"><Sparkles size={15} /> {scanHint}</div>}
          <div className="relative">
            <Search size={17} className="absolute left-3 top-[13px] text-faint" />
            <Field autoFocus placeholder="Rechercher un vin (nom, domaine, appellation)…" value={query} onChange={(e) => setQuery(e.target.value)} className="pl-9" />
          </div>
          {search.isFetching && <div className="p-2"><Spinner size={18} /></div>}
          <div className="flex flex-col gap-1.5">
            {(search.data?.candidates ?? []).map((c) => c.wine && (
              <button key={c.wine.id} onClick={() => pick(c.wine!)} className="flex items-center gap-2.5 rounded-md border border-border bg-surface px-3 py-[11px] text-left transition hover:border-border-strong active:scale-[.99]">
                <Wine size={18} className="shrink-0 text-faint" />
                <div className="min-w-0 flex-1">
                  <div className="truncate text-sm font-[560]">{c.wine.name?.display}</div>
                  <div className="text-xs text-muted">{c.wine.appellation?.name?.display || c.wine.region?.display || c.wine.country}</div>
                </div>
                <ChevronRight size={16} className="text-faint" />
              </button>
            ))}
          </div>
          <button onClick={() => goManual()} className="flex items-center gap-2 rounded-md border border-dashed border-border-strong px-3 py-[11px] text-[13.5px] text-muted transition active:scale-[.99]">
            <PencilLine size={16} /> Saisie manuelle{query ? ` « ${query} »` : ""}
          </button>
        </div>
      )}

      {step === "confirm" && (
        <div className="flex flex-col gap-3.5">
          <BackButton onClick={() => setStep("method")} />

          {/* En-tête identité : vignette + nom (vin catalogue) ou champs (manuel) */}
          {wine ? (
            <div className="flex items-center gap-3 rounded-lg border border-border bg-surface p-3 shadow-sm">
              <LabelPlaceholder type={wine.wineType ?? WineType.STILL} color={wine.color ?? WineColor.UNSPECIFIED} w={44} h={58} radius={9} caption="SCAN" />
              <div className="min-w-0 flex-1">
                <div className="truncate text-[15px] font-[600]">{wine.name?.display}</div>
                <div className="truncate text-xs text-muted">{wine.appellation?.name?.display || wine.region?.display || wine.country}</div>
              </div>
              <Button variant="quiet" className="px-2.5 py-1.5 text-[13px]" onClick={() => setStep("method")}>Changer</Button>
            </div>
          ) : manual ? (
            <div className="flex flex-col gap-2">
              <Labeled label="Vin *"><Field value={manual.displayName} onChange={(e) => setManual({ ...manual, displayName: e.target.value })} /></Labeled>
              <Labeled label="Producteur"><Field value={manual.producer} onChange={(e) => setManual({ ...manual, producer: e.target.value })} /></Labeled>
              <div className="grid grid-cols-2 gap-2">
                <Labeled label="Type *">
                  <Select value={manual.wineType} onChange={(e) => setManual({ ...manual, wineType: Number(e.target.value) })}>
                    {[WineType.STILL, WineType.SPARKLING, WineType.SWEET, WineType.FORTIFIED, WineType.ORANGE].map((t) => <option key={t} value={t}>{typeLabel(t)}</option>)}
                  </Select>
                </Labeled>
                <Labeled label="Couleur *">
                  <Select value={manual.color} onChange={(e) => setManual({ ...manual, color: Number(e.target.value) })}>
                    <option value={WineColor.RED}>Rouge</option>
                    <option value={WineColor.WHITE}>Blanc</option>
                    <option value={WineColor.ROSE}>Rosé</option>
                    <option value={WineColor.ORANGE}>Orange</option>
                  </Select>
                </Labeled>
              </div>
              <Labeled label="Appellation"><Field value={manual.appellation} onChange={(e) => setManual({ ...manual, appellation: e.target.value })} /></Labeled>
            </div>
          ) : null}

          <div className="grid grid-cols-2 gap-2">
            <Labeled label="Millésime *"><Field className="tabular-nums" type="number" inputMode="numeric" placeholder="ex. 2021" value={vintage} onChange={(e) => setVintage(e.target.value === "" ? "" : Number(e.target.value))} /></Labeled>
            <Labeled label="Quantité *"><Field className="tabular-nums" type="number" min={1} value={quantity} onChange={(e) => setQuantity(Math.max(1, Number(e.target.value)))} /></Labeled>
            <Labeled label="Format *">
              <Select value={format} onChange={(e) => setFormat(Number(e.target.value))}>
                <option value={BottleFormat.HALF}>37,5 cl</option>
                <option value={BottleFormat.STANDARD}>75 cl</option>
                <option value={BottleFormat.MAGNUM}>Magnum 1,5 L</option>
                <option value={BottleFormat.JEROBOAM}>Jéroboam 3 L</option>
              </Select>
            </Labeled>
            <Labeled label="Cave">
              <Select value={effectiveCave} onChange={(e) => setCaveId(e.target.value)} disabled={caves.length === 0}>
                {caves.length === 0 && <option value="">Aucune cave</option>}
                {caves.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
              </Select>
            </Labeled>
          </div>
          <Labeled label="Emplacement (optionnel — sinon sac de réception)">
            <Field className="font-mono" placeholder="ex. A-3" value={slot} onChange={(e) => setSlot(e.target.value)} />
          </Labeled>

          {/* Apogée pré-calculée (PreviewBottle) — montrée AVANT enregistrement */}
          <ApogeePreview
            wineRef={wineRef}
            vintage={vintage === "" ? 0 : vintage}
            today={today}
            override={override}
            adjFrom={adjFrom}
            adjTo={adjTo}
            setAdjFrom={setAdjFrom}
            setAdjTo={setAdjTo}
          />

          <div className="mt-1 flex gap-2">
            <Button variant="ghost" onClick={() => setStep("method")}>Retour</Button>
            <Button onClick={() => add.mutate()} disabled={add.isPending || !effectiveCave || !vintageValid || (!wine && !manual?.displayName)} className="flex-1">
              {add.isPending ? <Spinner size={16} /> : null} Enregistrer
            </Button>
          </div>
          {caves.length === 0 && <p className="m-0 text-xs text-st-decline">Créez d'abord une cave (données de démo depuis l'accueil).</p>}
        </div>
      )}
    </Sheet>
  );
}

function MethodButton({ icon, title, sub, primary, badge, onClick }: { icon: ReactNode; title: string; sub: string; primary?: boolean; badge?: string; onClick: () => void }) {
  return (
    <button
      onClick={onClick}
      className={`flex w-full items-center gap-3 rounded-lg border p-3.5 text-left transition active:scale-[.99] ${
        primary ? "border-transparent bg-accent text-accent-ink shadow-md" : "border-border bg-surface shadow-sm hover:border-border-strong"
      }`}
    >
      <span className={`grid size-10 shrink-0 place-items-center rounded-[11px] ${primary ? "bg-white/20 text-accent-ink" : "bg-surface-2 text-accent"}`}>{icon}</span>
      <span className="min-w-0 flex-1">
        <span className="flex items-center gap-2">
          <span className="text-[15.5px] font-[600]">{title}</span>
          {badge && <span className={`rounded-full px-[7px] py-0.5 text-[10.5px] font-[600] ${primary ? "bg-white/20 text-accent-ink" : "bg-accent-soft text-accent"}`}>{badge}</span>}
        </span>
        <span className={`mt-0.5 block text-[12.5px] ${primary ? "text-accent-ink/90" : "text-muted"}`}>{sub}</span>
      </span>
      <ChevronRight size={17} className={primary ? "text-accent-ink/70" : "text-faint"} />
    </button>
  );
}

// Scan caméra via zxing-wasm (WebAssembly) : fonctionne sur iOS Safari, contrairement
// à l'API native BarcodeDetector. La saisie manuelle du GTIN reste disponible en repli.
function BarcodeScanner({ onDetected, busy }: { onDetected: (code: string) => void; busy: boolean }) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const [on, setOn] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  useEffect(() => {
    if (!on) return;
    let stream: MediaStream | null = null;
    let timer = 0;
    let stopped = false;
    (async () => {
      try {
        // iOS Safari n'expose mediaDevices que sur une origine sécurisée (HTTPS ou localhost).
        if (!window.isSecureContext || !navigator.mediaDevices?.getUserMedia) {
          setErr("Le scan caméra nécessite une connexion HTTPS. Ouvrez l'app en https:// ou saisissez le code à la main.");
          setOn(false);
          return;
        }
        stream = await navigator.mediaDevices.getUserMedia({ video: { facingMode: "environment" } });
        if (stopped) { stream.getTracks().forEach((t) => t.stop()); return; }
        const v = videoRef.current;
        if (!v) return;
        v.srcObject = stream;
        await v.play();
        const tick = async () => {
          if (stopped) return;
          try {
            const code = await detectBarcode(v);
            if (code) { setOn(false); onDetected(code); return; }
          } catch { /* frame transitoire non décodable : on retente */ }
          if (!stopped) timer = window.setTimeout(tick, 250); // décodage WASM : on espace les tentatives
        };
        tick();
      } catch (e) {
        const name = e instanceof Error ? e.name : "";
        setErr(name === "NotAllowedError"
          ? "Accès caméra refusé — autorisez-le dans les réglages, ou saisissez le code à la main."
          : "Caméra indisponible — saisissez le code à la main.");
        setOn(false);
      }
    })();
    return () => { stopped = true; clearTimeout(timer); stream?.getTracks().forEach((t) => t.stop()); };
  }, [on, onDetected]);

  return (
    <div className="flex flex-col gap-2">
      {on ? (
        <div className="relative overflow-hidden rounded-lg border border-border-strong bg-black" style={{ aspectRatio: "3/2" }}>
          <video ref={videoRef} muted playsInline className="size-full object-cover" />
          <div className="pointer-events-none absolute inset-x-[18%] inset-y-[34%] rounded-md border-2 border-white/70" />
          <button onClick={() => setOn(false)} className="absolute right-2 top-2 rounded-md bg-black/55 px-2.5 py-1 text-[12px] font-[520] text-white active:scale-95">Arrêter</button>
        </div>
      ) : (
        <button onClick={() => { setErr(null); setOn(true); }} disabled={busy} className="flex items-center justify-center gap-2 rounded-md border border-accent-line bg-accent-soft px-3 py-3 text-sm font-[560] text-accent transition active:scale-[.99] disabled:opacity-60">
          <Camera size={17} /> Scanner avec la caméra
        </button>
      )}
      {err && <p className="m-0 text-xs text-st-decline">{err}</p>}
    </div>
  );
}

function BackButton({ onClick }: { onClick: () => void }) {
  return (
    <button onClick={onClick} className="-mt-1 inline-flex w-fit items-center gap-1 text-[13px] font-[520] text-muted transition hover:text-text">
      <ChevronLeft size={16} /> Méthodes
    </button>
  );
}

// Bloc d'apogée pré-calculée : appelle PreviewBottle (sans persistance) et affiche
// la courbe + fenêtre + statut. Dégrade proprement si l'estimation est indisponible.
function ApogeePreview({
  wineRef,
  vintage,
  today,
  override,
  adjFrom,
  adjTo,
  setAdjFrom,
  setAdjTo,
}: {
  wineRef: WineRef | null;
  vintage: number;
  today: number;
  override: ApogeeOverride | undefined;
  adjFrom: string;
  adjTo: string;
  setAdjFrom: (v: string) => void;
  setAdjTo: (v: string) => void;
}) {
  const [adjust, setAdjust] = useState(false);
  const enabled = !!wineRef && Number.isFinite(vintage) && vintage > 1900;
  const key = wineRef?.case === "wineId" ? wineRef.value : JSON.stringify(wineRef?.value ?? {});
  const ovKey = override ? `${override.window?.drinkFromYear}-${override.window?.drinkToYear}` : "";
  const preview = useQuery({
    queryKey: ["preview", key, vintage, ovKey],
    queryFn: () => bottleClient.previewBottle({ wine: wineRef!, vintage, override }),
    enabled,
    retry: false,
    staleTime: 30_000,
  });
  const maturity = preview.data?.maturity;

  return (
    <div className="flex flex-col gap-3 rounded-lg border border-border bg-surface p-3.5 shadow-sm">
      <div className="flex items-center justify-between">
        <span className="inline-flex items-center gap-2 text-[13px] font-[600]"><Gauge size={16} className="text-accent" /> Apogée pré-calculée</span>
        <button onClick={() => setAdjust((a) => !a)} className="text-[12.5px] font-[520] text-accent active:scale-95">{adjust ? "OK" : "Ajuster"}</button>
      </div>

      {preview.isFetching ? (
        <div className="grid h-[150px] place-items-center rounded-lg border border-border bg-surface-2"><Spinner size={18} /></div>
      ) : maturity ? (
        <>
          <ApogeeCurve maturity={maturity} vintage={vintage} today={today} />
          <div className="flex items-center gap-2">
            <StatusChip status={maturity.status} />
            {maturity.window?.drinkFromYear && maturity.window?.drinkToYear && (
              <span className="tabular-nums font-mono text-[12px] text-faint">{maturity.window.drinkFromYear}–{maturity.window.drinkToYear}</span>
            )}
          </div>
        </>
      ) : (
        <p className="m-0 font-mono text-[12px] text-faint">{enabled ? "Estimation indisponible — sera calculée à l'enregistrement." : "Renseignez l'identité + le millésime pour l'estimation."}</p>
      )}

      {adjust && (
        <div className="flex flex-col gap-2 border-t border-border pt-3 animate-[floc-fade_.2s_ease]">
          <p className="m-0 text-[11.5px] text-faint">Fenêtre manuelle (années absolues). Renseignez les deux bornes pour remplacer l'estimation ; videz-les pour revenir au calcul automatique.</p>
          <div className="grid grid-cols-2 gap-2">
            <Labeled label="À boire dès"><Field className="tabular-nums" type="number" placeholder="ex. 2026" value={adjFrom} onChange={(e) => setAdjFrom(e.target.value)} /></Labeled>
            <Labeled label="Jusqu'à"><Field className="tabular-nums" type="number" placeholder="ex. 2034" value={adjTo} onChange={(e) => setAdjTo(e.target.value)} /></Labeled>
          </div>
        </div>
      )}
    </div>
  );
}

function parseSlot(s: string): { row: number; col: number } | undefined {
  const m = s.trim().toUpperCase().match(/^([A-Z])-?(\d+)$/);
  if (!m) return undefined;
  return { row: m[1].charCodeAt(0) - 65, col: parseInt(m[2], 10) - 1 };
}
