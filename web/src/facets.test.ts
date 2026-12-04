import { describe, expect, it } from "vitest";

import { companyRegion, companySector, personRegion, personSector } from "./facets";

describe("facets", () => {
  it("takes the region from the import's tag, then from the country", () => {
    expect(companyRegion({ tags: ["region:ca"], country: "Germany" })).toBe("na");
    expect(companyRegion({ country: "DE" })).toBe("eu");
    expect(companyRegion({ country: "United Kingdom" })).toBe("eu");
    expect(companyRegion({ country: "United Arab Emirates" })).toBe("me");
    expect(companyRegion({ country: "Japan" })).toBe("other");
    expect(companyRegion({})).toBe("other");
  });

  it("takes the sector from the tags, then from the industry, and calls an untagged integrator IT", () => {
    expect(companySector({ tags: ["sub:gov"], segment: "dream100" })).toBe("gov");
    expect(companySector({ tags: ["ind:auto"], segment: "dream100" })).toBe("industry");
    expect(companySector({ industry: "banking", segment: "dream100" })).toBe("finance");
    expect(companySector({ industry: "oil & energy", segment: "dream100" })).toBe("energy");
    expect(companySector({ segment: "integrator" })).toBe("tech");
    expect(companySector({ segment: "dream100" })).toBe("other");
  });

  it("gives a person their own tags first, then their company's", () => {
    expect(personRegion({ tags: ["region:eu"] }, { country: "US" })).toBe("eu");
    expect(personRegion({}, { country: "US" })).toBe("na");
    expect(personSector({}, { tags: ["sub:telco"], segment: "dream100" })).toBe("telco");
  });
});
