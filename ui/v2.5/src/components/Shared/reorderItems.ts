/** `items` with `source` moved to where `target` is. */
export function reorderItems<T extends { id: string }>(
  items: T[],
  source: string,
  target: string
): T[] {
  const from = items.findIndex((item) => item.id === source);
  const to = items.findIndex((item) => item.id === target);
  if (from < 0 || to < 0 || from === to) return items;
  const next = [...items];
  const [moved] = next.splice(from, 1);
  next.splice(to, 0, moved);
  return next;
}
