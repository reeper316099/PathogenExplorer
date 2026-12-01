// Per-panel loading state as a discriminated union: TypeScript forces every view to handle every
// case (a switch over `state.status` that misses one does not compile with noFallthroughCasesInSwitch
// plus the exhaustive `never` check in `assertNever`).
import type { AppError } from "../api/backend";

/** PanelState is the life cycle of one panel's data. */
export type PanelState<T> =
  | { status: "idle" }
  | { status: "loading" }
  | { status: "ready"; data: T; fetchedAt: string; fromCache: boolean }
  | { status: "empty"; reason: string }
  | { status: "error"; error: AppError };

/** assertNever makes a switch exhaustive at compile time. */
export function assertNever(x: never): never {
  throw new Error(`unhandled case: ${JSON.stringify(x)}`);
}
