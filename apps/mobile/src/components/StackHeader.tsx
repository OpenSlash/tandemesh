import { type ReactNode } from 'react'
import { Pressable, Text, View } from 'react-native'
import { ChevronLeft } from 'lucide-react-native'
import { Icon } from './ui/icon'
import { PageTitle } from './PageHeaderActions'
import { useI18n } from '../lib/i18n'
import type { PageHeaderView } from '../lib/PageHeader'

/**
 * The top of a pushed page on HarmonyOS, which has no native stack: a back chevron and
 * a centred title, drawn to match the iOS and Android header (navigation/routes.ts).
 */
/** topInset: the status bar above, which the bar's colour fills as the native header's does. */
export function StackHeader({ title, status, onBack, topInset = 0, right }: { title: string; status?: PageHeaderView['status']; onBack: () => void; topInset?: number; right?: ReactNode }) {
  const { t } = useI18n()
  return (
    <View className="justify-center border-b-hairline border-b-line bg-panel" style={{ height: BAR_HEIGHT + topInset, paddingTop: topInset }}>
      {status ? (
        // Clear of the two controls a terminal has on the right.
        <View className="px-[104px]"><PageTitle title={title} status={status} /></View>
      ) : (
        <Text className="px-14 text-fg text-[17px] font-semibold text-center" numberOfLines={1}>
          {title}
        </Text>
      )}
      <Pressable accessibilityRole="button" accessibilityLabel={t('common.back')} hitSlop={8} className="absolute left-2 top-0 bottom-0 justify-center" style={{ top: topInset }} onPress={onBack}>
        <View className="items-center justify-center rounded-[20px] w-10 h-10 bg-panel" style={ROUND_SHADOW}>
          <Icon as={ChevronLeft} size={24} strokeWidth={2} className="text-fg" />
        </View>
      </Pressable>
      {right ? <View className="absolute right-2 top-0 bottom-0 justify-center" style={{ top: topInset }}>{right}</View> : null}
    </View>
  )
}

// Room for the round back button with space above and below it, as the iOS 26 header leaves.
const BAR_HEIGHT = 56

// Like the back button of the iOS 26 header.
const ROUND_SHADOW = { shadowColor: '#000', shadowOpacity: 0.12, shadowRadius: 8, shadowOffset: { width: 0, height: 2 }, elevation: 3 }
