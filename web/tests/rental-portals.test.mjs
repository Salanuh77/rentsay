import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";
import { states } from "../lib/states.mjs";

test("each rental portal has a unique HTTPS destination and an explicit geographic scope", async () => {
  const portals = JSON.parse(await readFile(new URL("../lib/rental-portals.json", import.meta.url)));
  const allowedStates = new Set(states.map(([, code]) => code));
  assert.equal(new Set(portals.map((p) => p.url)).size, portals.length);
  for (const p of portals) {
    assert.ok(allowedStates.has(p.state));
    assert.ok(p.area && p.name && p.description);
    const url = new URL(p.url);
    assert.equal(url.protocol, "https:");
    assert.equal(url.username + url.password + url.search, "");
  }
});
