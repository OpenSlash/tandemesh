import type { ComponentType } from 'react'
import { useNavigation, useRoute } from '@react-navigation/native'
import { useScreenKey } from '../lib/SessionContext'
import { RouterContext, type RouteName } from '../lib/RouterContext'
import { ContentColumn } from '../components/ContentColumn'

/** Options as for ContentColumn: full for the window's whole width, besideRail for a tab's page. */
export function withNativeRouter(
  Component: ComponentType,
  { full = false, besideRail = false }: { full?: boolean; besideRail?: boolean } = {},
) {
  return function NativeRoutedScreen() {
    const navigation = useNavigation<any>()
    const route = useRoute<any>()
    const key = useScreenKey(route.name)
    return (
      <RouterContext.Provider
        value={{
          params: route.params,
          navigate: (name: RouteName, params?: Record<string, string>) => navigation.navigate(name, params),
          back: () => navigation.goBack(),
        }}
      >
        <ContentColumn full={full} besideRail={besideRail}>
          <Component key={key} />
        </ContentColumn>
      </RouterContext.Provider>
    )
  }
}
