import type { SkipCheck } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { Input } from './ui/input'

/** Lists are typed as comma-separated text; a Chinese comma separates as well. */
export const skipText = (list?: string[]) => (list ?? []).join(', ')

export function skipCheck(labels: string, words: string): SkipCheck {
  const split = (text: string) => text.split(/[,，\n]/).map((v) => v.trim()).filter(Boolean)
  return { labels: split(labels), words: split(words) }
}

/** The basic check shared by automations and assignment rules. */
export function SkipCheckFields({ labels, words, onLabels, onWords }: { labels: string; words: string; onLabels: (v: string) => void; onWords: (v: string) => void }) {
  const { t } = useI18n()
  return (
    <fieldset className="rounded-md border border-line bg-panel/40 p-2 text-[12px] text-muted">
      <legend className="px-1">{t('skip.title')}</legend>
      <p className="text-[11px] text-muted/80">{t('skip.hint')}</p>
      <label className="mt-2 block">
        {t('skip.labels')}
        <Input className="mt-1" value={labels} placeholder={t('skip.labelsPlaceholder')} onChange={(e) => onLabels(e.target.value)} />
      </label>
      <label className="mt-2 block">
        {t('skip.words')}
        <Input className="mt-1" value={words} placeholder={t('skip.wordsPlaceholder')} onChange={(e) => onWords(e.target.value)} />
      </label>
    </fieldset>
  )
}
