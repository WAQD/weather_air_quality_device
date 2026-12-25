/**
 * Time helpers for weather timestamps.
 *
 * The backend fetches Open-Meteo with `timezone=auto`, which returns naive
 * local wall-clock times at the *weather location* (e.g. "2026-12-25T15:56").
 * However, Go's `time.Parse` without a zone assigns UTC, so the JSON payload
 * carries a misleading "Z" suffix ("2026-12-25T15:56:00Z") even though the
 * wall-clock fields are location-local.
 *
 * Therefore ALL weather payload timestamps (date_time, sunrise, sunset) must
 * be treated as naive location-local wall clock: any trailing zone designator
 * is stripped and the wall-clock fields are preserved verbatim. Formatting
 * them with `toLocaleTimeString(...)` / `getHours()` then shows the original
 * location-local time regardless of the client's timezone.
 *
 * NOTE: `fetch_time` is a genuine UTC instant (time.Now().UTC()) and must NOT
 * go through here — format it with plain `new Date(...)`.
 */

const ISO_DATE_START_RE = /^\d{4}-\d{2}-\d{2}/
const TZ_SUFFIX_RE = /(Z$|[+-]\d{2}:?\d{2}$)/

/**
 * Parse a weather timestamp into a Date that preserves its wall-clock fields.
 *
 * - ISO date/date-time strings ("2026-12-25", "2026-12-25T08:30", optionally
 *   with a trailing Z/offset) are interpreted as location-local wall clock;
 *   any zone designator is ignored/stripped.
 * - Time-only strings ("HH:MM[:SS]") are placed on today's date.
 */
export function parseWeatherTime(timeStr: string): Date {
  const value = (timeStr ?? '').trim()

  if (ISO_DATE_START_RE.test(value)) {
    // Build the Date from its parts so the wall clock is preserved exactly;
    // new Date('YYYY-MM-DDTHH:mm[:ss][Z]') would apply the client timezone.
    const [datePart, rest] = value.split('T')
    const [year, month, day] = datePart.split('-').map(Number)
    const timePart = (rest ?? '').replace(TZ_SUFFIX_RE, '') || '00:00:00'
    const [hour, minute, second] = timePart.split(':').map(Number)
    return new Date(year, month - 1, day, hour || 0, minute || 0, second || 0)
  }

  // Fallback: bare time-of-day string.
  const parts = value.split(':').map(Number)
  const date = new Date()
  date.setHours(parts[0] || 0, parts[1] || 0, parts[2] || 0, 0)
  return date
}

/** Format a timestamp as a locale-aware HH:MM time, preserving wall clock. */
export function formatWeatherTime(timeStr: string, locale?: string): string {
  return parseWeatherTime(timeStr).toLocaleTimeString(locale, {
    hour: '2-digit',
    minute: '2-digit',
    hour12: false
  })
}
