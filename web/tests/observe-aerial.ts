import { expect, type Page } from "@playwright/test";

type Attempt = { status?: number; mime?: string; error?: string };

function isProviderFrame(raw: string) {
  const u = new URL(raw);
  return (
    u.origin === "https://imagery.nationalmap.gov" &&
    u.pathname ===
      "/arcgis/rest/services/USGSNAIPImagery/ImageServer/exportImage" &&
    u.searchParams.get("size") === "480,270" &&
    u.searchParams.get("f") === "image"
  );
}

// Attach before navigation. Record only public USGS status information; other
// requests on property pages may carry Google browser keys.
export function observeAerial(page: Page) {
  const attempts = new Map<object, Attempt>();
  page.on("request", (request) => {
    if (isProviderFrame(request.url())) attempts.set(request, {});
  });
  page.on("response", (response) => {
    const attempt = attempts.get(response.request());
    if (attempt) {
      attempt.status = response.status();
      attempt.mime = response.headers()["content-type"];
    }
  });
  page.on("requestfailed", (request) => {
    const attempt = attempts.get(request);
    if (attempt) attempt.error = request.failure()?.errorText;
  });

  return async function checkFrame() {
    const figure = page
      .locator("figure")
      .filter({
        has: page.getByRole("link", { name: "USDA NAIP", exact: true }),
      })
      .first();
    const frames = figure.locator("img");
    for (let n = 0; n < 2; n++) {
      await figure.scrollIntoViewIfNeeded();
      await expect(
        figure.getByRole("link", { name: "USDA NAIP", exact: true }),
      ).toBeVisible();
      await expect(
        figure.getByRole("link", {
          name: "USGS The National Map",
          exact: true,
        }),
      ).toBeVisible();
      // lazy image can be replaced by the published fallback while this waits.
      let state = "pending";
      await expect
        .poll(
          async () => {
            state = await figure.evaluate((el) => {
              const img = el.querySelector("img");
              if (!img)
                return el.textContent?.includes(
                  "Aerial photography is temporarily unavailable.",
                )
                  ? "unavailable"
                  : "pending";
              if (!img.complete || !img.naturalWidth) return "pending";
              return img.naturalWidth === 480 && img.naturalHeight === 270
                ? "ready"
                : "invalid dimensions";
            });
            return state;
          },
          { message: "USGS imagery failed to settle", timeout: 15_000 },
        )
        .not.toBe("pending");
      const last = [...attempts.values()].at(-1);
      if (state === "ready") {
        const src = await frames.evaluate(
          (img: HTMLImageElement) => img.currentSrc,
        );
        expect(
          isProviderFrame(src),
          "Rental image must use the exact USGS export service and size",
        ).toBe(true);
        return;
      }
      const transient =
        last &&
        ((last.status !== undefined &&
          (last.status === 408 || last.status === 429 || last.status >= 500)) ||
          /^net::ERR_(CONNECTION_(RESET|CLOSED|REFUSED|TIMED_OUT)|TIMED_OUT|NETWORK_CHANGED|HTTP2_PROTOCOL_ERROR|QUIC_PROTOCOL_ERROR)$/.test(
            last.error || "",
          ));
      if (state !== "unavailable" || !transient || n === 1) {
        throw Error(
          "USGS aerial image " +
            state +
            ". Observed provider attempts: " +
            JSON.stringify([...attempts.values()]),
        );
      }
      // Confirm the renter-facing fallback and its credits before one fresh navigation.
      // A bad URL, policy denial, invalid image, or persistent outage still fails this test.
      await expect(
        figure.getByText("Aerial photography is temporarily unavailable."),
      ).toBeVisible();
      await page.reload({ waitUntil: "domcontentloaded" });
    }
  };
}
