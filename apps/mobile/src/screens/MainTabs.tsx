import { useWindowDimensions } from 'react-native'
import { createBottomTabNavigator } from '@react-navigation/bottom-tabs'
import { useBadges } from '../lib/useBadges'
import { MineScreen } from './MineScreen'
import { TasksScreen } from './TasksScreen'
import { AgentsScreen } from './AgentsScreen'
import { DirectScreen } from './DirectScreen'
import { AssistantScreen } from './AssistantScreen'
import { withNativeRouter } from '../navigation/native-router'
import { AppTabBar } from '../components/AppTabBar'

const Tab = createBottomTabNavigator()

// Wrapped once at module level: a new component type per render would remount every tab
// whenever the badge poll updates state.
const MineTab = withNativeRouter(MineScreen)
const TasksTab = withNativeRouter(TasksScreen)
const AgentsTab = withNativeRouter(AgentsScreen)
const DirectTab = withNativeRouter(DirectScreen)
const AssistantTab = withNativeRouter(AssistantScreen)

export function MainTabs() {
  const { width, height } = useWindowDimensions()
  const { needsYou } = useBadges()

  return (
    <Tab.Navigator
      // tabBar is a render callback, not a component type, so it does not remount.
      // eslint-disable-next-line react/no-unstable-nested-components
      tabBar={(props) => <AppTabBar {...props} badges={{ Mine: needsYou }} />}
      screenOptions={{
        headerShown: false,
        tabBarPosition: width >= 720 && width > height ? 'left' : 'bottom',
        tabBarHideOnKeyboard: true,
      }}
    >
      <Tab.Screen name="Mine" component={MineTab} />
      <Tab.Screen name="Tasks" component={TasksTab} />
      <Tab.Screen name="Agents" component={AgentsTab} />
      <Tab.Screen name="Direct" component={DirectTab} />
      <Tab.Screen name="Assistant" component={AssistantTab} />
    </Tab.Navigator>
  )
}
