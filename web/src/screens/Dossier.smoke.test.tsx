import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";

import { SalesProvider } from "../context";
import { response } from "../DossierParts";
import { salesCtx, salesState } from "../fixture";
import { CompanyDossier } from "./CompanyDossier";
import { PersonDossier } from "./PersonDossier";

function company(id: string, state = salesState()) {
  return renderToStaticMarkup(
    <SalesProvider value={salesCtx(state, { view: "company", id, query: {} })}>
      <CompanyDossier id={id} />
    </SalesProvider>,
  );
}

function person(id: string, state = salesState()) {
  return renderToStaticMarkup(
    <SalesProvider value={salesCtx(state, { view: "person", id, query: {} })}>
      <PersonDossier id={id} />
    </SalesProvider>,
  );
}

describe("the dossiers in v2", () => {
  it("show the two scores, the coverage and the pieces made for a company", () => {
    const html = company("c1");
    expect(html).toContain('data-fb="dossier.scores"');
    expect(html).toContain("Our relationship <strong");
    expect(html).toContain("1 of 4 people engaged");
    expect(html).toContain("Running VMs next to containers, for Acme");
    expect(html).toContain("Not shared with them yet");
    expect(html).toContain("a piece made for them would land now");
    expect(html).toContain(">Add a piece</button>");
  });

  it("merge the people's activity into the company's timeline", () => {
    const s = salesState();
    const html = company("c1", { ...s, touches: [...s.touches, { id: "t9", at: "2026-11-30", kind: "like", person_id: "p2", by: "tym83" }] });
    expect(html).toContain("Arno Diaz");
  });

  it("show a person's category and inferred seniority", () => {
    const html = person("p1");
    expect(html).toContain("C-suite (from title)");
    expect(html).toContain(">Dream 100<");
    const sci = person("s1p");
    expect(sci).toContain(">Science<");
    expect(sci).toContain("Director");
  });

  it("read the response to a piece from the content touches", () => {
    const piece = salesState().content[0];
    expect(response(piece, ["p1"], [])).toEqual({ shared: false, engaged: false });
    expect(response(piece, ["p1"], [{ id: "x", at: "2026-11-30", kind: "content_shared", person_id: "p1", content_id: "k1" }]).shared).toBe(true);
    expect(response(piece, ["p1"], [{ id: "x", at: "2026-11-30", kind: "content_engaged", person_id: "p9", content_id: "k1" }]).engaged).toBe(false);
  });
});
