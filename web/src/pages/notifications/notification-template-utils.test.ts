import { describe, expect, it } from "vitest";
import {
  extractTemplateVariables,
  renderTemplatePreview,
  syncTemplateVariables,
  templateContentIssue,
} from "./notification-template-utils";

describe("notification template utilities", () => {
  it("extracts unique variables in appearance order", () => {
    expect(extractTemplateVariables("Hi {{name}}, {{ orderId }} is ready. Bye {{name}}")).toEqual([
      "name",
      "orderId",
    ]);
  });

  it("adds missing variables without duplicating declared ones", () => {
    const variables = syncTemplateVariables("Hi {{name}}", "Order {{orderId}}", [
      { name: "name", type: "string", required: true, example: "Ada" },
    ]);
    expect(variables.map((variable) => variable.name)).toEqual(["name", "orderId"]);
    expect(variables[1]).toEqual({
      name: "orderId",
      type: "string",
      required: true,
      example: "",
    });
  });

  it("renders example values and keeps unknown placeholders visible", () => {
    expect(
      renderTemplatePreview("Hi {{name}}, {{missing}}", [
        { name: "name", type: "string", required: true, example: "Ada" },
      ]),
    ).toBe("Hi Ada, {{missing}}");
  });

  it("mirrors the backend content rules for subject, body and link", () => {
    expect(
      templateContentIssue("email", { subjectTemplate: "", bodyTemplate: "x", linkPattern: "" }),
    ).toBe("subject");
    expect(
      templateContentIssue("sms", { subjectTemplate: "", bodyTemplate: "x", linkPattern: "" }),
    ).toBeNull();
    expect(
      templateContentIssue("inapp", { subjectTemplate: "", bodyTemplate: "x", linkPattern: "" }),
    ).toBeNull();
    expect(
      templateContentIssue("email", {
        subjectTemplate: "s",
        bodyTemplate: "",
        linkPattern: "",
      }),
    ).toBe("body");
    expect(
      templateContentIssue("email", {
        subjectTemplate: "s",
        bodyTemplate: "b",
        linkPattern: "https://evil.example",
      }),
    ).toBe("link");
    expect(
      templateContentIssue("email", {
        subjectTemplate: "s",
        bodyTemplate: "b",
        linkPattern: "//evil.example",
      }),
    ).toBe("link");
    expect(
      templateContentIssue("email", {
        subjectTemplate: "s",
        bodyTemplate: "b",
        linkPattern: "/tickets/{{ticketId}}",
      }),
    ).toBeNull();
  });
});
