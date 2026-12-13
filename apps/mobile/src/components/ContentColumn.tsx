import type { PropsWithChildren } from 'react'
import { StyleSheet, View } from 'react-native'
import { CONTENT_MAX_WIDTH } from '../lib/layout'

/** Keeps a page to a readable width on wide windows; pass full for pages that need the width, such as a diff. */
export function ContentColumn({ full, children }: PropsWithChildren<{ full?: boolean }>) {
  return <View style={full ? styles.full : styles.column}>{children}</View>
}

const styles = StyleSheet.create({
  full: { flex: 1 },
  column: { flex: 1, width: '100%', maxWidth: CONTENT_MAX_WIDTH, alignSelf: 'center' },
})
