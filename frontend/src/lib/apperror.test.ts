import { describe, expect, it } from "vitest";
import { fieldErrors, toAppError } from "./apperror";

describe("D10T3S1 AppError decoding", () => {
  it("reads the cause object of a Wails RuntimeError", () => {
    const err = Object.assign(new Error("LOCAL_VALIDATION: Some values are not valid."), {
      cause: { code: "LOCAL_VALIDATION", message: "Some values are not valid.", details: { name: ["Too short."] }, retryable: false, needs_connection: false },
    });
    const e = toAppError(err);
    expect(e.code).toBe("LOCAL_VALIDATION");
    expect(fieldErrors(e)).toEqual([{ field: "name", messages: ["Too short."] }]);
  });

  it("parses a JSON string cause", () => {
    const e = toAppError({ cause: JSON.stringify({ code: "DB_BUSY", message: "The app is busy.", retryable: true, needs_connection: false }) });
    expect(e.code).toBe("DB_BUSY");
    expect(e.retryable).toBe(true);
  });

  it("never exposes unknown error text", () => {
    const e = toAppError(new Error("sql: no rows in result set at store.go:42"));
    expect(e.code).toBe("INTERNAL");
    expect(e.message).not.toContain("sql");
  });

  it("passes an AppError through", () => {
    const ae = { code: "NEEDS_CONNECTION", message: "Needs a connection.", retryable: false, needs_connection: true };
    expect(toAppError(ae)).toBe(ae);
  });
});
