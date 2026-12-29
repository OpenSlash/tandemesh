import React from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import App from './App'
import { ThemeProvider } from './lib/theme'
import './index.css'
import { loadSavedLanguage, translate } from './lib/i18n'
import { openExternalLinksInBrowser } from './lib/desktop'
import { showScrollbarsWhileScrolling } from './lib/scrollbars'

openExternalLinksInBrowser()
showScrollbarsWhileScrolling()

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 1000,
      retry: 1,
      refetchOnWindowFocus: true,
    },
  },
})

// Without its messages the app could only show their keys.
loadSavedLanguage()
  .catch(() => {})
  .then(() => {
    const root = document.getElementById('root')!
    createRoot(root, {
      // A render error unmounts the whole app; say what broke instead of
      // leaving a blank window.
      onUncaughtError: (error) => {
        console.error(error)
        const message = error instanceof Error ? `${error.message}\n\n${error.stack ?? ''}` : String(error)
        const page = document.createElement('div')
        page.style.cssText = 'padding:24px;font:13px var(--font-sans);color:var(--color-fg);background:var(--color-bg);height:100vh;overflow:auto'
        const title = document.createElement('p')
        title.textContent = translate('app.crashed')
        const detail = document.createElement('pre')
        detail.style.cssText = 'margin:12px 0;white-space:pre-wrap;font:11px var(--font-mono);color:var(--color-err)'
        detail.textContent = message
        const reload = document.createElement('button')
        reload.textContent = translate('app.reload')
        reload.style.cssText = 'padding:4px 10px;border:1px solid var(--color-line2);border-radius:6px'
        reload.onclick = () => location.reload()
        page.append(title, detail, reload)
        // React empties the root after this returns; the page goes in once it has.
        setTimeout(() => root.replaceChildren(page))
      },
    }).render(
      <React.StrictMode>
        <QueryClientProvider client={queryClient}>
          <BrowserRouter>
            <ThemeProvider>
              <App />
            </ThemeProvider>
          </BrowserRouter>
        </QueryClientProvider>
      </React.StrictMode>,
    )
  })
