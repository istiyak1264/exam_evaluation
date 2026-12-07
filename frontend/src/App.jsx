import { useEffect } from 'react'
import { Navigate, NavLink, Route, Routes, useLocation } from 'react-router-dom'
import { useAuth } from './auth'
import { SkipLink } from './components/gov'
import { TopBar } from './a11y'
import { useLang } from './i18n'
import Login from './pages/Login'
import Dashboard from './pages/Dashboard'
import Scripts from './pages/Scripts'
import RegisterScript from './pages/RegisterScript'
import ScriptDetail from './pages/ScriptDetail'
import CoverSheet from './pages/CoverSheet'
import Queue from './pages/Queue'
import Search from './pages/Search'
import MyResults from './pages/MyResults'
import Challenges from './pages/Challenges'
import Users from './pages/Users'
import Catalog from './pages/Catalog'
import Audit from './pages/Audit'
import Account from './pages/Account'
import ClassTests from './pages/ClassTests'
import ClassTestDetail from './pages/ClassTestDetail'
import Directory from './pages/Directory'
import { Toaster } from './components/toast'
import { DEPARTMENT, EXAM_OFFICE, UNIVERSITY } from './institution'

const home = {
  ADMIN: '/dashboard',
  EVALUATOR: '/queue',
  STUDENT: '/me',
}

function Guard({ roles, children }) {
  const { user, loading } = useAuth()
  const loc = useLocation()
  if (loading) return <div className="main">Loading…</div>
  if (!user) return <Navigate to="/login" state={{ from: loc.pathname }} replace />
  if (!roles.includes(user.role)) return <Navigate to={home[user.role]} replace />
  return children
}

const links = [
  { to: '/dashboard', label: 'Dashboard', roles: ['ADMIN'] },
  { to: '/scripts', label: 'Scripts', roles: ['ADMIN'] },
  { to: '/scripts/new', label: 'Register script', roles: ['ADMIN'] },
  { to: '/queue', label: 'My marking', roles: ['EVALUATOR'] },
  { to: '/search', label: 'Find results', roles: ['ADMIN', 'EVALUATOR'] },
  { to: '/challenges', label: 'Challenges', roles: ['ADMIN'] },
  { to: '/me', label: 'My results', roles: ['STUDENT'] },
  { to: '/class-tests', label: 'Class tests', roles: ['ADMIN', 'EVALUATOR', 'STUDENT'] },
  { to: '/admin/users', label: 'People', roles: ['ADMIN'] },
  { to: '/admin/catalog', label: 'Sessions & courses', roles: ['ADMIN'] },
  { to: '/directory', label: 'Directory', roles: ['ADMIN', 'EVALUATOR', 'STUDENT'] },
  { to: '/admin/audit', label: 'Audit trail', roles: ['ADMIN'] },
]

function Layout({ children }) {
  const { user, signOut } = useAuth()
  const { pathname } = useLocation()
  const { lang } = useLang()

  // On phones the menu is one swipeable line: bring the current page's item into view.
  useEffect(() => {
    const active = document.querySelector('.navbar .navlink.active')
    const bar = active?.parentElement
    if (active && bar && bar.scrollWidth > bar.clientWidth) {
      bar.scrollLeft = active.offsetLeft - (bar.clientWidth - active.offsetWidth) / 2
    }
  }, [pathname])

  return (
    <div className="shell">
      <SkipLink />
      <TopBar />

      <header className="masthead">
        <div className="wrap">
          <img className="crest" src="/pust-logo.png" alt={`${UNIVERSITY.name} crest`} />
          <div className="identity" translate="no">
            <div className="org">{lang === 'bn' ? UNIVERSITY.nameBn : UNIVERSITY.name}</div>
            <div className="org-sub">{lang === 'bn' ? `${DEPARTMENT.nameBn} · ${UNIVERSITY.name}` : `${DEPARTMENT.name} · ${UNIVERSITY.nameBn}`}</div>
          </div>
          <div className="who">
            <span className="who-name">{user?.full_name}</span>
            <span className="who-role">{user?.role}</span>
            <NavLink to="/account" className="btn sm secondary">Account</NavLink>
            <button className="btn sm secondary" onClick={() => void signOut()}>Sign out</button>
          </div>
        </div>
      </header>

      <nav className="navbar" aria-label="Main navigation">
        <div className="wrap">
          {links.filter((l) => user && l.roles.includes(user.role)).map((l) => (
            <NavLink
              key={l.to}
              to={l.to}
              className={({ isActive }) => `navlink${isActive ? ' active' : ''}`}
              end={l.to === '/scripts'}
            >
              {l.label}
            </NavLink>
          ))}
        </div>
      </nav>

      <main className="main" id="main" tabIndex={-1}>
        <div className="wrap">{children}</div>
      </main>

      <footer className="footer">
        <div className="wrap footer-grid">
          <div>
            <h2>{`Department of ${DEPARTMENT.short}`}</h2>
            <ul className="footer-list">
              <li>{`Chairman: ${DEPARTMENT.chairman}`}</li>
              <li><a href={`mailto:${DEPARTMENT.email}`}>{DEPARTMENT.email}</a></li>
              <li className="nowrap">{DEPARTMENT.phone}</li>
              <li><NavLink to="/directory">Faculty &amp; staff directory</NavLink></li>
            </ul>
          </div>
          <div>
            <h2>Controller of Examinations</h2>
            <ul className="footer-list">
              <li><a href={`mailto:${EXAM_OFFICE.email}`}>{EXAM_OFFICE.email}</a></li>
              <li className="nowrap">{EXAM_OFFICE.phone}</li>
              <li><a href={EXAM_OFFICE.url} target="_blank" rel="noreferrer">Office page on pust.ac.bd</a></li>
            </ul>
          </div>
          <div>
            <h2>{UNIVERSITY.short}</h2>
            <ul className="footer-list">
              <li>{UNIVERSITY.location}</li>
              <li className="nowrap"><span>Phone</span> {UNIVERSITY.phone}</li>
              <li className="nowrap"><span>Fax</span> {UNIVERSITY.fax}</li>
              <li><a href={UNIVERSITY.website} target="_blank" rel="noreferrer">pust.ac.bd</a> · <span>{`Founded ${UNIVERSITY.founded}`}</span></li>
            </ul>
          </div>
        </div>
        <div className="wrap copyright">
          <span>{`© ${new Date().getFullYear()} ${DEPARTMENT.name}, ${UNIVERSITY.name}.`}</span>
        </div>
      </footer>
    </div>
  )
}

export default function App() {
  const { user, loading } = useAuth()
  useLang() // re-render the pages when the language changes (dates, numbers)
  return (
    <>
      <Toaster />
    <Routes>
      <Route path="/login" element={user && !loading ? <Navigate to={home[user.role]} replace /> : <Login />} />
      <Route
        path="*"
        element={
          <Guard roles={['ADMIN', 'EVALUATOR', 'STUDENT']}>
            <Layout>
              <Routes>
                <Route path="/" element={<Navigate to={user ? home[user.role] : '/login'} replace />} />
                <Route path="/dashboard" element={<Guard roles={['ADMIN']}><Dashboard /></Guard>} />
                <Route path="/scripts" element={<Guard roles={['ADMIN']}><Scripts /></Guard>} />
                <Route path="/scripts/new" element={<Guard roles={['ADMIN']}><RegisterScript /></Guard>} />
                <Route path="/scripts/cover" element={<Guard roles={['ADMIN']}><CoverSheet /></Guard>} />
                <Route path="/scripts/:id/cover" element={<Guard roles={['ADMIN']}><CoverSheet /></Guard>} />
                <Route path="/scripts/:id" element={<Guard roles={['ADMIN', 'EVALUATOR']}><ScriptDetail /></Guard>} />
                <Route path="/queue" element={<Guard roles={['EVALUATOR']}><Queue /></Guard>} />
                <Route path="/search" element={<Guard roles={['ADMIN', 'EVALUATOR']}><Search /></Guard>} />
                <Route path="/me" element={<Guard roles={['STUDENT']}><MyResults /></Guard>} />
                <Route path="/challenges" element={<Guard roles={['ADMIN']}><Challenges /></Guard>} />
                <Route path="/admin/users" element={<Guard roles={['ADMIN']}><Users /></Guard>} />
                <Route path="/admin/catalog" element={<Guard roles={['ADMIN']}><Catalog /></Guard>} />
                <Route path="/admin/audit" element={<Guard roles={['ADMIN']}><Audit /></Guard>} />
                <Route path="/class-tests" element={<ClassTests />} />
                <Route path="/class-tests/:id" element={<ClassTestDetail />} />
                <Route path="/account" element={<Account />} />
                <Route path="/directory" element={<Directory />} />
                <Route path="*" element={<Navigate to={user ? home[user.role] : '/login'} replace />} />
              </Routes>
            </Layout>
          </Guard>
        }
      />
    </Routes>
    </>
  )
}
