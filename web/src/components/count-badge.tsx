/** How much is new; or, when that is not worth a number, a dot. */
export function CountBadge({ count = 0, dot }: { count?: number; dot?: boolean }) {
  if (count > 0) {
    return <span className="rounded-full bg-accent px-1.5 text-xs font-medium leading-4 text-bg">{count > 99 ? '99+' : count}</span>
  }
  return dot ? <span className="mx-1.5 h-1.5 w-1.5 rounded-full bg-accent" /> : null
}
