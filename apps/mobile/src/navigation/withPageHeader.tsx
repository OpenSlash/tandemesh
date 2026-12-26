import { useLayoutEffect, useState, type ComponentType } from 'react'
import { Platform, useWindowDimensions } from 'react-native'
import { useNavigation } from '@react-navigation/native'
import type { NativeStackNavigationProp } from '@react-navigation/native-stack'
import { PageHeader, type PageHeaderState } from '../lib/PageHeader'
import { PageHeaderActions, PageTitle } from '../components/PageHeaderActions'
import { pageHeaderItems } from './pageHeaderItems'
import type { RootStackParamList } from './types'

/** Lets the page put its name and controls in the native header: native bar items on iOS. */
export function withPageHeader(Page: ComponentType) {
  return function PageWithHeader() {
    const navigation = useNavigation<NativeStackNavigationProp<RootStackParamList>>()
    const [header, setHeader] = useState<PageHeaderState | null>(null)
    const { width } = useWindowDimensions()
    // Beside the back button, and one or two controls.
    const maxWidth = Math.min(480, width - (header?.primary || header?.connecting ? 208 : 156))
    useLayoutEffect(() => {
      const ios = Platform.OS === 'ios'
      navigation.setOptions({
        headerTitle: header ? () => <PageTitle title={header.title} status={header.status} maxWidth={maxWidth} centered={ios} /> : undefined,
        ...(ios
          ? { unstable_headerRightItems: header ? () => pageHeaderItems(header) : undefined }
          : { headerRight: header ? () => <PageHeaderActions header={header} /> : undefined }),
      })
    }, [navigation, header, maxWidth])
    return (
      <PageHeader.Provider value={setHeader}>
        <Page />
      </PageHeader.Provider>
    )
  }
}
