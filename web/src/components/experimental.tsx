import { useI18n } from '../lib/i18n'
import { Badge } from './ui/badge'

/** Marks a feature that may still change; what it risks is said where it is used. */
export function Experimental() {
  const { t } = useI18n()
  return (
    <Badge variant="warn" className="font-medium" title={t('common.experimentalHint')}>
      {t('common.experimental')}
    </Badge>
  )
}

/** The risks of what the person is about to do, one per line of text. */
export function Risks({ text }: { text: string }) {
  return (
    <ul className="list-disc space-y-1 rounded-md border border-warn/40 bg-warn/10 py-2 pl-7 pr-3 text-xs leading-5 text-warn">
      {text.split('\n').map((line) => <li key={line}>{line}</li>)}
    </ul>
  )
}
