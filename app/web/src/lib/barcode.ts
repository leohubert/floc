import { prepareZXingModule, readBarcodes, type ReaderOptions } from "zxing-wasm/reader";
import wasmUrl from "zxing-wasm/reader/zxing_reader.wasm?url";

// Sert le binaire WASM depuis le bundle local plutôt que le CDN jsDelivr par défaut
// (l'app cible l'auto-hébergement, cf. lib/image.ts).
prepareZXingModule({
  overrides: { locateFile: (path: string, prefix: string) => (path.endsWith(".wasm") ? wasmUrl : prefix + path) },
});

// Codes-barres produits uniquement (cohérent avec le lookup GTIN d'Open Food Facts).
const OPTIONS: ReaderOptions = { formats: ["EAN13", "EAN8", "UPCA", "UPCE"], tryHarder: true };

// Canvas réutilisé entre les frames pour éviter une réallocation à chaque tick.
let canvas: HTMLCanvasElement | null = null;

// Décode une frame vidéo via zxing-wasm. Renvoie le 1er code valide, ou null si rien
// de lisible (le scanner appellera de nouveau à la frame suivante).
export async function detectBarcode(video: HTMLVideoElement): Promise<string | null> {
  const w = video.videoWidth;
  const h = video.videoHeight;
  if (!w || !h) return null;
  canvas ??= document.createElement("canvas");
  canvas.width = w;
  canvas.height = h;
  const ctx = canvas.getContext("2d", { willReadFrequently: true });
  if (!ctx) return null;
  ctx.drawImage(video, 0, 0, w, h);
  const results = await readBarcodes(ctx.getImageData(0, 0, w, h), OPTIONS);
  return results.find((r) => r.isValid && r.text)?.text ?? null;
}
