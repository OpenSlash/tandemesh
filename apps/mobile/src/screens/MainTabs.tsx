import { createBottomTabNavigator } from '@react-navigation/bottom-tabs'
import { useBadges } from '../lib/useBadges'
import { MineScreen } from './MineScreen'
import { TasksScreen } from './TasksScreen'
import { AgentsScreen } from './AgentsScreen'
import { DirectScreen } from './DirectScreen'
import { AssistantScreen } from './AssistantScreen'
import { withNativeRouter } from '../navigation/native-router'
import { AppTabBar } from '../components/AppTabBar'
import { useLayout } from '../lib/layout'

const Tab = createBottomTabNavigator()

// Wrapped once at module level: a new component type per render would remount every tab
// whenever the badge poll updates state.
const MineTab = withNativeRouter(MineScreen, { besideRail: true })
const TasksTab = withNativeRouter(TasksScreen, { besideRail: true })
const AgentsTab = withNativeRouter(AgentsScreen, { besideRail: true })
const DirectTab = withNativeRouter(DirectScreen, { besideRail: true })
const AssistantTab = withNativeRouter(AssistantScreen, { besideRail: true })

export function MainTabs() {
  const { rail } = useLayout()
  const { needsYou } = useBadges()

  return (
    <Tab.Navigator
      // tabBar is a render callback, not a component type, so it does not remount.
      // eslint-disable-next-line react/no-unstable-nested-components
      tabBar={(props) => <AppTabBar {...props} badges={{ Mine: needsYou }} />}
      screenOptions={{
        headerShown: false,
        tabBarPosition: rail ? 'left' : 'bottom',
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
