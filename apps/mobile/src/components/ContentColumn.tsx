import type { PropsWithChildren } from 'react'
import { StyleSheet, View } from 'react-native'
import { CONTENT_MAX_WIDTH, useLayout } from '../lib/layout'
import { SidesHandled, useSideInsets } from './Screen'
import { useRailClearance } from './AppTabBar'

/**
 * Keeps a page to a readable width on wide windows and clear of the notch when a
 * phone lies on its side. full: the page needs the width, such as a diff.
 * besideRail: a tab's page, which starts beside the floating tab rail.
 */
export function ContentColumn({ full, besideRail, children }: PropsWithChildren<{ full?: boolean; besideRail?: boolean }>) {
  const { rail } = useLayout()
  const { left, right } = useSideInsets()
  const railClearance = useRailClearance()
  const sides = { paddingLeft: besideRail && rail ? railClearance : left, paddingRight: right }
  return (
    <View className="flex-1" style={sides}>
      <View style={full ? styles.full : styles.column}>
        <SidesHandled.Provider value>{children}</SidesHandled.Provider>
      </View>
    </View>
  )
}

const styles = StyleSheet.create({
  full: { flex: 1 },
  column: { flex: 1, width: '100%', maxWidth: CONTENT_MAX_WIDTH, alignSelf: 'center' },
})
