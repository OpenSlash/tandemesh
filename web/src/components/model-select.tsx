import type { Machine } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { modelsOn, withChosen } from '../lib/models'
import { Input } from './ui/input'
import { Picker } from './ui/select'

/** Chooses an agent's model in a form; empty is the agent program's own default. */
export function ModelSelect({
  machines,
  runtime,
  machineId,
  value,
  onChange,
}: {
  machines: Machine[]
  runtime: string
  machineId?: string
  value: string
  onChange: (value: string) => void
}) {
  const { t } = useI18n()
  const { models, fallback } = modelsOn(machines, runtime, machineId)
  if (models.length === 0) {
    // Its machine did not say what it offers: the user may know.
    return <Input className="mt-1" value={value} onChange={(event) => onChange(event.target.value)} placeholder={`${t('agents.defaultModel')} · ${t('agents.modelId')}`} />
  }
  const usual = models.find((model) => model.id === fallback)?.name || fallback
  return (
    <Picker
      className="mt-1"
      value={value}
      onChange={onChange}
      ariaLabel={t('agents.model')}
      options={[
        { value: '', label: t('agents.defaultModel'), hint: usual },
        ...withChosen(models, value).map((model) => ({ value: model.id, label: model.name || model.id, hint: model.name ? model.id : undefined })),
      ]}
    />
  )
}

/** Shows a chat's model in its composer and changes it for the next message. */
export function ChatModel({
  machines,
  runtime,
  machineId,
  value,
  onChange,
  disabled,
}: {
  machines: Machine[]
  runtime: string
  machineId?: string
  /** The one chosen for the chat or its agent; empty is the program's default. */
  value: string
  onChange: (value: string) => void
  disabled?: boolean
}) {
  const { t } = useI18n()
  const { models, fallback } = modelsOn(machines, runtime, machineId)
  if (models.length === 0) return null
  const current = value || fallback
  return (
    <Picker
      compact
      value={current}
      disabled={disabled}
      ariaLabel={t('live.model')}
      placeholder={t('live.defaultModel')}
      options={withChosen(models, current).map((model) => ({ value: model.id, label: model.name || model.id }))}
      onChange={onChange}
      className="max-w-[220px]"
    />
  )
}
