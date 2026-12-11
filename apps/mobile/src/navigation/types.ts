export type RootStackParamList = {
  Main: undefined
  TaskDetail: { id: string }
  RunDetail: { id: string }
  Diff: { id: string }
  SessionDetail: { id: string }
  AgentSessions: { id: string; name: string }
  Group: { id: string; name: string }
  Conversation: { id: string }
  Notifications: undefined
  Settings: undefined
  SettingsSection: { section: string }
  PairStart: undefined
  PairManual: undefined
  PairTailnet: undefined
}
