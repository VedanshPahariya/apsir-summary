// Event subscription helper (Section 10.3). Events are hints: after one
// arrives, re-read through a binding; never treat the payload as truth.
import { Events } from "@wailsio/runtime";

export type Unsubscribe = () => void;

export function on<T = unknown>(name: string, handler: (data: T) => void): Unsubscribe {
  return Events.On(name, (ev: { data: T }) => handler(ev.data));
}

export const EventNames = [
  "app:startup",
  "auth:state",
  "db:health",
  "sync:state",
  "sync:snapshot",
  "data:changed",
  "notice",
  "app:update_required",
] as const;
