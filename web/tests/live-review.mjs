// Exercises the browser, Next's cookie proxy, Go, and PostGIS together.
// Requires a disposable TEST_DATABASE_URL, Go, psql and a completed web build.
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { resolve, join } from "node:path";
import { spawn, spawnSync } from "node:child_process";
import { setTimeout as delay } from "node:timers/promises";
import { chromium } from "@playwright/test";

const web = process.cwd(),
  root = resolve(web, "..");
const target = new URL(process.env.TEST_DATABASE_URL || "invalid:");
if (!["postgresql:", "postgres:"].includes(target.protocol))
  throw Error("Set TEST_DATABASE_URL to an isolated PostGIS test database.");
if (
  process.env.DATABASE_URL &&
  new URL(process.env.DATABASE_URL).pathname === target.pathname
)
  throw Error(
    "Provide a test database separate from the application database.",
  );
const schema = "atlas_web_" + randomUUID().replaceAll("-", ""),
  token = randomUUID();
const api = "http://127.0.0.1:4322",
  site = "http://127.0.0.1:4321";
const sqlEnv = {
  ...process.env,
  PGHOST: target.hostname,
  PGPORT: target.port || "5432",
  PGDATABASE: decodeURIComponent(target.pathname.slice(1)),
  PGUSER: decodeURIComponent(target.username),
  PGPASSWORD: decodeURIComponent(target.password),
  PGSSLMODE: target.searchParams.get("sslmode") || "prefer",
};
function command(exe, args, env, cwd = root) {
  const r = spawnSync(exe, args, {
    cwd,
    env,
    encoding: "utf8",
    windowsHide: true,
  });
  if (r.error || r.status !== 0)
    throw r.error || Error(exe + " failed: " + r.stderr);
  return r.stdout.trim();
}
function sql(query, scoped = false) {
  return command(
    "psql",
    ["-X", "-A", "-t", "-v", "ON_ERROR_STOP=1", "-c", query],
    scoped
      ? { ...sqlEnv, PGOPTIONS: "-c search_path=" + schema + ",public" }
      : sqlEnv,
  );
}
const children = [];
let browser,
  created = false;
const temp = await mkdtemp(join(tmpdir(), "atlas-browser-"));
function start(exe, args, env, cwd) {
  const child = spawn(exe, args, {
    cwd,
    env,
    windowsHide: true,
    stdio: "ignore",
  });
  children.push(child);
  return child;
}
async function ready(url, child) {
  for (let attempt = 0; attempt < 100; attempt++) {
    if (child.exitCode !== null) throw Error("Test server exited early");
    try {
      if ((await fetch(url, { signal: AbortSignal.timeout(2000) })).ok) return;
    } catch {}
    await delay(150);
  }
  throw Error("Test server did not become ready: " + url);
}
try {
  for (const base of [api, site]) {
    let taken = false;
    try {
      await fetch(base, { signal: AbortSignal.timeout(500) });
      taken = true;
    } catch {}
    if (taken) throw Error("Test port is already in use: " + base);
  }
  sql("CREATE SCHEMA " + schema);
  created = true;
  assert.equal(sql("SELECT current_schema()", true), schema);
  const isolated = new URL(target);
  isolated.searchParams.set("search_path", schema + ",public");
  const serviceEnv = {
    ...process.env,
    DATABASE_URL: isolated.href,
    API_ADDR: "127.0.0.1:4322",
    PUBLIC_ORIGIN: site,
    MODERATOR_TOKEN: token,
    COOKIE_SECURE: "false",
  };
  command("go", ["run", "./cmd/migrate"], serviceEnv);
  const id = sql(
    "INSERT INTO landlords(identity_key,name,kind) VALUES('browser-test','Browser Test Cooperative','corporation') RETURNING id",
    true,
  ).split(/\s+/)[0];
  assert.match(id, /^\d+$/);
  sql(
    `WITH rental AS (
    INSERT INTO properties(identity_key,address,city,state,zip)
    VALUES('browser-test-rental','12 Fixture St','Fixture City','NY','00000') RETURNING id
  ) INSERT INTO relationships(landlord_id,property_id,source_id,external_id,role,verification,confidence)
    SELECT ${id},rental.id,'NY/public-developments','browser-relationship','manager','documented',1 FROM rental`,
    true,
  );
  const binary = join(temp, process.platform === "win32" ? "api.exe" : "api");
  command("go", ["build", "-o", binary, "./cmd/api"], serviceEnv);
  const service = start(binary, [], serviceEnv, root);
  await ready(api + "/api/health", service);
  const server = start(
    process.execPath,
    [".next/standalone/server.js"],
    {
      ...process.env,
      API_ORIGIN: api,
      PUBLIC_ORIGIN: site,
      PORT: "4321",
      HOSTNAME: "127.0.0.1",
    },
    web,
  );
  await ready(site + "/account", server);
  browser = await chromium.launch({
    channel: process.env.PLAYWRIGHT_CHANNEL || undefined,
  });
  const page = await browser.newPage();
  const rentalId = sql(
    "SELECT id FROM properties WHERE identity_key='browser-test-rental'",
    true,
  );
  await page.goto(site + "/landlords/" + id + "/review?property=" + rentalId);
  await page
    .getByRole("link", { name: "Sign in or create an account" })
    .click();
  await page
    .getByRole("button", { name: "New here? Create an account" })
    .click();
  await page.getByLabel("Public alias").fill("browser_tenant");
  await page
    .getByLabel("Password", { exact: true })
    .fill("test-only-secret-" + randomUUID());
  await page
    .getByRole("button", { name: "Create account", exact: true })
    .click();
  await page.getByRole("radio", { name: "4 out of 5" }).check();
  assert.equal(
    await page.getByLabel("Rental property (optional)").inputValue(),
    rentalId,
  );
  await page.getByText("Property ratings (optional)").click();
  await page
    .getByRole("combobox", { name: "Noise levels", exact: true })
    .selectOption("3");
  await page.getByLabel("Start month").fill("2023-01");
  await page.getByLabel("End or latest month").fill("2023-12");
  const body =
    "The lease terms were clear and repair requests were acknowledged promptly.";
  await page.getByLabel("Your experience").fill(body);
  await page.getByLabel("Would you rent from them again?").selectOption("yes");
  await page.getByText("Category ratings (optional)").click();
  await page
    .getByRole("combobox", { name: "Communication", exact: true })
    .selectOption("5");
  await page.getByRole("button", { name: "Submit for moderation" }).click();
  await page.getByRole("heading", { name: "Review submitted" }).waitFor();
  const review = sql(
    "SELECT id FROM reviews WHERE status='pending' AND landlord_id=" + id,
    true,
  );
  assert.match(review, /^\d+$/);
  assert.equal(
    sql(
      "SELECT score FROM review_scores WHERE review_id=" +
        review +
        " AND category='communication'",
      true,
    ),
    "5",
  );
  let profile = await (await fetch(site + "/api/landlords/" + id)).json();
  assert.equal(profile.review_count, 0);
  let rental = await (await fetch(site + "/api/properties/" + rentalId)).json();
  assert.equal(rental.scores?.length, 0);
  const decision = await fetch(api + "/api/admin/reviews/" + review, {
    method: "PATCH",
    headers: {
      authorization: "Bearer " + token,
      "content-type": "application/json",
    },
    body: JSON.stringify({
      status: "published",
      reason: "Automated test moderation in isolated schema.",
    }),
  });
  assert.equal(decision.status, 200);
  profile = await (await fetch(site + "/api/landlords/" + id)).json();
  assert.equal(profile.review_count, 1);
  assert.equal(profile.rating, 4);
  assert.equal(profile.reviews[0].body, body);
  assert.equal(profile.reviews[0].handle, "browser_tenant");
  assert.equal(profile.reviews[0].start_month, undefined);
  await page.goto(site + "/landlords/" + id);
  await page.getByText(body, { exact: true }).waitFor();
  await page.getByRole("link", { name: "12 Fixture St", exact: true }).click();
  await page
    .getByRole("heading", { name: "12 Fixture St", exact: true })
    .waitFor();
  assert.match(
    await page.locator(".propertyScoreGrid").innerText(),
    /Noise levels/,
  );
  rental = await (await fetch(site + "/api/properties/" + rentalId)).json();
  const noise = rental.scores.find((x) => x.category === "noise");
  assert.equal(Number(noise.average), 3);
  assert.equal(noise.count, 1);
  await page.goto(site + "/contribute?mode=add-rental&landlord=" + id);
  const street = "34 Browser Fixture Avenue";
  await page.getByLabel("Rental street address").fill(street);
  await page.getByLabel("City", { exact: true }).fill("Fixture City");
  await page
    .getByRole("combobox", { name: "State", exact: true })
    .selectOption("NY");
  await page.getByLabel("ZIP code").fill("12345");
  await page.getByLabel("Role at this rental").selectOption("manager");
  await page
    .getByLabel("Supporting details (optional)")
    .fill("Isolated end-to-end rental contribution fixture.");
  const receipt = page.waitForResponse(
    (r) =>
      r.url().endsWith("/api/submissions") && r.request().method() === "POST",
  );
  await page.getByRole("button", { name: "Submit for review" }).click();
  const submitted = await (await receipt).json();
  assert.equal(submitted.status, "pending");
  await page
    .getByRole("heading", { name: "Submission pending review" })
    .waitFor();
  const lookup = async () =>
    await (
      await fetch(
        site +
          "/api/properties?" +
          new URLSearchParams({ q: street, state: "NY" }),
      )
    ).json();
  assert.equal(
    (await lookup()).items.filter((row) => row.address === street).length,
    0,
  );
  const moderated = await fetch(
    api + "/api/admin/submissions/" + submitted.id,
    {
      method: "PATCH",
      headers: {
        authorization: "Bearer " + token,
        "content-type": "application/json",
      },
      body: JSON.stringify({
        status: "approved",
        reason: "Verified synthetic record in isolated browser test.",
      }),
    },
  );
  assert.equal(moderated.status, 200, await moderated.text());
  const accepted = (await lookup()).items.find((row) => row.address === street);
  assert.ok(accepted);
  const approvedProperty = await (
    await fetch(site + "/api/properties/" + accepted.id)
  ).json();
  assert.ok(
    approvedProperty.relationships.some(
      (r) => String(r.landlord_id) === id && r.role === "manager",
    ),
  );
  console.log(
    "PASS: real account, session cookie, private tenancy dates, separate property ratings, moderation, public aggregates, typed rental contribution and approval",
  );
} finally {
  await browser?.close();
  for (const child of children.reverse()) {
    if (child.exitCode !== null) continue;
    const ended = new Promise((resolve) => child.once("exit", resolve));
    child.kill();
    await Promise.race([ended, delay(3000)]);
  }
  if (created) sql("DROP SCHEMA " + schema + " CASCADE");
  await rm(temp, { recursive: true, force: true });
}
