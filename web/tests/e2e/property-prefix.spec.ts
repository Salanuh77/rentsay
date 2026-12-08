import { expect, test } from "@playwright/test";

for (const path of ["/properties?", "/discover?search=address&"]) {
  test("numbered street searches can expand to address fragments at " + path, async ({page}) => {
    await page.goto(path + "q=12+Arbor&state=ME");
    await expect(page.locator('main a[href="/properties/801"]').first()).toBeVisible();
    await expect(page.locator('main a[href="/properties/802"]')).toHaveCount(0);
    await page.getByRole("link", { name: "Search anywhere in addresses" }).click();
    await page.waitForURL((url) => url.searchParams.get("match") === "contains");
    const search = new URL(page.url()).searchParams;
    expect(search.get("match")).toBe("contains");
    expect(search.get("state")).toBe("ME");
    expect(search.get("q")).toBe("12 Arbor");
    await expect(page.locator('main a[href="/properties/802"]').first()).toBeVisible();
  });
}
