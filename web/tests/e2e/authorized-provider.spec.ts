import { expect, test } from "@playwright/test";
import { selectPublisherRows } from "../../scripts/select-publisher-rows.mjs";

const pageURL = "https://publisher.example.test/rentals";
const endpoint = "https://publisher.example.test/feed";
const manifest = {
  page: pageURL, rights_url: "https://publisher.example.test/license",
  browser_collection_authorized: true,
  fields: { id: "external", property: "site" },
};

test("a licensed publisher response retains only the agreed rental fields", async ({page}) => {
  await page.context().route(pageURL, route => route.fulfill({
    contentType: "text/html", body: '<script>fetch("/feed")</script>',
  }));
  await page.context().route(endpoint, route => route.fulfill({
    json: {items:[{external:"reg-1",site:"rental-one",privateNote:"excluded"}]},
  }));
  expect(await selectPublisherRows(page,{...manifest, mode:"response", endpoint, items:"items"}))
    .toEqual([{id:"reg-1",property:"rental-one"}]);
});

test("a licensed rendered table supplies a record without adjacent page content", async ({page}) => {
  await page.context().route(pageURL, route => route.fulfill({
    contentType:"text/html", body:'<p>Other publisher material</p><table id="rentals"><tr><th>external</th><th>site</th></tr><tr><td>r-2</td><td>rental-two</td></tr></table>',
  }));
  expect(await selectPublisherRows(page,{...manifest, mode:"table", element_id:"rentals"}))
    .toEqual([{id:"r-2",property:"rental-two"}]);
});
