import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { CssBaseline, ThemeProvider } from '@mui/material'
import { md2Theme } from './theme'
import App from './App'
import Overlay from './Overlay'

const isOverlay = window.location.pathname.startsWith('/overlay')

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <ThemeProvider theme={md2Theme}>
      {isOverlay ? (
        <Overlay />
      ) : (
        <>
          <CssBaseline />
          <App />
        </>
      )}
    </ThemeProvider>
  </StrictMode>,
)
