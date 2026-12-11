import { useEffect, useState } from 'react'
import { useI18n } from '../../lib/i18n'
import { Button } from './button'
import { Dialog, DialogContent } from './dialog'
import { Input } from './input'

interface Question {
  /** What will be done; also the label of the button that does it. */
  action: string
  message: string
  danger?: boolean
  /** Asks for a text, starting from this one. */
  initial?: string
}

type Pending = Question & { answer: (value: string | null) => void }

let show: ((pending: Pending) => void) | null = null

function ask(question: Question): Promise<string | null> {
  return new Promise((resolve) => {
    if (show) show({ ...question, answer: resolve })
    else resolve(null)
  })
}

/**
 * Asks before something is done. Use it instead of window.confirm, which the
 * desktop app's web view does not show: there it answers no by itself.
 */
export async function confirmAction(question: Omit<Question, 'initial'>): Promise<boolean> {
  return (await ask(question)) !== null
}

/** Asks for a text; null when the person cancels. Use it instead of window.prompt. */
export function askText(question: Question): Promise<string | null> {
  return ask({ initial: '', ...question })
}

/** Shows what confirmAction and askText ask. Rendered once, for the whole app. */
export function AskHost() {
  const { t } = useI18n()
  const [pending, setPending] = useState<Pending | null>(null)
  const [text, setText] = useState('')

  useEffect(() => {
    show = (next) => {
      setText(next.initial ?? '')
      setPending((current) => {
        current?.answer(null)
        return next
      })
    }
    return () => {
      show = null
    }
  }, [])

  const answer = (value: string | null) => {
    pending?.answer(value)
    setPending(null)
  }
  if (!pending) return null
  const asksText = pending.initial !== undefined

  return (
    <Dialog open onOpenChange={(open) => !open && answer(null)}>
      <DialogContent title={pending.action} description={pending.message}>
        <form
          className="flex flex-col gap-4"
          onSubmit={(event) => {
            event.preventDefault()
            if (!asksText || text.trim()) answer(text)
          }}
        >
          {asksText && <Input autoFocus aria-label={pending.message} value={text} onChange={(event) => setText(event.target.value)} />}
          <div className="flex justify-end gap-2">
            <Button type="button" variant="ghost" autoFocus={pending.danger} onClick={() => answer(null)}>
              {t('common.cancel')}
            </Button>
            <Button
              type="submit"
              variant={pending.danger ? 'danger' : 'primary'}
              autoFocus={!asksText && !pending.danger}
              disabled={asksText && !text.trim()}
            >
              {pending.action}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  )
}
