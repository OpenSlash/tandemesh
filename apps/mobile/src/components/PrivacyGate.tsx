import { useEffect, useState, type PropsWithChildren } from 'react'
import { BackHandler, Platform, ScrollView, View } from 'react-native'
import { useI18n } from '../lib/i18n'
import { loadPreference, savePreference } from '../lib/preferences'
import { openPrivacyPolicy } from '../lib/privacy'
import { Button } from './ui/button'
import { Text } from './ui/text'

const PREFERENCE = 'privacyAccepted'

/**
 * Shows what the app does with data before anything else of it starts, once. AppGallery
 * refuses apps that do not ask at the first launch. iOS does not ask for this, and an app
 * there must not close itself, so it goes straight on.
 */
export function PrivacyGate({ children }: PropsWithChildren) {
  const asks = Platform.OS !== 'ios'
  // undefined until the stored answer is read.
  const [accepted, setAccepted] = useState<boolean | undefined>(asks ? undefined : true)

  useEffect(() => {
    if (asks) void loadPreference(PREFERENCE).then((value) => setAccepted(value === '1'))
  }, [asks])

  if (accepted) return children
  if (accepted === undefined) return <View className="flex-1 bg-bg" />
  return (
    <PrivacyNotice
      onAccept={() => {
        setAccepted(true)
        void savePreference(PREFERENCE, '1')
      }}
    />
  )
}

function PrivacyNotice({ onAccept }: { onAccept: () => void }) {
  const { t, lang } = useI18n()
  return (
    <View className="flex-1 justify-center bg-bg px-5 py-12">
      <View accessibilityViewIsModal className="w-full max-w-[480px] shrink self-center overflow-hidden rounded-xl border border-line bg-panel">
        <Text accessibilityRole="header" className="px-5 pb-2 pt-5 text-lg font-semibold">{t('privacy.title')}</Text>
        <ScrollView className="shrink grow-0">
          <View className="gap-3 px-5 pb-2">
            <Text className="text-fg-soft text-base leading-[22px]">{t('privacy.intro')}</Text>
            {[t('privacy.data'), t('privacy.stored'), t('privacy.camera')].map((text) => (
              <View key={text} className="flex-row gap-2">
                <Text className="text-muted text-base leading-[22px]">•</Text>
                <Text className="flex-1 text-fg-soft text-base leading-[22px]">{text}</Text>
              </View>
            ))}
            <Text accessibilityRole="link" onPress={() => openPrivacyPolicy(lang)} className="py-1 text-fg text-base font-medium underline">
              {t('privacy.read')}
            </Text>
          </View>
        </ScrollView>
        <View className="gap-2.5 px-5 pb-5 pt-3">
          <Button variant="primary" className="h-12" onPress={onAccept}><Text>{t('privacy.accept')}</Text></Button>
          <Button variant="ghost" className="h-11" onPress={() => BackHandler.exitApp()}><Text>{t('privacy.decline')}</Text></Button>
        </View>
      </View>
    </View>
  )
}
