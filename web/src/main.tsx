import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router'
import { App } from './App'
import { Door } from './Door'
import './app.css'

const root = document.getElementById('root')
if (!root) throw new Error('index.html has no #root')

const queries = new QueryClient()
// Back and Forward can bring a page back as it was. Ask again whether this browser may still enter.
addEventListener('pageshow', (e) => {
  if (e.persisted) queries.invalidateQueries({ queryKey: ['session'] })
})

createRoot(root).render(
  <StrictMode>
    <QueryClientProvider client={queries}>
      <BrowserRouter>
        <Door>
          <App />
        </Door>
      </BrowserRouter>
    </QueryClientProvider>
  </StrictMode>,
)
