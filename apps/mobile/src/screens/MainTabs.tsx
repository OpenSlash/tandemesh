import { useWindowDimensions } from 'react-native'
import { createBottomTabNavigator } from '@react-navigation/bottom-tabs'
import { useBadges } from '../lib/useBadges'
import { TasksScreen } from './TasksScreen'
import { SessionsScreen } from './SessionsScreen'
import { SettingsScreen } from './SettingsScreen'
import { withNativeRouter } from '../navigation/native-router'
import { AppTabBar } from '../components/AppTabBar'

const Tab = createBottomTabNavigator()

// Wrapped once at module level: a new component type per render would remount every tab
// whenever the badge poll updates state.
const TasksTab = withNativeRouter(TasksScreen)
const SessionsTab = withNativeRouter(SessionsScreen)
const SettingsTab = withNativeRouter(SettingsScreen)

export function MainTabs() {
  const { width, height } = useWindowDimensions()
  const { needsYou } = useBadges()

  return (
    <Tab.Navigator
      // tabBar is a render callback, not a component type, so it does not remount.
      // eslint-disable-next-line react/no-unstable-nested-components
      tabBar={(props) => <AppTabBar {...props} badges={{ Sessions: needsYou }} />}
      screenOptions={{
        headerShown: false,
        tabBarPosition: width >= 720 && width > height ? 'left' : 'bottom',
        tabBarHideOnKeyboard: true,
      }}
    >
      <Tab.Screen name="Tasks" component={TasksTab} />
      <Tab.Screen name="Sessions" component={SessionsTab} />
      <Tab.Screen name="Settings" component={SettingsTab} />
    </Tab.Navigator>
  )
}
