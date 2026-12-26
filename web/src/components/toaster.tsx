import { useCallback, useEffect, useSyncExternalStore } from 'react'
import { X } from 'lucide-react'
import { errorMessage } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { isPlainKey } from '../lib/list-keys'
import { currentToast, onToast, showToast } from '../lib/toast'
import { cn } from '../lib/utils'
import { Kbd } from './ui/kbd'
import { Button } from './ui/button'

/** Shows what was just done; Undo, or Z, takes it back while it shows. */
export function Toaster() {
  const { t } = useI18n()
  const toast = useSyncExternalStore(onToast, currentToast)
  const undo = useCallback(() => {
    const action = currentToast()?.undo
    if (!action) return
    showToast(null)
    action().catch((error) => showToast({ text: errorMessage(error), tone: 'err' }))
  }, [])
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'z' || e.repeat || !isPlainKey(e) || !currentToast()?.undo) return
      e.preventDefault()
      undo()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [undo])
  return (
    <div role="status" className="pointer-events-none fixed inset-x-0 bottom-5 z-[60] flex justify-center px-4">
      {toast && (
        <div className="pointer-events-auto flex max-w-[480px] items-center gap-2 rounded-lg border border-line2 bg-panel py-1.5 pl-3.5 pr-1.5 text-sm shadow-lg animate-in fade-in-0 slide-in-from-bottom-2">
          <span className={cn('min-w-0 truncate', toast.tone === 'err' && 'text-err')}>{toast.text}</span>
          {toast.undo && (
            <Button size="sm" variant="ghost" className="text-accent2 hover:text-accent2" onClick={undo}>
              {t('common.undo')} <Kbd>Z</Kbd>
            </Button>
          )}
          <Button size="icon-xs" variant="ghost" aria-label={t('common.close')} onClick={() => showToast(null)}>
            <X className="h-3.5 w-3.5" />
          </Button>
        </div>
      )}
    </div>
  )
}
