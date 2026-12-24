import { useEffect, useState } from 'react'
import type { HLJSApi } from 'highlight.js'
import { cn } from '../lib/utils'

// Past this, highlighting would hold up the page; the text shows plain.
const HIGHLIGHT_LIMIT = 200_000

// Loaded on first use so the rest of the app does not carry it. Kept once
// loaded, so code that is still being written stays colored as it grows.
let loaded: HLJSApi | undefined

/** Source text in a pre, highlighted once highlight.js loads and knows the language. */
export function HighlightedCode({ text, language, className }: { text: string; language: string; className?: string }) {
  const [hljs, setHljs] = useState<HLJSApi | undefined>(() => loaded)
  const wanted = Boolean(language) && text.length <= HIGHLIGHT_LIMIT
  useEffect(() => {
    if (!wanted || hljs) return
    let live = true
    void import('highlight.js/lib/common').then(({ default: api }) => {
      loaded = api
      if (live) setHljs(() => api)
    })
    return () => {
      live = false
    }
  }, [wanted, hljs])
  if (!wanted || !hljs?.getLanguage(language)) return <pre className={className}>{text}</pre>
  // highlight.js escapes the text; only its own spans are markup.
  const html = hljs.highlight(text, { language, ignoreIllegals: true }).value
  return <pre className={cn('code-view', className)} dangerouslySetInnerHTML={{ __html: html }} />
}
