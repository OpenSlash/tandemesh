import React from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import App from './App'
import { ThemeProvider } from './lib/theme'
import './index.css'
import { isDesktopRuntime } from './components/app-topbar'
import { openExternalLinksInBrowser } from './lib/desktop'

// The desktop app behaves like a native window: chrome is not selectable.
if (isDesktopRuntime()) document.documentElement.dataset.desktop = ''
openExternalLinksInBrowser()

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 1000,
      retry: 1,
      refetchOnWindowFocus: true,
    },
  },
})

createRoot(document.getElementById('root')!).render(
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
