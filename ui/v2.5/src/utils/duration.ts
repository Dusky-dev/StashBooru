const units: [Intl.NumberFormatOptions["unit"], number, number][] = [
  // unit, length in seconds, round up to the next unit at this many seconds
  ["second", 1, 45],
  ["minute", 60, 45 * 60],
  ["hour", 3600, 22 * 3600],
  ["day", 86400, Infinity],
];

// Rough, localized length of time such as "5 minutes", for estimates where
// precision would be misleading. Replaces moment's duration().humanize().
export function humanizeDuration(ms: number, locale?: string) {
  const seconds = Math.max(0, ms / 1000);
  const [unit, length] = units.find(([, , limit]) => seconds < limit)!;
  const value = Math.max(1, Math.round(seconds / length));
  return new Intl.NumberFormat(locale, {
    style: "unit",
    unit,
    unitDisplay: "long",
  }).format(value);
}
