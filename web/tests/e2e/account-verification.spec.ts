import { expect, test, type Page } from "@playwright/test";

// Fixture-only aliases and tokens. The simulated identity provider never leaves the browser.
test.use({ trace: "off", video: "off", screenshot: "off" });

async function simulateGoogle(page: Page, callbackQuery: string) {
  await page.route("**/api/auth/google/start*", async (route) => {
    const start = await route.fetch({ maxRedirects: 0 });
    const headers = start.headers();
    expect(start.status()).toBe(303);
    expect(new URL(headers.location).origin).toBe(
      "https://accounts.google.com",
    );
    expect(headers["set-cookie"]).toContain("fixture_google_state=");
    await route.fulfill({
      status: 302,
      headers: {
        "set-cookie": headers["set-cookie"],
        location: "/api/auth/google/callback?" + callbackQuery,
      },
      body: "",
    });
  });
}

test("Google consent returns a renter to their intended contribution with their public alias", async ({
  page,
}) => {
  await simulateGoogle(page, "code=accepted&state=fixture");
  await page.goto("/account?next=%2Fcontribute%3Fmode%3Dproperty");
  await page.getByRole("link", { name: "Continue with Google" }).click();
  await expect(page).toHaveURL(/\/contribute\?mode=property$/);
  await expect(
    page.getByText("renter_google_fixture", { exact: true }),
  ).toBeVisible();
  await expect(page.getByLabel("Rental street address")).toBeVisible();
});

test("cancelled Google consent returns to an account form that can still sign in", async ({
  page,
}) => {
  await simulateGoogle(page, "error=access_denied");
  await page.goto("/account?next=%2Fcontribute%3Fmode%3Dproperty");
  await page.getByRole("link", { name: "Continue with Google" }).click();
  await expect(page.getByText(/Google sign-in didn’t finish/)).toBeVisible();
  await expect(page.getByLabel("Public alias")).toBeVisible();
  await page.getByLabel("Public alias", { exact: true }).fill("fixture_renter");
  await page.getByLabel("Password", { exact: true }).fill("example-password");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page).toHaveURL(/\/contribute\?mode=property$/);
});

test("an existing user explicitly connects Google and keeps their original public alias", async ({
  page,
  context,
}, info) => {
  const handle = "connect_" + info.project.name;
  await context.request.post("/api/auth/register", {
    data: {
      handle,
      email: handle + "@example.test",
      password: "example-password",
    },
  });
  await simulateGoogle(page, "code=accepted&state=fixture");
  await page.goto("/account");
  await page.getByRole("link", { name: "Connect Google", exact: true }).click();
  await expect(page.getByText("Google sign-in is connected.")).toBeVisible();
  await expect(page.getByText(handle, { exact: true })).toBeVisible();
  await expect(
    page.getByRole("link", { name: "Connect Google", exact: true }),
  ).toHaveCount(0);
});

test("a stale session is asked to reauthenticate before connecting Google", async ({
  page,
  context,
}) => {
  await context.addCookies(
    ["fixture_auth", "fixture_old_session"].map((name) => ({
      name,
      value: "1",
      url: "http://127.0.0.1:4311",
    })),
  );
  await page.goto("/account");
  await page.getByRole("link", { name: "Connect Google" }).click();
  await expect(
    page.getByText(/Sign out and sign back in before connecting Google/),
  ).toBeVisible();
  await expect(page.getByRole("button", { name: "Sign out" })).toBeEnabled();
});

test("a new renter verifies a resent email link before returning to their original contribution", async ({
  context,
  page,
}, info) => {
  const handle = "mail_" + info.project.name;
  await page.goto("/contribute?mode=property");
  await page.getByRole("link", { name: "Sign in to contribute" }).click();
  await page
    .getByRole("button", { name: "New here? Create an account" })
    .click();
  await page.getByLabel("Public alias").fill(handle);
  await page.getByLabel("Password", { exact: true }).fill("example-password");
  await page.getByLabel("Private email address").fill(handle + "@example.test");
  await page
    .getByRole("button", { name: "Create account", exact: true })
    .click();
  await expect(
    page.getByText(/Account created. Check your inbox/),
  ).toBeVisible();
  await page.goto("/contribute?mode=property");
  await expect(
    page.getByRole("heading", { name: "Verify your email to continue" }),
  ).toBeVisible();
  await expect(page.getByLabel("Rental street address")).toHaveCount(0);
  await page.getByRole("link", { name: "Manage email verification" }).click();
  await page.getByRole("button", { name: "Resend verification email" }).click();
  await expect(page.getByText(/Verification email requested/)).toBeVisible();
  const mail = await context.newPage();
  let confirmations = 0;
  mail.on("request", (request) => {
    if (
      request.method() === "POST" &&
      request.url().endsWith("/api/auth/email/verify")
    )
      confirmations++;
  });
  await mail.goto("/account/verify#token=initial-" + handle);
  const confirm = mail.getByRole("button", { name: "Confirm email address" });
  await expect(confirm).toBeVisible();
  expect(confirmations).toBe(0);
  await confirm.click();
  await expect(
    mail.getByText("This link is invalid or expired."),
  ).toBeVisible();
  await mail.goto("/account/verify#token=resent-" + handle);
  await mail.reload();
  await expect(confirm).toBeVisible();
  await expect(mail).toHaveURL(/\/account\/verify$/);
  await confirm.click();
  await expect(
    mail.getByRole("heading", { name: "Email verified" }),
  ).toBeVisible();
  await page.getByRole("button", { name: "I’ve verified my email" }).click();
  await expect(page).toHaveURL(/\/contribute\?mode=property$/);
  await page.getByLabel("Rental street address").fill("44 Sample Lane");
  await page.getByLabel("City", { exact: true }).fill("Test City");
  await page
    .getByRole("combobox", { name: "State", exact: true })
    .selectOption("NY");
  await page.getByLabel("ZIP code").fill("12345");
  await page.getByRole("button", { name: "Submit for review" }).click();
  await expect(
    page.getByRole("heading", { name: "Submission pending review" }),
  ).toBeVisible();
});

test("a signed-out renter can sign in from a verification link without putting the token in the sign-in URL", async ({
  page,
  context,
}, info) => {
  const handle = "verify_" + info.project.name;
  await context.request.post("/api/auth/register", {
    data: {
      handle,
      email: handle + "@example.test",
      password: "example-password",
    },
  });
  await context.clearCookies();
  await page.goto("/account/verify#token=initial-" + handle);
  await page.getByRole("link", { name: "Sign in to verify" }).click();
  expect(page.url()).not.toContain("initial-");
  await page.getByLabel("Public alias").fill(handle);
  await page.getByLabel("Password", { exact: true }).fill("example-password");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await page.getByRole("button", { name: "Confirm email address" }).click();
  await expect(
    page.getByRole("heading", { name: "Email verified" }),
  ).toBeVisible();
});
