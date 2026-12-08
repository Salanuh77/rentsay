// A publisher-specific acquisition option for a licensed page that requires rendering.
import { chromium } from "@playwright/test";
import { readFile, writeFile, rename, rm } from "node:fs/promises";
import { randomUUID } from "node:crypto";
import { selectPublisherRows } from "./select-publisher-rows.mjs";

const [manifest, destination] = process.argv.slice(2);
if (!manifest || !destination) throw Error("Supply a publisher manifest and output JSON path");
const cfg = JSON.parse(await readFile(manifest, "utf8"));
const temporary = destination + "." + randomUUID() + ".tmp";
const browser = await chromium.launch({channel:process.env.PLAYWRIGHT_CHANNEL || "chrome"});
try {
  const page = await browser.newPage({serviceWorkers:"block",acceptDownloads:false});
  const selected = await selectPublisherRows(page, cfg);
  await writeFile(temporary,JSON.stringify(selected),{flag:"wx"});
  await rename(temporary,destination);
  console.log("Selected",selected.length,"records");
} finally {
  await browser.close();
  await rm(temporary,{force:true});
}
