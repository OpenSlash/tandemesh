import { type ReactNode } from 'react'
import { Pressable, Text, View } from 'react-native'
import { ChevronLeft } from 'lucide-react-native'
import { useI18n } from '../lib/i18n'
import { useTheme } from '../lib/theme'

/**
 * The top of a pushed page on HarmonyOS, which has no native stack: a back chevron and
 * a centred title, drawn to match the iOS and Android header (navigation/routes.ts).
 */
/** topInset: the status bar above, which the bar's colour fills as the native header's does. */
export function StackHeader({ title, onBack, topInset = 0, right }: { title: string; onBack: () => void; topInset?: number; right?: ReactNode }) {
  const { t } = useI18n()
  const { colors } = useTheme()
  return (
    <View className="justify-center border-b-hairline border-b-line bg-panel" style={{ height: BAR_HEIGHT + topInset, paddingTop: topInset }}>
      <Text className="px-14 text-fg text-[17px] font-semibold text-center" numberOfLines={1}>
        {title}
      </Text>
      <Pressable accessibilityRole="button" accessibilityLabel={t('common.back')} hitSlop={8} className="absolute left-2 top-0 bottom-0 justify-center" style={{ top: topInset }} onPress={onBack}>
        <View className="items-center justify-center rounded-[20px] w-10 h-10 bg-panel" style={ROUND_SHADOW}>
          <ChevronLeft size={24} color={colors.fg} strokeWidth={2} />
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
