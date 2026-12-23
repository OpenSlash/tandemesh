import { useState, type ReactNode } from 'react'
import ReactMarkdown, { defaultUrlTransform } from 'react-markdown'
import remarkGfm from 'remark-gfm'
import { ImageIcon } from 'lucide-react'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'
import { useSourceName } from './source'

/** Where synced text came from, so its images can point back there. */
export type MarkdownSource = { provider: string; url?: string }

// asset: marks an image only the platform's signed-in users can open.
const keepAssets = (url: string) => (url.startsWith('asset:') ? url : defaultUrlTransform(url))

export function Markdown({
  children,
  className,
  source,
  image,
}: {
  children: string
  className?: string
  source?: MarkdownSource
  /** Draws an image itself, such as one relative to a file; null leaves it to the default. */
  image?: (src: string, alt?: string) => ReactNode
}) {
  return (
    <div className={cn('select-text min-w-0 text-[12.5px] leading-relaxed text-fg/90', className)}>
      <ReactMarkdown
        remarkPlugins={[remarkGfm]}
        urlTransform={keepAssets}
        components={{
          img: ({ src, alt }) => {
            const url = typeof src === 'string' ? src : ''
            return image?.(url, alt) ?? <SyncedImage src={url} alt={alt} source={source} />
          },
          p: ({ children }) => <p className="my-1 whitespace-pre-wrap">{children}</p>,
          a: ({ href, children }) => (
            <a href={href} target="_blank" rel="noreferrer" className="text-accent2 underline">
              {children}
            </a>
          ),
          ul: ({ children }) => <ul className="my-1 list-disc pl-5">{children}</ul>,
          ol: ({ children }) => <ol className="my-1 list-decimal pl-5">{children}</ol>,
          li: ({ children }) => <li className="my-0.5">{children}</li>,
          h1: ({ children }) => <h1 className="mb-1 mt-2 text-[15px] font-semibold">{children}</h1>,
          h2: ({ children }) => <h2 className="mb-1 mt-2 text-[14px] font-semibold">{children}</h2>,
          h3: ({ children }) => <h3 className="mb-1 mt-2 text-[13px] font-semibold">{children}</h3>,
          blockquote: ({ children }) => (
            <blockquote className="my-1 border-l-2 border-line2 pl-3 text-muted">{children}</blockquote>
          ),
          pre: ({ children }) => (
            <pre className="my-1 overflow-x-auto rounded-md bg-panel2 p-2 font-mono text-[11px]">{children}</pre>
          ),
          code: ({ className: codeClass, children }) => (
            <code className={cn('rounded bg-panel2 px-1 py-0.5 font-mono text-[11px]', codeClass)}>{children}</code>
          ),
          table: ({ children }) => (
            <div className="my-2 overflow-x-auto">
              <table className="w-full border-collapse text-[11.5px]">{children}</table>
            </div>
          ),
          th: ({ children }) => <th className="border border-line px-2 py-1 text-left font-medium">{children}</th>,
          td: ({ children }) => <td className="border border-line px-2 py-1">{children}</td>,
          hr: () => <hr className="my-2 border-line" />,
        }}
      >
        {children}
      </ReactMarkdown>
    </div>
  )
}

/**
 * An image in synced text. One the panel cannot load, such as an upload only
 * the platform's signed-in users can open, shows as a link to the original.
 */
function SyncedImage({ src, alt, source }: { src: string; alt?: string; source?: MarkdownSource }) {
  const { t } = useI18n()
  const sourceName = useSourceName()
  const [failed, setFailed] = useState(false)
  if (src && !src.startsWith('asset:') && !failed) {
    return <img src={src} alt={alt ?? ''} className="my-1 max-h-96 max-w-full rounded border border-line" onError={() => setFailed(true)} />
  }
  const label = source ? t('markdown.imageOn', { source: sourceName(source.provider) }) : t('markdown.image')
  const chip = (
    <>
      <ImageIcon className="h-3.5 w-3.5 shrink-0" />
      {label}
    </>
  )
  const style = 'my-0.5 inline-flex items-center gap-1 rounded border border-line bg-panel2 px-1.5 py-0.5 text-[11px] text-muted'
  return source?.url ? (
    <a href={source.url} target="_blank" rel="noreferrer" className={cn(style, 'hover:text-fg')}>{chip}</a>
  ) : (
    <span className={style}>{chip}</span>
  )
}
