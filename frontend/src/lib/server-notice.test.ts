import { expect, it } from "vitest";
import { outsideLink } from "./server-notice";

it("opens only web, mail and phone links outside the app", () => {
  expect(outsideLink("https://apsir.cricweb.in/pay")).toBe("https://apsir.cricweb.in/pay");
  expect(outsideLink("http://apsir.cricweb.in/pay")).toBe("http://apsir.cricweb.in/pay");
  expect(outsideLink("mailto:a@b.in")).toBe("mailto:a@b.in");
  expect(outsideLink("tel:+911234567890")).toBe("tel:+911234567890");
  for (const bad of ["javascript:alert(1)", "file:///C:/x.exe", "/pay", "#", "", null]) expect(outsideLink(bad)).toBeNull();
});
