import { useI18n } from '../lib/i18n'

/** Marks a feature that may still change; what it risks is said where it is used. */
export function Experimental() {
  const { t } = useI18n()
  return (
    <span className="rounded border border-warn/40 bg-warn/10 px-1.5 py-0.5 text-xs font-medium text-warn" title={t('common.experimentalHint')}>
      {t('common.experimental')}
    </span>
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
