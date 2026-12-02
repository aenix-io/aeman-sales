import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";

import { SalesProvider } from "../context";
import { fbLabel, screenName, withFb } from "../feedback";
import { salesCtx, salesState } from "../fixture";
import type { Route } from "../routes";
import { FeedbackScreen } from "./Feedback";

function draw(query: Route["query"] = {}, state = salesState()) {
  return renderToStaticMarkup(
    <SalesProvider value={salesCtx(state, { view: "feedback", query })}>
      <FeedbackScreen />
    </SalesProvider>,
  );
}

describe("the Feedback screen", () => {
  it("shows the open comments by default, grouped by screen", () => {
    const html = draw();
    expect(html).toContain("What does 50 mean?");
    expect(html).toContain('aria-label="Map"');
    expect(html).toContain("map.axis.x");
    expect(html).not.toContain("Too long");
  });

  it("shows every comment with its replies on request", () => {
    const html = draw({ status: "all" });
    expect(html).toContain("Too long");
    expect(html).toContain('aria-label="Actions"');
    expect(html).toContain("Capped at ten");
    expect(html).toContain(">Reopen</button>");
  });

  it("offers a writer the answers and hides them from a reader", () => {
    expect(draw()).toContain(">Done</button>");
    expect(draw()).toContain(">Reply</button>");
    const ro = draw({}, { ...salesState(), can_write: false });
    expect(ro).not.toContain(">Done</button>");
    expect(ro).not.toContain(">Reply</button>");
    expect(ro).toContain("Show on screen");
  });

  it("says so when nothing is open", () => {
    const s = salesState();
    expect(draw({}, { ...s, feedback: s.feedback.filter((f) => f.status !== "open") })).toContain("No open comments.");
  });
});

describe("the feedback helpers", () => {
  it("label an element by its aria-label, else its text, trimmed", () => {
    expect(fbLabel("Close", "×")).toBe("Close");
    expect(fbLabel(null, "  Our   relationship →\n")).toBe("Our relationship →");
    expect(fbLabel("", "x".repeat(100))).toHaveLength(80);
  });

  it("name a screen in words", () => {
    expect(screenName("/x/sales/")).toBe("Actions");
    expect(screenName("/x/sales/map?cat=science")).toBe("Map");
    expect(screenName("/x/sales/companies/01J")).toBe("Company dossier");
    expect(screenName("/x/sales/people/01J")).toBe("Person dossier");
    expect(screenName("/x/sales/companies")).toBe("Companies");
  });

  it("add the element to the route", () => {
    expect(withFb("/x/sales/map?cat=science", "map.axis.x")).toBe("/x/sales/map?cat=science&fb=map.axis.x");
    expect(withFb("/x/sales/", "a")).toBe("/x/sales/?fb=a");
  });
});
