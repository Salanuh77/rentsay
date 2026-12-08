// A publisher-specific acquisition option for a licensed page that requires rendering.
import { chromium } from "@playwright/test";
import { readFile, writeFile, rename, rm } from "node:fs/promises";
import { randomUUID } from "node:crypto";

const [manifest, destination] = process.argv.slice(2);
if (!manifest || !destination) throw Error("Supply a publisher manifest and output JSON path");
const cfg = JSON.parse(await readFile(manifest, "utf8"));
const origin = new URL(cfg.page).origin;
if (new URL(cfg.page).protocol !== "https:" || new URL(cfg.rights_url).protocol !== "https:" ||
    cfg.browser_collection_authorized !== true || !["response","table"].includes(cfg.mode)) {
  throw Error("Configure a licensed HTTPS publisher page with permission for browser collection");
}
const fields = Object.entries(cfg.fields);
if (!fields.length || fields.some(([key]) => !["id","property","url","description","date"].includes(key))) {
  throw Error("Select public rental record fields");
}
const get = (row,path) => path.split(".").reduce((obj,key) => obj?.[key],row);
const temporary = destination + "." + randomUUID() + ".tmp";
const browser = await chromium.launch({channel:process.env.PLAYWRIGHT_CHANNEL || "chrome"});
try {
  const page = await browser.newPage({serviceWorkers:"block",acceptDownloads:false});
  if (cfg.mode === "response" && new URL(cfg.endpoint).origin !== origin) throw Error("Select a same-origin publisher endpoint");
  const authorizedPost = req => req.url() === cfg.endpoint && cfg.operation &&
    req.method() === "POST" && req.postDataJSON()?.operationName === cfg.operation;
  await page.route("**/*", route => {
    const req = route.request();
    const permitted = new URL(req.url()).origin === origin &&
      (["GET","HEAD"].includes(req.method()) || authorizedPost(req)) &&
      !["image","media","font"].includes(req.resourceType());
    return permitted ? route.continue() : route.abort();
  });
  let rows;
  if (cfg.mode === "response") {
    const [res] = await Promise.all([
      page.waitForResponse(r => r.url()===cfg.endpoint &&
        (cfg.operation ? authorizedPost(r.request()) : r.request().method()==="GET")),
      page.goto(cfg.page,{waitUntil:"domcontentloaded"}),
    ]);
    if (!res.ok() || !/json/i.test(res.headers()["content-type"] || "")) throw Error("Expected a successful structured response");
    const size = Number(res.headers()["content-length"]);
    if (size > 2_000_000) throw Error("Publisher response exceeds 2 MB");
    const body = await res.body();
    if (body.length > 2_000_000) throw Error("Publisher response exceeds 2 MB");
    const data = JSON.parse(body.toString("utf8"));
    rows = cfg.items ? get(data,cfg.items) : data;
  } else {
    if (!/^[A-Za-z][A-Za-z0-9_-]*$/.test(cfg.element_id)) throw Error("Select the agreed publisher table ID");
    await page.goto(cfg.page,{waitUntil:"domcontentloaded"});
    const table = page.locator("table#"+cfg.element_id);
    await table.locator("tr").nth(1).waitFor();
    rows = await table.evaluate(el => {
      if (el.rows.length>2001) throw Error("Publisher table exceeds 2,000 records");
      const [headers,...data] = Array.from(el.rows,r=>Array.from(r.cells,c=>c.textContent.trim()));
      return data.map(row=>Object.fromEntries(headers.map((name,k)=>[name,row[k]])));
    });
  }
  if (!Array.isArray(rows) || !rows.length || rows.length>2000) throw Error("Expected 1–2,000 publisher records");
  const selected = rows.map(row=>Object.fromEntries(fields.map(([key,path])=>{
    const value=get(row,path);
    if (value == null || typeof value==="object") throw Error("Missing requested publisher field");
    return [key,value];
  })));
  await writeFile(temporary,JSON.stringify(selected),{flag:"wx"});
  await rename(temporary,destination);
  console.log("Selected",selected.length,"records");
} finally {
  await browser.close();
  await rm(temporary,{force:true});
}
