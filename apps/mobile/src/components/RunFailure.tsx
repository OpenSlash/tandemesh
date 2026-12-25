import { useState } from 'react'
import { Pressable, Text, View } from 'react-native'
import { failureOf } from '../lib/failure'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'

/** Why a run failed and what to do about it, with the agent's own words below. */
export function RunFailure({ code, message, className }: { code?: string; message?: string; className?: string }) {
  const { t } = useI18n()
  const failure = failureOf(t, code)
  const [open, setOpen] = useState(failure?.telling ?? true)
  const raw = [code, message].filter(Boolean).join(': ')
  if (!raw) return null
  return (
    <View className={cn('rounded-lg border-hairline px-2.5 py-[7px] border-err/35 bg-err/10', className)}>
      {failure ? (
        <>
          <Text className="text-err text-sm font-semibold">{failure.title}</Text>
          <Text className="mt-0.5 text-fg-soft text-sm">{failure.hint}</Text>
          <Pressable onPress={() => setOpen(!open)} hitSlop={8} accessibilityRole="button" accessibilityState={{ expanded: open }}>
            <Text className="mt-1 text-muted text-xs">{t('failure.details')}</Text>
          </Pressable>
          {open ? <Text selectable className="mt-0.5 text-muted text-xs">{raw}</Text> : null}
        </>
      ) : (
        <Text selectable className="text-err text-sm leading-[17px]">{raw}</Text>
      )}
    </View>
  )
}
