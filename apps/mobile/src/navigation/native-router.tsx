import type { ComponentType } from 'react'
import { useNavigation, useRoute } from '@react-navigation/native'
import { RouterContext, type RouteName } from '../lib/RouterContext'
import { ContentColumn } from '../components/ContentColumn'

/** full: the page takes the window's whole width instead of a readable column. */
export function withNativeRouter(Component: ComponentType, { full = false }: { full?: boolean } = {}) {
  return function NativeRoutedScreen() {
    const navigation = useNavigation<any>()
    const route = useRoute<any>()
    return (
      <RouterContext.Provider
        value={{
          params: route.params,
          navigate: (name: RouteName, params?: Record<string, string>) => navigation.navigate(name, params),
          back: () => navigation.goBack(),
        }}
      >
        <ContentColumn full={full}>
          <Component />
        </ContentColumn>
      </RouterContext.Provider>
    )
  }
}
