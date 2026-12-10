import React from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import App from './App'
import { ThemeProvider } from './lib/theme'
import './index.css'
import { loadSavedLanguage } from './lib/i18n'
import { openExternalLinksInBrowser } from './lib/desktop'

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

// Without its messages the app could only show their keys.
loadSavedLanguage()
  .catch(() => {})
  .then(() => {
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
  })
