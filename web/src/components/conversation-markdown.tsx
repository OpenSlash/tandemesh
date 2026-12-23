import { isValidElement, memo, type ReactNode } from 'react'
import { defaultUrlTransform } from 'react-markdown'
import { Streamdown, type StreamdownProps } from 'streamdown/core'
import { useI18n } from '../lib/i18n'
import { CopyButton } from './copy-button'
import { HighlightedCode } from './highlighted-code'
import { markdownComponents } from './markdown'

// Kept outside the component: a new object each render would make every
// block of a reply render again with each piece that arrives.
const components = { ...markdownComponents, pre: CodeBlock } as StreamdownProps['components']
// Raw HTML in a reply stays text, so there is nothing to parse or sanitize.
const NO_PLUGINS: NonNullable<StreamdownProps['rehypePlugins']> = []

/**
 * An agent's reply. While it is being written only the block that grows
 * renders again, and Markdown that is not closed yet already reads right.
 */
export const ConversationMarkdown = memo(function ConversationMarkdown({ text, streaming }: { text: string; streaming?: boolean }) {
  return (
    <Streamdown
      className="min-w-0 select-text space-y-2 break-words text-base leading-relaxed text-fg"
      mode={streaming ? 'streaming' : 'static'}
      components={components}
      rehypePlugins={NO_PLUGINS}
      urlTransform={defaultUrlTransform}
    >
      {text}
    </Streamdown>
  )
})

function CodeBlock({ children }: { children?: ReactNode }) {
  const { t } = useI18n()
  const code = isValidElement<{ className?: string; children?: ReactNode }>(children) ? children.props : undefined
  const text = String(code?.children ?? '').replace(/\n$/, '')
  const language = /language-([^\s]+)/.exec(code?.className ?? '')?.[1] ?? ''
  return (
    <div className="my-2 overflow-hidden rounded-lg border border-line bg-panel">
      <div className="flex h-7 items-center justify-between border-b border-line px-3 text-xs text-muted">
        <span className="font-mono">{language || t('session.code')}</span>
        <CopyButton text={text} />
      </div>
      <HighlightedCode text={text} language={language} className="overflow-x-auto p-3 font-mono text-sm leading-[1.5] text-fg" />
    </div>
  )
}
