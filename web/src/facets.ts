// Facets the map filters by: a region and a sector for every company or
// person. Pure, and read only from what the data already carries: the
// import's `region:*`, `sub:*` and `ind:*` tags first, then the company's
// country and Apollo industry. A person without tags of their own takes
// their company's.

import type { Company, Person } from "./types";

export const REGIONS = ["na", "eu", "me", "other"] as const;
export type Region = (typeof REGIONS)[number];

export const REGION_LABEL: Record<Region, string> = {
  na: "US & Canada",
  eu: "Europe",
  me: "UAE & Middle East",
  other: "Elsewhere",
};

export const SECTORS = ["gov", "industry", "energy", "telco", "finance", "research", "tech", "other"] as const;
export type Sector = (typeof SECTORS)[number];

export const SECTOR_LABEL: Record<Sector, string> = {
  gov: "Government",
  industry: "Industry",
  energy: "Energy",
  telco: "Telecom",
  finance: "Banks & finance",
  research: "Research",
  tech: "IT & cloud",
  other: "Other",
};

const EUROPE = new Set(
  [
    "germany de france fr united kingdom uk gb netherlands nl italy it switzerland ch sweden se finland fi spain es austria at",
    "belgium be poland pl norway no denmark dk ireland ie estonia ee hungary hu luxembourg lu portugal pt czechia cz",
    "czech republic greece gr romania ro slovakia sk slovenia si croatia hr latvia lv lithuania lt iceland is bulgaria bg",
  ]
    .join(" ")
    .split(" "),
);

function norm(s: string | undefined): string {
  return (s ?? "").trim().toLowerCase();
}

function regionOfCountry(country: string | undefined): Region | undefined {
  const c = norm(country);
  if (!c) {
    return undefined;
  }
  if (["united states", "us", "usa", "canada", "ca"].includes(c)) {
    return "na";
  }
  if (["united arab emirates", "uae", "ae", "saudi arabia", "sa", "qatar", "qa", "bahrain", "kuwait", "oman", "israel"].includes(c)) {
    return "me";
  }
  // Two-word names first, then the single words of the list.
  if (EUROPE.has(c) || ["united kingdom", "czech republic"].includes(c)) {
    return "eu";
  }
  return "other";
}

function regionOfTags(tags: readonly string[] | undefined): Region | undefined {
  for (const t of tags ?? []) {
    switch (t) {
      case "region:us":
      case "region:ca":
        return "na";
      case "region:eu":
        return "eu";
      case "region:uae":
      case "region:me":
        return "me";
      case "region:other":
        return "other";
    }
  }
  return undefined;
}

const SECTOR_TAGS: [Sector, string[]][] = [
  ["gov", ["sub:gov", "sub:public", "ind:gov"]],
  ["finance", ["sub:bank", "sub:finance", "sub:insurance", "ind:bank", "ind:finance"]],
  ["telco", ["sub:telco", "ind:telco"]],
  ["energy", ["sub:energy", "ind:energy", "sub:utilities"]],
  ["research", ["sub:research", "ind:research"]],
  [
    "industry",
    [
      "sub:industrial", "sub:auto", "sub:aerospace", "sub:logistics", "sub:transport", "sub:airline", "sub:healthcare",
      "ind:manufacturing", "ind:auto", "ind:pharma", "ind:rail", "ind:chem", "ind:logistics", "ind:aerospace",
    ],
  ],
  ["tech", ["sub:tech", "sub:software", "sub:sovereign-cloud", "sub:ai-infra", "sub:datacenter", "sub:ecommerce", "kcsp", "ex-vcsp"]],
];

const SECTOR_WORDS: [Sector, string[]][] = [
  ["gov", ["government", "public policy", "military", "defense", "law enforcement", "judiciary"]],
  ["finance", ["bank", "financ", "insurance", "capital markets", "investment"]],
  ["telco", ["telecom", "wireless"]],
  ["energy", ["energy", "utilities", "oil", "renewables", "mining"]],
  ["research", ["research", "education"]],
  [
    "industry",
    [
      "automotive", "machinery", "manufactur", "chemical", "pharma", "aviation", "aerospace", "railroad", "transportation",
      "logistics", "freight", "maritime", "construction", "building materials", "consumer goods", "electrical", "hospital",
      "medical", "retail",
    ],
  ],
  ["tech", ["information technology", "computer", "software", "internet", "online media"]],
];

function sectorOfTags(tags: readonly string[] | undefined): Sector | undefined {
  const set = new Set(tags ?? []);
  for (const [s, list] of SECTOR_TAGS) {
    if (list.some((t) => set.has(t))) {
      return s;
    }
  }
  return undefined;
}

function sectorOfIndustry(industry: string | undefined): Sector | undefined {
  const i = norm(industry);
  if (!i) {
    return undefined;
  }
  for (const [s, words] of SECTOR_WORDS) {
    if (words.some((w) => i.includes(w))) {
      return s;
    }
  }
  return undefined;
}

export function companyRegion(c: Pick<Company, "tags" | "country">): Region {
  return regionOfTags(c.tags) ?? regionOfCountry(c.country) ?? "other";
}

export function companySector(c: Pick<Company, "tags" | "industry" | "segment">): Sector {
  return sectorOfTags(c.tags) ?? sectorOfIndustry(c.industry) ?? (c.segment === "integrator" ? "tech" : "other");
}

export function personRegion(p: Pick<Person, "tags">, company?: Pick<Company, "tags" | "country">): Region {
  return regionOfTags(p.tags) ?? (company ? companyRegion(company) : "other");
}

export function personSector(p: Pick<Person, "tags">, company?: Pick<Company, "tags" | "industry" | "segment">): Sector {
  return sectorOfTags(p.tags) ?? (company ? companySector(company) : "other");
}
