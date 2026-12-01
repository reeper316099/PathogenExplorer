// Converts a rejected Wails binding call into the UI's AppError. Kept apart from wailsBackend.ts
// so it can be unit-tested without loading the Wails runtime.
import { fail, type Result } from "./backend";
import { APIErrorSchema } from "./schemas";

/** toError turns a rejected binding call into an AppError, reading Go's typed APIError from `cause`. */
export function toError<T>(e: unknown): Result<T> {
  if (typeof e === "object" && e !== null && "cause" in e) {
    let cause: unknown = e.cause;
    if (typeof cause === "string") {
      try {
        cause = JSON.parse(cause);
      } catch {
        // not JSON: fall through to the generic message below
      }
    }
    const parsed = APIErrorSchema.safeParse(cause);
    if (parsed.success) return fail(parsed.data.kind, parsed.data.message, parsed.data.retryAfterSec);
  }
  if (e instanceof Error && e.name === "CancelError") return fail("canceled", "Request canceled.");
  return fail("internal", e instanceof Error ? e.message : String(e));
}
