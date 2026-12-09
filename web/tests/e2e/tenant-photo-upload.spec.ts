import { expect, test } from "@playwright/test";

test("an incomplete photo response leaves the property and review link usable", async ({ page }) => {
  const exceptions: string[] = [];
  page.on("pageerror", error => exceptions.push(error.message));
  await page.route("**/api/properties/42/tenant-photos*", route =>
    route.fulfill({ json: {} }),
  );
  await page.goto("/properties/42");
  await expect(page.locator("#tenant-photos").getByRole("alert")).toContainText(
    "Tenant photos could not be loaded.",
  );
  await page.getByRole("link", { name: "Review this rental" }).click();
  await expect(page).toHaveURL(/\/landlords\/7\/review\?property=42/);
  expect(exceptions).toEqual([]);
});

test("a signed-in tenant submits a photo for moderation and can remove it", async ({
  page,
}) => {
  let pending = false;
  const caption = "Brick entrance from the sidewalk";
  await page.route("**/api/auth/me", (r) =>
    r.fulfill({
      json: { handle: "fixture_tenant", verification_required: false },
    }),
  );
  await page.route("**/api/properties/42/tenant-photos*", async (r) => {
    if (r.request().method() === "POST") {
      const input = r.request().postDataJSON();
      expect(input).toMatchObject({
        rights: true,
        caption,
        content_type: "image/png",
      });
      return r.fulfill({
        status: 201,
        json: {
          id: 83,
          upload_url:
            "/tenant-upload/test/photo-inbox/fixture.upload?signature=test",
        },
      });
    }
    return r.fulfill({
      json: {
        items:
          pending && r.request().url().includes("mine=1")
            ? [{ id: 83, caption, status: "pending" }]
            : [],
      },
    });
  });
  await page.route("**/tenant-upload/**", (r) => {
    expect(r.request().method()).toBe("PUT");
    expect(r.request().headers()["content-type"]).toBe("image/png");
    return r.fulfill({ status: 200, body: "" });
  });
  await page.route("**/api/tenant-photos/83/complete", (r) => {
    pending = true;
    return r.fulfill({ json: { status: "pending" } });
  });
  await page.route("**/api/tenant-photos/83", (r) => {
    expect(r.request().method()).toBe("DELETE");
    pending = false;
    return r.fulfill({ json: { status: "removed" } });
  });
  await page.goto("/properties/42");
  const section = page.locator("#tenant-photos");
  await section.getByRole("button", { name: "Add a property photo" }).click();
  await section
    .getByLabel("Property photo (JPG or PNG, up to 5 MiB)")
    .setInputFiles({
      name: "camera.png",
      mimeType: "image/png",
      buffer: Buffer.from(
        "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/2C4AAAAASUVORK5CYII=",
        "base64",
      ),
    });
  await section.getByLabel("Caption").fill(caption);
  await section.getByRole("checkbox").check();
  await section.getByRole("button", { name: "Submit for moderation" }).click();
  await expect(section.getByRole("status")).toHaveText(
    "Photo submitted for moderation.",
  );
  await expect(section.getByRole("img")).toHaveCount(0);
  await expect(section.getByRole("listitem")).toContainText("pending");
  page.once("dialog", (d) => d.accept());
  await section.getByRole("button", { name: "Remove " + caption }).click();
  await expect(section.getByRole("status")).toHaveText("Photo removed.");
  await expect(section.getByRole("listitem")).toHaveCount(0);
});
