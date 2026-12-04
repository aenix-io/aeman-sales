// The Help page (/help), in Russian: one section per screen and per idea,
// in the order the page shows them. A section with neither a title nor a
// body is left out; paragraphs of a body are separated by a blank line
// ("\n\n"). The short texts behind the "?" marks are help.ru.ts.

export interface HelpSection {
  /** id: the section's anchor (/help#id); stable. */
  id: string;
  title: string;
  body: string;
}

export const HELP_PAGE: HelpSection[] = [
  { id: "workflow", title: "", body: "" },
  { id: "actions", title: "", body: "" },
  { id: "today", title: "", body: "" },
  { id: "map", title: "", body: "" },
  { id: "progress", title: "", body: "" },
  { id: "companies", title: "", body: "" },
  { id: "people", title: "", body: "" },
  { id: "alumni", title: "", body: "" },
  { id: "signals", title: "", body: "" },
  { id: "events", title: "", body: "" },
  { id: "pipeline", title: "", body: "" },
  { id: "sequences", title: "", body: "" },
  { id: "feedback", title: "", body: "" },
  { id: "company", title: "", body: "" },
  { id: "person", title: "", body: "" },
  { id: "panel", title: "", body: "" },
  { id: "mailboxes", title: "", body: "" },
  { id: "import", title: "", body: "" },
  { id: "settings", title: "", body: "" },
  { id: "access", title: "", body: "" },
  { id: "scores", title: "", body: "" },
  { id: "urgency", title: "", body: "" },
  { id: "sources", title: "", body: "" },
];
