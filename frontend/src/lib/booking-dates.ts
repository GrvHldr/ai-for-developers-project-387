export interface BookingWindow {
  start: Date;
  end: Date;
}

const BOOKING_WINDOW_DAYS = 14;

export function startOfToday(now = new Date()): Date {
  return new Date(now.getFullYear(), now.getMonth(), now.getDate());
}

export function addDays(date: Date, days: number): Date {
  const copy = new Date(date);
  copy.setDate(copy.getDate() + days);
  return copy;
}

/** The 14-day booking window: today .. today + 13 in the browser calendar. */
export function bookingWindow(now = new Date()): BookingWindow {
  const start = startOfToday(now);
  return { start, end: addDays(start, BOOKING_WINDOW_DAYS - 1) };
}

export function isWithinWindow(date: Date, window: BookingWindow): boolean {
  return date.getTime() >= window.start.getTime() && date.getTime() <= window.end.getTime();
}

/** Local calendar date in URL form, YYYY-MM-DD. */
export function toUrlDate(date: Date): string {
  const pad = (value: number) => String(value).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
}

/** Strictly parses a local calendar date from URL form, rejecting rollover. */
export function fromUrlDate(value: string | null): Date | undefined {
  if (!value) {
    return undefined;
  }
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value);
  if (!match) {
    return undefined;
  }
  const year = Number(match[1]);
  const month = Number(match[2]);
  const day = Number(match[3]);
  const date = new Date(year, month - 1, day);
  if (date.getFullYear() !== year || date.getMonth() !== month - 1 || date.getDate() !== day) {
    return undefined;
  }
  return date;
}

/** Extracts the canonical startsAt part from a derived slot id, if present. */
export function slotStartsAtFromId(slotId: string): string | undefined {
  const slash = slotId.indexOf("/");
  if (slash === -1) {
    return undefined;
  }
  const raw = slotId.slice(slash + 1);
  return Number.isNaN(new Date(raw).getTime()) ? undefined : raw;
}

export function formatDay(date: Date): string {
  return date.toLocaleDateString("ru-RU", {
    weekday: "long",
    day: "numeric",
    month: "long",
  });
}

export function formatShortDay(date: Date): string {
  return date.toLocaleDateString("ru-RU", {
    weekday: "short",
    day: "numeric",
    month: "short",
  });
}

export function formatSlotTime(startsAt: string): string {
  return new Date(startsAt).toLocaleTimeString("ru-RU", {
    hour: "2-digit",
    minute: "2-digit",
  });
}

export function formatSlotEnd(startsAt: string, durationMinutes: number): string {
  const end = new Date(new Date(startsAt).getTime() + durationMinutes * 60_000);
  return end.toLocaleTimeString("ru-RU", { hour: "2-digit", minute: "2-digit" });
}

/** Compact time interval of an appointment, e.g. "17:00–17:30". */
export function formatSlotInterval(startsAt: string, durationMinutes: number): string {
  return `${formatSlotTime(startsAt)}–${formatSlotEnd(startsAt, durationMinutes)}`;
}

/** Total duration of several appointments, e.g. "1 ч 05 мин". */
export function formatTotalDuration(totalMinutes: number): string {
  const hours = Math.floor(totalMinutes / 60);
  const minutes = totalMinutes % 60;
  return `${hours} ч ${String(minutes).padStart(2, "0")} мин`;
}

/** Guest browser timezone label shown on the day screen. */
export function timezoneLabel(now = new Date()): string {
  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
  const short = new Intl.DateTimeFormat("ru-RU", { timeZoneName: "shortOffset" })
    .formatToParts(now)
    .find((part) => part.type === "timeZoneName")?.value;
  return `${zone} · ${short}`;
}
