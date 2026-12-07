import { Link } from 'react-router-dom'
import { SkipLink } from './gov'
import { TopBar } from '../a11y'
import { useLang } from '../i18n'
import { DEPARTMENT, EXAM_OFFICE, UNIVERSITY } from '../institution'

export function AuthShell({ title, children }) {
  const { lang } = useLang()
  return (
    <div className="auth-page">
      <SkipLink />
      <TopBar />
      <div className="auth-sheet">
        <header className="auth-head">
          <img className="crest" src="/pust-logo.png" alt="" />
          <div className="auth-id" translate="no">
            <div className="org">{lang === 'bn' ? UNIVERSITY.nameBn : UNIVERSITY.name}</div>
            <div className="org-sub">{lang === 'bn' ? `${DEPARTMENT.nameBn} · ${EXAM_OFFICE.nameBn}` : `${DEPARTMENT.name} · ${EXAM_OFFICE.nameBn}`}</div>
          </div>
        </header>

        <div className="auth-rule" aria-hidden="true" />

        <main id="main" className="auth-main">
          <div className="auth-card">
            <img className="auth-mark" src="/pust-logo.png" alt="" aria-hidden="true" />
            <span className="auth-kicker">Official record access</span>
            <h1 className="auth-title">{title}</h1>
            {children}
          </div>
        </main>
      </div>
    </div>
  )
}

export function AuthLink({ to, children }) {
  return <Link to={to}>{children}</Link>
}
