import { BottleFormat } from "@gen/floc/bottle/v1/bottle_pb";

import { bottleClient, caveClient, syncClient } from "./connect";

// Crée une cave de démonstration + quelques bouteilles du catalogue réel, avec des
// millésimes variés pour peupler les différents paliers de maturité. Idempotent côté
// appelant (on ne l'appelle que si l'instance est vide).
const PICKS: { q: string; vintage: number; quantity: number; place?: [number, number] }[] = [
  { q: "margaux", vintage: 2015, quantity: 6, place: [0, 0] },
  { q: "pomerol", vintage: 2007, quantity: 3, place: [0, 1] },
  { q: "sancerre", vintage: 2022, quantity: 2, place: [1, 0] },
  { q: "chablis", vintage: 2019, quantity: 4, place: [1, 2] },
  { q: "hermitage", vintage: 2011, quantity: 2 },
  { q: "champagne", vintage: 2016, quantity: 3 },
];

export async function seedDemo(): Promise<void> {
  const { cave } = await caveClient.createCave({ name: "Cellier principal", rows: 4, columns: 6 });
  const caveId = cave!.id;
  for (const p of PICKS) {
    const res = await syncClient.searchCatalog({ query: p.q, pageSize: 1 });
    const wine = res.candidates[0]?.wine;
    if (!wine) continue;
    await bottleClient.addBottle({
      wine: { case: "wineId", value: wine.id },
      vintage: p.vintage,
      format: BottleFormat.STANDARD,
      quantity: p.quantity,
      caveId,
      row: p.place?.[0],
      column: p.place?.[1],
    });
  }
}
