import { useInfiniteQuery, type QueryKey } from '@tanstack/react-query'
import type { List } from './api'

/**
 * A newest-first list the plane pages with cursors. Pages load on demand
 * and refetch together, so a periodic refresh keeps every loaded page
 * current. Rows that move between pages while refreshing appear once.
 */
export function usePagedList<T extends { id: string }>(
  queryKey: QueryKey,
  fetchPage: (cursor?: string) => Promise<List<T>>,
  options?: { refetchInterval?: number },
) {
  const query = useInfiniteQuery({
    queryKey,
    queryFn: ({ pageParam }) => fetchPage(pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.nextCursor || undefined,
    refetchInterval: options?.refetchInterval,
  })
  const seen = new Set<string>()
  const items: T[] = []
  for (const page of query.data?.pages ?? []) {
    for (const item of page.items) {
      if (seen.has(item.id)) continue
      seen.add(item.id)
      items.push(item)
    }
  }
  return {
    items,
    isLoading: query.isLoading,
    isFetching: query.isFetching,
    error: query.error,
    hasMore: query.hasNextPage,
    loadingMore: query.isFetchingNextPage,
    loadMore: () => void query.fetchNextPage(),
    refetch: query.refetch,
  }
}
