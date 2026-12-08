import { expect, test } from "@playwright/test";

test("the reviewed building connects the landlord’s published amenity ratings with sourced building facts", async ({page}) => {
  await page.goto("/landlords/7");
  const review = page.locator("#reviews article").first();
  await expect(review).toContainText("Laundry facilities · 3/5");
  await expect(review).toContainText("Internet service · 4/5");
  await review.getByRole("link",{name:"12 Test Lane, Test City, NY"}).click();
  await expect(page).toHaveURL(/\/properties\/41$/);
  const facts = page.locator("#amenities");
  await expect(facts).toContainText("elevator apartment building");
  await expect(facts.locator("li").filter({hasText:"elevator apartment building"})).toContainText("Publisher updated");
  await expect(facts.locator("li").filter({hasText:"Limited on-site parking"})).toContainText("Source checked");
  await expect(facts.getByRole("link",{name:"Fixture building register"})).toHaveAttribute("href","https://example.test/building/41");
  await expect(page.locator(".propertyScoreGrid")).toContainText("Laundry facilities");
  await expect(facts).not.toContainText("Laundry facilities");
});

test("renters can rate the selected building’s amenities independently and leave others unanswered", async ({page}) => {
  await page.context().addCookies([{name:"fixture_auth",value:"1",url:"http://127.0.0.1:4311"}]);
  await page.goto("/landlords/7/review?property=41");
  await page.getByText("Property ratings (optional)").click();
  await page.getByLabel("Laundry facilities").selectOption("3");
  await page.getByLabel("Internet service").selectOption("5");
  await expect(page.getByRole("combobox",{name:"Parking",exact:true})).toHaveValue("");
  await expect(page.getByRole("combobox",{name:"Elevators",exact:true})).toHaveValue("");
  await expect(page.getByText(/rental address and any amenity scores/)).toBeVisible();
});
