import { describe, expect, it } from "vitest";

import { conditionWords, eventLabel, sequenceStatusLabel, stepKind, stepWords } from "./sequence";

describe("sequence words", () => {
  it("reads the design's switch condition aloud", () => {
    expect(conditionWords({ any: [{ no_reply_after: "10d" }, { bounced: true }, { person_left: true }] })).toBe(
      "no reply 10d after our email or the address bounced or the person left",
    );
    expect(conditionWords({ stage_at_least: "connected" })).toBe("the person is connected or further");
    expect(conditionWords({ replied: true })).toBe("they replied");
    expect(conditionWords(undefined)).toBe("");
  });

  it("names step kinds as the server does", () => {
    expect(stepKind({ id: "a", wait: "5d" })).toBe("wait");
    expect(stepKind({ id: "a", switch: "next_role" })).toBe("switch");
    expect(stepKind({ id: "a", send: "linkedin_task" })).toBe("linkedin_task");
    expect(stepKind({ id: "a", send: "email", template: "intro" })).toBe("email");
    expect(stepWords({ id: "a", send: "email", template: "intro", auto: true })).toContain("without approval");
  });

  it("labels statuses and history", () => {
    expect(sequenceStatusLabel("active")).toBe("Running");
    expect(eventLabel("bounce")).toBe("Bounced");
    expect(eventLabel("custom")).toBe("custom");
  });
});
