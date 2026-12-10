// AppError decoding (Section 2.4). Every binding rejects with a Wails
// RuntimeError whose `cause` is the AppError JSON produced by Go's
// bindings.MarshalError. The UI only ever shows `message`.

export interface AppError {
  code: string;
  message: string;
  details?: Record<string, string[]>;
  retryable: boolean;
  needs_connection: boolean;
  extra?: Record<string, unknown>;
}

const INTERNAL: AppError = {
  code: "INTERNAL",
  message: "Something went wrong. Please try again.",
  retryable: false,
  needs_connection: false,
};

function isAppError(v: unknown): v is AppError {
  return typeof v === "object" && v !== null && typeof (v as AppError).code === "string" && typeof (v as AppError).message === "string";
}

/** toAppError turns any rejection into an AppError; never throws. */
export function toAppError(err: unknown): AppError {
  if (isAppError(err)) return err;
  if (typeof err === "object" && err !== null && "cause" in err) {
    let cause: unknown = (err as { cause: unknown }).cause;
    if (typeof cause === "string") {
      try {
        cause = JSON.parse(cause);
      } catch {
        /* not JSON: fall through */
      }
    }
    if (isAppError(cause)) {
      return { ...cause, retryable: !!cause.retryable, needs_connection: !!cause.needs_connection };
    }
  }
  return INTERNAL;
}

/** fieldErrors flattens details for a form: "entries.3.runs" -> messages. */
export function fieldErrors(e: AppError): Array<{ field: string; messages: string[] }> {
  return Object.entries(e.details ?? {})
    .map(([field, messages]) => ({ field, messages }))
    .sort((a, b) => a.field.localeCompare(b.field));
}
