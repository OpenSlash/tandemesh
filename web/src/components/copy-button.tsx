import { useState } from 'react'
import { Check, Copy } from 'lucide-react'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'

export function CopyButton({ text, title, className }: { text: string; title?: string; className?: string }) {
  const { t } = useI18n()
  const [copied, setCopied] = useState(false)
  const label = title ?? t('common.copy')
  return (
    <button
      type="button"
      title={label}
      aria-label={label}
      className={cn('text-muted hover:text-fg', className)}
      onClick={() => {
        void navigator.clipboard.writeText(text)
        setCopied(true)
        window.setTimeout(() => setCopied(false), 1200)
      }}
    >
      {copied ? <Check className="h-3.5 w-3.5 text-ok" /> : <Copy className="h-3.5 w-3.5" />}
    </button>
  )
}
