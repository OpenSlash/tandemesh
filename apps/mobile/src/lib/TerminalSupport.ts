import { createContext } from 'react'
import { Platform } from 'react-native'
import { supportsTerminalView } from './terminal'

export const TerminalSupport = createContext(supportsTerminalView(Platform.OS))
