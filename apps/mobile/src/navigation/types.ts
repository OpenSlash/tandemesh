export type RootStackParamList = {
  Main: undefined
  TaskDetail: { id: string; from?: string }
  RunDetail: { id: string }
  Diff: { id: string }
  SessionDetail: { id: string }
  AgentSessions: { id: string; name: string }
  Group: { id: string; name: string }
  Conversation: { id: string }
  Terminal: { id?: string; machineId?: string; cwd?: string; workspaceId?: string } | undefined
  Notifications: undefined
  Settings: undefined
  SettingsSection: { section: string }
  PairStart: undefined
  PairManual: undefined
  PairTailnet: undefined
}
