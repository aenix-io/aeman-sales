import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";

import { SalesProvider } from "../context";
import { salesCtx, salesState } from "../fixture";
import type { Route } from "../routes";
import { ActionsScreen, filterActions } from "./Actions";

function draw(query: Route["query"] = {}, state = salesState()) {
  return renderToStaticMarkup(
    <SalesProvider value={salesCtx(state, { view: "actions", query })}>
      <ActionsScreen />
    </SalesProvider>,
  );
}

// Actions is the landing tab: the server's groups in its order, each counted,
// each row saying why and what its button records; one category at a time.
describe("the Actions screen", () => {
  it("lists the groups in the server's order with their counts", () => {
    const html = draw({ cat: "all" });
    const order = ["Hand over", "Write", "Connect", "Invite as a guest", "Share the piece made for them", "Ping", "Like or comment", "Start warming", "React to news", "Update data"];
    let at = -1;
    for (const t of order) {
      const i = html.indexOf(`>${t} <span class="sales-count">`);
      expect(i, t).toBeGreaterThan(at);
      at = i;
    }
    expect(html).toContain('data-fb="actions.group.engage"');
    expect(html).toContain("nothing to do");
  });

  it("shows the reasons and what each button records", () => {
    const html = draw({ cat: "all" });
    expect(html).toContain("Talk at KubeCon: “Running VMs on Kubernetes”");
    expect(html).toContain("Log: Offer sent");
    expect(html).toContain("Log: Request sent");
    expect(html).toContain("Hand over…");
    expect(html).toContain(">People checked</button>");
    expect(html).toContain("Their activity on LinkedIn");
  });

  it("starts warming the batch's cold people: title and company, their activity, a comment to log", () => {
    const html = draw({ cat: "all" });
    const row = html.slice(html.indexOf('data-fb="actions.group.start"'), html.indexOf('data-fb="actions.group.news"'));
    expect(row).toContain(">Start warming <span class=\"sales-count\">1</span>");
    expect(row).toContain('data-help="actions.group.start"');
    expect(row).toContain("Greta Holm");
    expect(row).toContain("Head of Platform · Gamma Hosting");
    expect(row).toContain('href="https://www.linkedin.com/in/gretaholm/recent-activity/all/"');
    expect(row).toContain("Their activity on LinkedIn");
    expect(row).toContain("Log: Commented");
  });

  it("shows one category at a time, Dream 100 first", () => {
    const html = draw();
    expect(html).toContain("Anna Berg");
    expect(html).not.toContain("Ravi Menon");
    const community = draw({ cat: "community" });
    expect(community).toContain("Ravi Menon");
    expect(community).not.toContain("Anna Berg");
    expect(community).not.toContain("Bob Ito");
  });

  it("keeps today's batch as a section, folded until opened", () => {
    const html = draw({ cat: "all" });
    expect(html).toContain("Today&#x27;s batch");
    expect(html).not.toContain('aria-label="Gamma Hosting"');
    expect(draw({ cat: "all", batch: "open" })).toContain('aria-label="Gamma Hosting"');
  });

  it("shows six rows of a long group and the rest on request", () => {
    const s = salesState();
    const write = s.actions.find((g) => g.kind === "write")!;
    const many = { ...write, items: Array.from({ length: 9 }, (_, i) => ({ ...write.items[0], person_id: i === 0 ? "p3" : `x${i}` })) };
    const html = draw({ cat: "all" }, { ...s, actions: s.actions.map((g) => (g.kind === "write" ? many : g)) });
    expect(html).toContain("Show all 9");
  });

  it("gives a reader no buttons that write", () => {
    const html = draw({ cat: "all" }, { ...salesState(), can_write: false });
    expect(html).not.toContain("Log: ");
    expect(html).not.toContain("Hand over…");
    expect(html).toContain("Anna Berg");
  });

  it("filters by owner", () => {
    const s = salesState();
    const groups = filterActions(s.actions.map((g) => ({ ...g, items: g.items.map((i, n) => ({ ...i, owner: n === 0 ? "kvaps" : "tym83" })) })), "all", "kvaps");
    expect(groups.flatMap((g) => g.items).every((i) => i.owner === "kvaps")).toBe(true);
  });
});
