// Redimensionnement d'image côté client avant upload : on n'envoie jamais la
// photo brute du téléphone (plusieurs Mo) — on borne le grand côté et on encode
// en JPEG. Garde la base/le réseau légers (cohérent self-host / Raspberry Pi).
export async function downscaleToJpeg(file: File, maxDim = 1024, quality = 0.85): Promise<Uint8Array> {
  const bitmap = await createImageBitmap(file);
  const scale = Math.min(1, maxDim / Math.max(bitmap.width, bitmap.height));
  const w = Math.max(1, Math.round(bitmap.width * scale));
  const h = Math.max(1, Math.round(bitmap.height * scale));

  const canvas = document.createElement("canvas");
  canvas.width = w;
  canvas.height = h;
  const ctx = canvas.getContext("2d");
  if (!ctx) throw new Error("canvas 2D indisponible");
  ctx.drawImage(bitmap, 0, 0, w, h);
  bitmap.close?.();

  const blob = await new Promise<Blob>((resolve, reject) =>
    canvas.toBlob((b) => (b ? resolve(b) : reject(new Error("encodage JPEG échoué"))), "image/jpeg", quality),
  );
  return new Uint8Array(await blob.arrayBuffer());
}
