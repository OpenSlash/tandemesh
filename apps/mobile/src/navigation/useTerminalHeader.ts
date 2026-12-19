import { useEffect, useLayoutEffect, useState } from 'react'
import { Keyboard, Platform } from 'react-native'
import { useNavigation } from '@react-navigation/native'
import type { NativeStackNavigationProp } from '@react-navigation/native-stack'
import { useLayout } from '../lib/layout'
import type { RootStackParamList } from './types'

// The Android IME and stack header can consume the entire landscape viewport.
// Use window dimensions, not the panel height: hiding the header changes the latter.
export function useTerminalHeader(focused: boolean) {
  const navigation = useNavigation<NativeStackNavigationProp<RootStackParamList, 'Terminal'>>()
  const { compactRail } = useLayout()
  const eligible = Platform.OS === 'android' && focused && compactRail
  const [typing, setTyping] = useState(false)
  useEffect(() => {
    if (!eligible) return
    setTyping(Keyboard.isVisible())
    const show = Keyboard.addListener('keyboardDidShow', () => setTyping(true))
    const hide = Keyboard.addListener('keyboardDidHide', () => setTyping(false))
    return () => {
      show.remove()
      hide.remove()
    }
  }, [eligible])
  const hidden = eligible && typing
  useLayoutEffect(() => {
    if (Platform.OS === 'android') navigation.setOptions({ headerShown: !hidden })
  }, [hidden, navigation])
  return hidden
}
