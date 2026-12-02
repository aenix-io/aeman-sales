import { renderToStaticMarkup } from "react-dom/server";
import { expect, it } from "vitest";
import { SalesProvider } from "../context";
import { salesCtx, salesState } from "../fixture";
import { AccessScreen } from "./Access";

it("shows the policy editor and review only to administrators", () => {
 const draw = (admin: boolean) => renderToStaticMarkup(
  <SalesProvider value={salesCtx({ ...salesState(), can_admin: admin }, { view: "access", query: {} })}><AccessScreen /></SalesProvider>,
 );
 expect(draw(true)).toContain("Save policy");
 expect(draw(true)).toContain("Who can do what");
 expect(draw(false)).toContain("Admin access required");
 expect(draw(false)).not.toContain("textarea");
});
