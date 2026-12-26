/** The next task to review after this one, in the order Needs you lists them; then from the top. */
export function nextReview<T extends { reason: string; taskId?: string }>(items: readonly T[], taskId: string): T | undefined {
  const reviews = items.filter((item) => item.reason === 'review' && item.taskId)
  const at = reviews.findIndex((item) => item.taskId === taskId)
  return [...reviews.slice(at + 1), ...reviews.slice(0, Math.max(at, 0))].find((item) => item.taskId !== taskId)
}
