import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { api, type Connection } from '../lib/api'
import { Dialog, DialogContent } from './ui/dialog'
import { Button } from './ui/button'
import { ResourcePicker, connectionScope, type ResourceSelection } from './resource-picker'
import { useI18n } from '../lib/i18n'
import { errorMessage } from '../lib/errors'

export function WorkspaceAddProject({
  workspaceId,
  connections,
  open,
  onOpenChange,
}: {
  workspaceId: string
  connections: Connection[]
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const [connectionId, setConnectionId] = useState('')
  const [selection, setSelection] = useState<ResourceSelection>({ instances: [], names: {} })
  const [message, setMessage] = useState('')
  const connection = connections.find((item) => item.id === connectionId)
  const targets = selection.instances
  const save = useMutation({
    mutationFn: async () => {
      for (const target of targets) {
        await api.connectProvider({
          provider: connection?.provider ?? '',
          token: '',
          workspaceId,
          reuseConnectionId: connectionId,
          baseUrl: connection?.baseUrl,
          instance: target,
          name: selection.names[target] || undefined,
        })
      }
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['connections'] })
      setMessage('')
      onOpenChange(false)
    },
    onError: (err) => setMessage(errorMessage(err)),
  })

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent title={t('addProject.title')} description={t('addProject.description')}>
        <div className="flex flex-col gap-3">
          <label className="text-[12px] text-muted">
            {t('addProject.connection')}
            <select
              className="mt-1 h-8 w-full rounded-md border border-line2 bg-panel px-2 text-[12px]"
              value={connectionId}
              onChange={(e) => {
                setConnectionId(e.target.value)
                setMessage('')
              }}
            >
              <option value="">{t('addProject.selectConnection')}</option>
              {connections.map((item) => (
                <option key={item.id} value={item.id}>
                  {item.name || item.provider} · {item.provider}
                </option>
              ))}
            </select>
          </label>

          {connection && (
            <ResourcePicker
              provider={connection.provider}
              baseUrl={connection.baseUrl}
              connectionId={connection.id}
              initial={connectionScope(connection)}
              workspaceId={workspaceId}
              onChange={setSelection}
            />
          )}

          {message && <p className="text-[11px] text-err">{message}</p>}
          <div className="flex justify-end">
            <Button
              type="button"
              variant="primary"
              disabled={!connection || targets.length === 0 || save.isPending}
              onClick={() => save.mutate()}
            >
              {t('addProject.bind')}
            </Button>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  )
}
