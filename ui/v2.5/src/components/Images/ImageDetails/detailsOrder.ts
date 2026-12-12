/**
 * The user's order merged with the default one. A part the user never
 * placed (say, one added in a later version) goes right after the part it
 * follows by default.
 */
export function arrangeDetails(
  stored: readonly string[] | undefined,
  defaults: readonly string[]
): string[] {
  const result = (stored ?? []).filter(
    (id, index, all) => all.indexOf(id) === index
  );
  defaults.forEach((id, index) => {
    if (result.includes(id)) return;
    for (let earlier = index - 1; earlier >= 0; earlier--) {
      const at = result.indexOf(defaults[earlier]);
      if (at >= 0) {
        result.splice(at + 1, 0, id);
        return;
      }
    }
    result.unshift(id);
  });
  return result;
}
