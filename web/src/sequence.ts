// Words for the sequences: statuses, the kinds of a plan's items and of a
// sequence's history, and a playbook step read aloud for the editor's
// preview. Pure; the server decides every state these words name.

import type { Condition, SequenceStatus, Step } from "./types";

const STATUS: Record<SequenceStatus, string> = {
  active: "Running",
  paused: "Paused",
  stopped: "Stopped",
  done: "Finished",
};

export function sequenceStatusLabel(s: SequenceStatus | string): string {
  return STATUS[s as SequenceStatus] ?? s;
}

const EVENT: Record<string, string> = {
  start: "Started",
  manual: "Started by hand",
  draft: "Draft made",
  skip: "Step skipped",
  switch: "Switched person",
  restart: "Restarted on news",
  stopped: "Stopped",
  done: "Finished",
  pause: "Paused",
  resume: "Resumed",
  reply: "Replied",
  negative: "Declined",
  bounce: "Bounced",
  out_of_office: "Out of office",
  note: "Note",
};

/** eventLabel: a history entry's kind in words. */
export function eventLabel(kind: string): string {
  return EVENT[kind] ?? kind;
}

const PLAN: Record<string, string> = {
  email: "Email",
  task: "LinkedIn task",
  switch: "Switch",
  start: "Start",
  skip: "Skip",
  done: "Finish",
  restart: "Restart",
  note: "Note",
  stopped: "Stop",
};

export function planKindLabel(kind: string): string {
  return PLAN[kind] ?? kind;
}

/** conditionWords: a step's when/unless read aloud. */
export function conditionWords(c: Condition | undefined): string {
  if (!c) {
    return "";
  }
  const parts: string[] = [];
  if (c.stage_at_least) {
    parts.push(`the person is ${c.stage_at_least.replace("_", " ")} or further`);
  }
  if (c.replied !== undefined) {
    parts.push(c.replied ? "they replied" : "they have not replied");
  }
  if (c.no_reply_after) {
    parts.push(`no reply ${c.no_reply_after} after our email`);
  }
  if (c.bounced) {
    parts.push("the address bounced");
  }
  if (c.person_left) {
    parts.push("the person left");
  }
  for (const a of c.all ?? []) {
    parts.push(conditionWords(a));
  }
  if (c.any?.length) {
    parts.push(c.any.map(conditionWords).join(" or "));
  }
  return parts.join(" and ");
}

export type StepKind = "email" | "linkedin_task" | "wait" | "note" | "switch";

export function stepKind(s: Step): StepKind {
  if (s.wait) {
    return "wait";
  }
  if (s.switch) {
    return "switch";
  }
  if (s.send === "linkedin_task" || s.send === "note") {
    return s.send;
  }
  return "email";
}

/** stepWords: what a step does, for the playbook's preview. */
export function stepWords(s: Step): string {
  switch (stepKind(s)) {
    case "wait":
      return `Wait ${s.wait}`;
    case "switch":
      return "Switch to the next person by role, then seniority";
    case "note":
      return `Note: ${s.note ?? ""}`;
    case "linkedin_task":
      return `LinkedIn task: ${s.task || "write to them"}`;
    default:
      return `Email from the template “${s.template}”${s.auto ? ", sent without approval once the template is approved" : ""}`;
  }
}
