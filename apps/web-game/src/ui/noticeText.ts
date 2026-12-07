/** Sentence for the non-fatal notice shown when part of the scenery failed to load, or null when all is well. */
export function worldNoticeText(problems: readonly string[]): string | null {
  if (problems.length === 0) return null;
  const list =
    problems.length === 1
      ? problems[0]
      : `${problems.slice(0, -1).join(', ')} and ${problems[problems.length - 1]}`;
  return `Could not load: ${list}. You can keep playing; reload the page to try again.`;
}
