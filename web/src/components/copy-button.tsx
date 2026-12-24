import { useState } from 'react'
import { Check, Copy } from 'lucide-react'
import { useI18n } from '../lib/i18n'
import { Button } from './ui/button'

export function CopyButton({ text, title, className }: { text: string; title?: string; className?: string }) {
  const { t } = useI18n()
  const [copied, setCopied] = useState(false)
  const label = title ?? t('common.copy')
  return (
    <Button
      size="icon-inline"
      variant="ghost"
      className={className}
      type="button"
      title={label}
      aria-label={label}
      onClick={() => {
        void navigator.clipboard.writeText(text)
        setCopied(true)
        window.setTimeout(() => setCopied(false), 1200)
      }}
    >
      {copied ? <Check className="h-3.5 w-3.5 text-ok" /> : <Copy className="h-3.5 w-3.5" />}
    </Button>
  )
}
