import { useEffect, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { api } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { useWorkspace } from '../lib/workspace'
import { Button } from '../components/ui/button'
import { AgentTabs } from '../components/agent-tabs'

/** Plain text every agent in the workspace reads before a task, alone or in a group. */
export default function AgentInstructionsPage() {
  const { t } = useI18n()
  const qc = useQueryClient()
  const { workspaceId, workspaces } = useWorkspace()
  const saved = workspaces.find((w) => w.id === workspaceId)?.instructions ?? ''
  const [text, setText] = useState(saved)
  useEffect(() => setText(saved), [saved, workspaceId])
  const save = useMutation({
    mutationFn: () => api.updateWorkspace(workspaceId, { instructions: text.trim() }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['workspaces'] })
    },
  })
  const changed = text.trim() !== saved

  return (
    <div className="mx-auto max-w-[1180px] px-6 py-5">
      <AgentTabs />
      <h1 className="text-[18px] font-semibold tracking-tight">{t('agentTabs.instructionsTitle')}</h1>
      <p className="mt-0.5 text-[12px] text-muted">{t('agentTabs.instructionsHint')}</p>
      <form
        className="mt-4"
        onSubmit={(e) => {
          e.preventDefault()
          if (changed) save.mutate()
        }}
      >
        <textarea
          className="w-full rounded-md border border-line2 bg-panel px-2 py-1.5 text-[12.5px] text-fg placeholder:text-muted/60 focus:outline-none focus:ring-1 focus:ring-accent2"
          rows={14}
          maxLength={16384}
          value={text}
          placeholder={t('agentTabs.instructionsPlaceholder')}
          onChange={(e) => {
            setText(e.target.value)
            if (save.isSuccess || save.isError) save.reset()
          }}
        />
        <p className="mt-1 text-[10.5px] text-muted/70">{t('agentTabs.instructionsRank')}</p>
        <div className="mt-2 flex items-center justify-end gap-2">
          {save.isSuccess && <p className="text-[10.5px] text-ok">{t('agentTabs.saved')}</p>}
          {save.isError && <p className="text-[10.5px] text-err">{save.error.message}</p>}
          <Button type="submit" variant="primary" disabled={!changed || save.isPending}>
            {t('common.save')}
          </Button>
        </div>
      </form>
    </div>
  )
}
