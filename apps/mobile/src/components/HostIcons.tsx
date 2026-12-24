import { useEffect, useState } from 'react'
import { StyleSheet, Text, View } from 'react-native'
import Svg, { Path, SvgXml } from 'react-native-svg'
import { HelpCircle } from 'lucide-react-native'
import { TandemeshClient, type Machine } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { useSession } from '../lib/SessionContext'
import { useTheme } from '../lib/theme'
import { Picker } from './ui/select'

// The same marks as web/src/components/host-select.tsx.
const OS_PATHS: Record<'macos' | 'windows' | 'linux', string> = {
  macos:
    'M12.152 6.896c-.948 0-2.415-1.078-3.96-1.04-2.04.027-3.91 1.183-4.961 3.014-2.117 3.675-.546 9.103 1.519 12.09 1.013 1.454 2.208 3.09 3.792 3.039 1.52-.065 2.09-.987 3.935-.987 1.831 0 2.35.987 3.96.948 1.637-.026 2.676-1.48 3.676-2.948 1.156-1.688 1.636-3.325 1.662-3.415-.039-.013-3.182-1.221-3.22-4.857-.026-3.04 2.48-4.494 2.597-4.559-1.429-2.09-3.623-2.324-4.39-2.376-2-.156-3.675 1.09-4.61 1.09zM15.53 3.83c.843-1.012 1.4-2.427 1.245-3.83-1.207.052-2.662.805-3.532 1.818-.78.896-1.454 2.338-1.273 3.714 1.338.104 2.715-.688 3.559-1.701',
  windows: 'M2 4.5 10.2 3.4v7.9H2zM11.2 3.2 22 1.7v9.6H11.2zM2 12.7h8.2v7.9L2 19.5zM11.2 12.7H22v9.6l-10.8-1.5z',
  linux:
    'M12 2c-2.2 0-3.6 1.9-3.6 4.4 0 1.3.3 2.2-.6 3.6C6.5 12 5 14.2 5 16.6c0 1 .3 1.8.8 2.4-.9.4-1.8 1-1.8 1.8 0 1 1.6 1.2 3.4 1.2 1.3 0 2.2-.4 2.8-.8.6.1 1.2.1 1.8.1s1.2 0 1.8-.1c.6.4 1.5.8 2.8.8 1.8 0 3.4-.2 3.4-1.2 0-.8-.9-1.4-1.8-1.8.5-.6.8-1.4.8-2.4 0-2.4-1.5-4.6-2.8-6.6-.9-1.4-.6-2.3-.6-3.6C15.6 3.9 14.2 2 12 2zm-1.6 4a.9.9 0 1 0 0 1.8.9.9 0 0 0 0-1.8zm3.2 0a.9.9 0 1 0 0 1.8.9.9 0 0 0 0-1.8z',
}

function machineOS(labels: string[] = []) {
  const os = labels.find((label) => label.startsWith('os='))?.slice(3)
  return os === 'darwin' ? 'macos' : os === 'windows' || os === 'linux' ? os : undefined
}

/** A machine's operating system, from its os= label. */
export function OsIcon({ labels, size = 14, color }: { labels?: string[]; size?: number; color?: string }) {
  const { colors } = useTheme()
  const os = machineOS(labels)
  const fill = color ?? colors.muted
  if (!os) return <HelpCircle size={size} color={fill} />
  return (
    <Svg width={size} height={size} viewBox="0 0 24 24">
      <Path d={OS_PATHS[os]} fill={fill} fillRule={os === 'linux' ? 'evenodd' : undefined} />
    </Svg>
  )
}

export type DotTone = 'ok' | 'busy' | 'warn' | 'off'

/** Online, recoverable or offline, as the web's StatusDot. */
export function StatusDot({ tone }: { tone: DotTone }) {
  const { colors } = useTheme()
  const color = tone === 'ok' ? colors.ok : tone === 'busy' ? colors.info : tone === 'warn' ? colors.warn : colors.faint
  return <View style={[styles.dot, { backgroundColor: color }]} />
}

/** Runtime id to its ACP Registry id, from what the machines report. */
export function registryIds(machines: Machine[]): Map<string, string> {
  const out = new Map<string, string>()
  for (const machine of machines) {
    for (const runtime of machine.runtimeDetails ?? []) {
      if (runtime.registryId) out.set(runtime.id, runtime.registryId)
    }
  }
  return out
}

// Registry icons rarely change; one fetch per id for the life of the app.
const iconCache = new Map<string, Promise<string | null>>()

function useRegistryIcon(registryId?: string): string | null {
  const { host, token } = useSession()
  const [xml, setXml] = useState<string | null>(null)
  useEffect(() => {
    if (!registryId) return
    let cancelled = false
    const key = `${host}|${registryId}`
    let pending = iconCache.get(key)
    if (!pending) {
      pending = new TandemeshClient(host, token).acpIcon(registryId).catch(() => null)
      iconCache.set(key, pending)
    }
    void pending.then((value) => {
      if (!cancelled) setXml(value)
    })
    return () => {
      cancelled = true
    }
  }, [host, token, registryId])
  return registryId ? xml : null
}

/**
 * A runtime's icon from the ACP Registry, tinted with the theme like the web's AgentIcon;
 * runtimes outside the registry show their initial in the same box.
 */
export function RuntimeIcon({ registryId, name, size = 16, color }: { registryId?: string; name: string; size?: number; color?: string }) {
  const { colors } = useTheme()
  const xml = useRegistryIcon(registryId)
  const tintColor = color ?? colors.fg
  if (xml) return <SvgXml xml={xml} width={size} height={size} color={tintColor} />
  return (
    <View style={[styles.initial, { width: size, height: size }]}>
      <Text style={[styles.initialText, { color: tintColor, fontSize: size * 0.85, lineHeight: size }]}>
        {name.slice(0, 1).toUpperCase()}
      </Text>
    </View>
  )
}

/** Picks a machine, each with its OS and whether it is online, as the web's MachineSelect. */
export function MachineSelect({ machines, value, onChange, label }: {
  machines: Machine[]
  value: string
  onChange: (value: string) => void
  label?: string
}) {
  const { t } = useI18n()
  const options = machines.map((machine) => {
    const online = machine.status === 'online'
    return {
      value: machine.id,
      label: machine.name,
      icon: <OsIcon labels={machine.labels} />,
      hint: online ? undefined : t('live.statusOffline'),
      trailing: <StatusDot tone={online ? 'ok' : 'off'} />,
    }
  })
  return <Picker value={value} options={options} onChange={onChange} label={label} empty={t('live.noHost')} />
}

/** Picks a runtime, each with its registry icon, as the web's RuntimeSelect. */
export function RuntimeSelect({ runtimes, value, onChange, label }: {
  runtimes: { id: string; name?: string; registryId?: string; hint?: string }[]
  value: string
  onChange: (value: string) => void
  label?: string
}) {
  const { t } = useI18n()
  const options = runtimes.map((runtime) => ({
    value: runtime.id,
    label: runtime.name || runtime.id,
    hint: runtime.hint,
    icon: <RuntimeIcon registryId={runtime.registryId} name={runtime.name || runtime.id} size={15} />,
  }))
  return (
    <Picker value={value} options={options} onChange={onChange} label={label}
      placeholder={t('live.selectRuntime')} empty={t('live.noRuntimes')} />
  )
}

const styles = StyleSheet.create({
  dot: { width: 6, height: 6, borderRadius: 3 },
  initial: { alignItems: 'center', justifyContent: 'center' },
  initialText: { fontWeight: '700' },
})
