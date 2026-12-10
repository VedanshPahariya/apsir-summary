// Typed call wrapper: times a binding call and normalises its error.
import { toAppError, type AppError } from "./apperror";

export type Outcome<T> = { ok: true; value: T; ms: number } | { ok: false; error: AppError; ms: number };

export async function call<T>(fn: () => Promise<T>): Promise<Outcome<T>> {
  const start = performance.now();
  try {
    const value = await fn();
    return { ok: true, value, ms: Math.round(performance.now() - start) };
  } catch (err) {
    return { ok: false, error: toAppError(err), ms: Math.round(performance.now() - start) };
  }
}
