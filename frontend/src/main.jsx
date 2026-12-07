import React from 'react'
import ReactDOM from 'react-dom/client'
import { BrowserRouter } from 'react-router-dom'
import App from './App'
import { AuthProvider } from './auth'
import { LangProvider } from './i18n'
import { A11yProvider } from './a11y'
import './styles.css'

ReactDOM.createRoot(document.getElementById('root')).render(
  <React.StrictMode>
    <BrowserRouter>
      <LangProvider>
        <A11yProvider>
          <AuthProvider>
            <App />
          </AuthProvider>
        </A11yProvider>
      </LangProvider>
    </BrowserRouter>
  </React.StrictMode>,
)
