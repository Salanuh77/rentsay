import { cp } from "node:fs/promises";
// Next traces server dependencies; CSS, fonts, client chunks and map workers ship alongside them.
await cp(".next/static", ".next/standalone/.next/static", { recursive: true });

await cp("public", ".next/standalone/public", {recursive:true});
