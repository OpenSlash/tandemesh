import { View } from 'react-native'
import { useI18n } from '../lib/i18n'
import { Button } from './ui/button'
import { Text } from './ui/text'
import { Screen } from './Screen'

/** Shown instead of the pairing pages when the saved pairing could not be read. */
export function SessionUnreadable({ onRetry, onSignOut }: { onRetry: () => void; onSignOut: () => void }) {
  const { t } = useI18n()
  return (
    <Screen>
      <View className="flex-1 justify-center p-6 gap-3.5">
        <Text className="text-fg text-[22px] font-semibold">{t('connect.unreadableTitle')}</Text>
        <Text className="text-muted text-base leading-[20px]">{t('connect.unreadableBody')}</Text>
        <Button variant="primary" onPress={onRetry}><Text>{t('common.retry')}</Text></Button>
        <Button onPress={onSignOut}><Text>{t('connect.repair')}</Text></Button>
      </View>
    </Screen>
  )
}
