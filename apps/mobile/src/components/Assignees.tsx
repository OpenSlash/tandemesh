import { useMemo, useState, type ReactNode } from 'react'
import { ActivityIndicator, Pressable, StyleSheet, Text, View } from 'react-native'
import { Bot, ChevronDown, UsersRound } from 'lucide-react-native'
import { TandemeshClient, type Agent, type Group, type Task } from '../lib/api'
import { userFacingError } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { useSession } from '../lib/SessionContext'
import { useTheme, type ThemeColors } from '../lib/theme'
import { useAgentName } from '../lib/useAgentName'
import { OptionSheet } from './OptionSheet'
import { isLocalTask, useSourceName } from './TaskSource'

// Each person keeps one color wherever they show, picked from their name, as on
// the web. Solid mid tones read on the light and the dark theme alike.
const PERSON_COLORS = ['#0284c7', '#059669', '#d97706', '#e11d48', '#7c3aed', '#0d9488', '#4f46e5', '#ea580c']

function colorOf(name: string): string {
  let hash = 0
  for (const ch of name) hash = (hash * 31 + ch.charCodeAt(0)) >>> 0
  return PERSON_COLORS[hash % PERSON_COLORS.length]
}

const FACE = 22

/**
 * A person as a round face with their first letter: solid for someone on the
 * task's platform, a ring for a member here.
 */
function PersonFace({ name, member, mine }: { name: string; member?: boolean; mine?: boolean }) {
  const { colors } = useTheme()
  const color = colorOf(name)
  return (
    <View style={mine ? [styles.mineRing, { borderColor: colors.accent2 }] : undefined}>
      <View
        style={[
          styles.face,
          { borderRadius: FACE / 2 },
          member ? { borderWidth: 2, borderColor: color } : { backgroundColor: color },
        ]}
      >
        <Text style={[styles.letter, { color: member ? color : '#fff' }]}>{Array.from(name)[0]?.toUpperCase() ?? '?'}</Text>
      </View>
    </View>
  )
}

// Agents and groups are squares in the inverse of the page, as strong as a
// person's face but never colored like one.
function WorkerFace({ group }: { group?: boolean }) {
  const { colors } = useTheme()
  const Icon = group ? UsersRound : Bot
  return (
    <View style={[styles.face, { borderRadius: 5, backgroundColor: colors.fg }]}>
      <Icon size={13} color={colors.bg} />
    </View>
  )
}

type Face = { key: string; label: string; node: ReactNode }

function useFaces(task: Task, me: string, groupName: (id: string) => string): Face[] {
  const { t } = useI18n()
  const agentName = useAgentName()
  const local = isLocalTask(task)
  const faces: Face[] = []
  if (task.assignee) {
    const mine = Boolean(me) && task.assigneeMemberId === me
    faces.push({
      key: 'person',
      label: mine ? t('task.commentByYou') : task.assignee,
      node: <PersonFace name={task.assignee} member={local} mine={mine} />,
    })
  }
  if (task.assigneeAgentId) {
    faces.push({ key: 'agent', label: agentName(task.assigneeAgentId), node: <WorkerFace /> })
  } else if (task.assigneeGroupId) {
    faces.push({ key: 'group', label: groupName(task.assigneeGroupId), node: <WorkerFace group /> })
  }
  return faces
}

/** Who has a task, as faces only: the list's assignee column. */
export function Assignees({ task, me = '', groupName = (id) => id }: { task: Task; me?: string; groupName?: (id: string) => string }) {
  const faces = useFaces(task, me, groupName)
  if (faces.length === 0) return null
  return (
    <View style={styles.faces} accessibilityLabel={faces.map((face) => face.label).join(', ')}>
      {faces.map((face) => (
        <View key={face.key}>{face.node}</View>
      ))}
    </View>
  )
}

/**
 * Who has a task, with one way to change it, as the web's AssigneePanel: "Me"
 * is the person, on the task's platform through your linked account or here
 * for a local task; an agent or group is who works on it in Tandemesh.
 */
export function AssigneePanel({ task, me, agents, groups, onChanged }: {
  task: Task
  me: string
  agents: Agent[]
  groups: Group[]
  onChanged: () => void
}) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const sheet = useMemo(() => makeSheetStyles(colors), [colors])
  const { host, token } = useSession()
  const [client] = useState(() => new TandemeshClient(host, token))
  const sourceName = useSourceName()
  const groupName = (id: string) => groups.find((g) => g.id === id)?.name ?? id
  const faces = useFaces(task, me, groupName)
  const [open, setOpen] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const local = isLocalTask(task)
  const mine = Boolean(me) && task.assigneeMemberId === me
  const workers = agents.filter((a) => !a.role)

  const choose = async (kind: 'me' | 'agent' | 'group', id = '') => {
    setOpen(false)
    setBusy(true)
    setError('')
    try {
      if (kind === 'me') {
        if (local) await client.assignLocalMember(task.id, me)
        else await client.assignTaskMember(task.id, me)
      } else if (kind === 'agent') await client.assignTask(task.id, { agentId: id })
      else await client.assignTask(task.id, { groupId: id })
      onChanged()
    } catch (nextError) {
      setError(userFacingError(nextError, t))
    } finally {
      setBusy(false)
    }
  }

  return (
    <View>
      {faces.length === 0 ? (
        <Text style={[styles.none, { color: colors.faint }]}>{t('tasks.unassigned')}</Text>
      ) : (
        faces.map((face) => (
          <View key={face.key} style={styles.faceRow}>
            {face.node}
            <Text style={[styles.faceLabel, { color: colors.fg }]} numberOfLines={1}>{face.label}</Text>
            {face.key === 'person' && !local ? (
              <Text style={[styles.faceSource, { color: colors.faint }]} numberOfLines={1}>{sourceName(task.provider)}</Text>
            ) : null}
          </View>
        ))
      )}
      <Pressable
        onPress={() => setOpen(true)}
        disabled={busy}
        style={({ pressed }) => [sheet.picker, pressed && sheet.pressed]}
      >
        <Text style={sheet.pickerText}>{busy ? t('common.loading') : t('tasks.assignTo')}</Text>
        {busy ? <ActivityIndicator size="small" color={colors.muted} /> : <ChevronDown size={14} color={colors.muted} />}
      </Pressable>
      {error ? <Text style={[styles.error, { color: colors.err }]}>{error}</Text> : null}
      {open ? (
        <OptionSheet
          title={t('tasks.assignTo')}
          onClose={() => setOpen(false)}
          onPick={(key) => {
            const [kind, ...rest] = key.split(':')
            void choose(kind as 'me' | 'agent' | 'group', rest.join(':'))
          }}
          groups={[
            { options: me && !mine ? [{ key: 'me', label: t('tasks.ownerMe') }] : [] },
            {
              label: t('tasks.agent'),
              options: workers.map((a) => ({ key: `agent:${a.id}`, label: a.name || a.id, disabled: task.assigneeAgentId === a.id, selected: task.assigneeAgentId === a.id })),
            },
            {
              label: t('tasks.group'),
              options: groups.map((g) => ({ key: `group:${g.id}`, label: g.name || g.id, disabled: task.assigneeGroupId === g.id, selected: task.assigneeGroupId === g.id })),
            },
          ]}
        />
      ) : null}
    </View>
  )
}

const styles = StyleSheet.create({
  faces: { flexDirection: 'row', alignItems: 'center', gap: 4 },
  face: { width: FACE, height: FACE, alignItems: 'center', justifyContent: 'center' },
  mineRing: { borderWidth: 2, borderRadius: FACE, padding: 1 },
  letter: { fontSize: 11, fontWeight: '700' },
  faceRow: { flexDirection: 'row', alignItems: 'center', gap: 8, paddingVertical: 3 },
  faceLabel: { flexShrink: 1, fontSize: 13 },
  faceSource: { fontSize: 11 },
  none: { fontSize: 12 },
  error: { fontSize: 11, marginTop: 6 },
})

const makeSheetStyles = (c: ThemeColors) =>
  StyleSheet.create({
    picker: {
      marginTop: 8,
      height: 34,
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'space-between',
      paddingHorizontal: 10,
      borderRadius: 6,
      borderWidth: 1,
      borderColor: c.line2,
      backgroundColor: c.panel2,
    },
    pickerText: { color: c.fgSoft, fontSize: 12.5 },
    pressed: { backgroundColor: c.panel },
  })
