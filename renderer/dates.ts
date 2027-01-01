// renderer/dates.ts — local calendar-day keys (YYYY-MM-DD) of the daily history. Copy
// of budget.localDateKey/parseDateKey: the renderer TS project is isolated and cannot
// import budget.ts. Keys are LOCAL days, never `toISOString().slice(0, 10)` (UTC).

export function localDateKey(date: Date): string {
  const month = String(date.getMonth() + 1).padStart(2, '0');
  const day = String(date.getDate()).padStart(2, '0');
  return `${String(date.getFullYear())}-${month}-${day}`;
}

/** Local midnight of a YYYY-MM-DD key (`new Date(key)` would be UTC midnight). */
export function parseDateKey(key: string): Date {
  const [year = NaN, month = NaN, day = NaN] = key.split('-').map(Number);
  return new Date(year, month - 1, day);
}

/**
 * A `datetime-local` input's value ("YYYY-MM-DDTHH:mm", LOCAL time) as RFC 3339
 * with the local offset, the format the service's settings take (#548); "" (empty)
 * is null (no bound), and anything unparsable is null too. The round trip through
 * rfc3339ToLocalDateTime is exact, also across a DST change: both directions work
 * on the local calendar fields.
 */
export function localDateTimeToRfc3339(value: string): string | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})(?::(\d{2}))?$/.exec(value);
  if (!m) return null;
  const [, year, month, day, hour, minute, second = '00'] = m;
  const date = new Date(Number(year), Number(month) - 1, Number(day), Number(hour), Number(minute), Number(second));
  if (Number.isNaN(date.getTime())) return null;
  if (date.getMonth() !== Number(month) - 1 || date.getDate() !== Number(day)) return null; // e.g. Feb 30
  const offset = -date.getTimezoneOffset();
  const sign = offset >= 0 ? '+' : '-';
  const abs = Math.abs(offset);
  const pad = (n: number): string => String(n).padStart(2, '0');
  return `${year}-${month}-${day}T${hour}:${minute}:${second}${sign}${pad(Math.floor(abs / 60))}:${pad(abs % 60)}`;
}

/** An RFC 3339 timestamp as a `datetime-local` input's value ("YYYY-MM-DDTHH:mm", local); null/empty/unparsable is "". */
export function rfc3339ToLocalDateTime(value: string | null): string {
  if (value === null || value === '') return '';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return '';
  const pad = (n: number): string => String(n).padStart(2, '0');
  return `${String(date.getFullYear())}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
}
