import { createContext, useCallback, useContext, useEffect, useRef, useState } from 'react'
import { t, useLang } from './i18n'

// Accessibility tools, after the national portal (bangladesh.gov.bd): text
// size, monochrome, inverted colours, a large cursor, highlighted links and
// headings, a reading guide and stopped animations. Settings are kept per
// device and applied as classes on <html>; the rules are in styles.css.

const KEY = 'see.a11y'
const SIZES = [0.875, 1, 1.125, 1.25, 1.375, 1.5] // root text scale
const NORMAL = 1
const TOGGLES = ['mono', 'invert', 'cursor', 'links', 'headings', 'guide', 'still']
const DEFAULTS = { size: NORMAL, mono: false, invert: false, cursor: false, links: false, headings: false, guide: false, still: false }

function load() {
  try {
    const v = JSON.parse(localStorage.getItem(KEY) ?? '{}')
    const out = { ...DEFAULTS }
    if (Number.isInteger(v.size) && v.size >= 0 && v.size < SIZES.length) out.size = v.size
    for (const k of TOGGLES) out[k] = v[k] === true
    return out
  } catch {
    return { ...DEFAULTS }
  }
}

export function applyA11y(s) {
  const root = document.documentElement
  root.style.fontSize = s.size === NORMAL ? '' : `${16 * SIZES[s.size]}px`
  for (const k of TOGGLES) root.classList.toggle(`a11y-${k}`, s[k])
  root.classList.toggle('a11y-filter', s.mono || s.invert)
}

// applied before the first render, so a reload never flashes the defaults
applyA11y(load())

const A11yContext = createContext(null)

export function A11yProvider({ children }) {
  const [s, setS] = useState(load)

  useEffect(() => {
    applyA11y(s)
    try { localStorage.setItem(KEY, JSON.stringify(s)) } catch { /* private mode */ }
  }, [s])

  const toggle = useCallback((k) => setS((x) => ({ ...x, [k]: !x[k] })), [])
  const grow = useCallback((d) => setS((x) => ({ ...x, size: Math.min(SIZES.length - 1, Math.max(0, x.size + d)) })), [])
  const reset = useCallback(() => setS({ ...DEFAULTS }), [])

  return (
    <A11yContext.Provider value={{ s, toggle, grow, reset }}>
      {children}
      {s.guide && <ReadingGuide />}
    </A11yContext.Provider>
  )
}

const useA11y = () => useContext(A11yContext)

// A horizontal ruler that follows the pointer (or finger) to keep the line
// being read in view.
function ReadingGuide() {
  const ref = useRef(null)
  useEffect(() => {
    const move = (y) => { if (ref.current) ref.current.style.transform = `translateY(${y}px)` }
    const onPointer = (e) => move(e.clientY)
    const onTouch = (e) => { if (e.touches[0]) move(e.touches[0].clientY) }
    window.addEventListener('pointermove', onPointer, { passive: true })
    window.addEventListener('touchmove', onTouch, { passive: true })
    move(window.innerHeight / 3)
    return () => {
      window.removeEventListener('pointermove', onPointer)
      window.removeEventListener('touchmove', onTouch)
    }
  }, [])
  return <div ref={ref} className="reading-guide" aria-hidden="true" />
}

// ---------------------------------------------------------------------------

const ICONS = {
  mono: <path d="M12 3a9 9 0 1 0 0 18V3z" fill="currentColor" />,
  invert: <><circle cx="12" cy="12" r="8.5" fill="none" stroke="currentColor" strokeWidth="2" /><path d="M12 3.5a8.5 8.5 0 0 1 0 17z" fill="currentColor" /></>,
  cursor: <path d="M5 2.5v17l4.6-4.4 2.9 6.4 3-1.4-2.9-6.3h6.3z" fill="currentColor" />,
  links: <path d="M10 14a4.5 4.5 0 0 0 6.4 0l3-3a4.5 4.5 0 0 0-6.4-6.4l-1 1M14 10a4.5 4.5 0 0 0-6.4 0l-3 3a4.5 4.5 0 0 0 6.4 6.4l1-1" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" />,
  headings: <path d="M5 4v16M15 4v16M5 12h10M19 8v12" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" />,
  guide: <><path d="M3 9h18M3 15h18" stroke="currentColor" strokeWidth="2" /><rect x="2" y="10.5" width="20" height="3" fill="currentColor" opacity=".45" /></>,
  still: <><rect x="6" y="5" width="4" height="14" rx="1" fill="currentColor" /><rect x="14" y="5" width="4" height="14" rx="1" fill="currentColor" /></>,
}
const LABELS = {
  mono: 'Monochrome', invert: 'Invert colours', cursor: 'Large cursor', links: 'Highlight links',
  headings: 'Highlight headings', guide: 'Reading guide', still: 'Stop animations',
}

function Icon({ children }) {
  return <svg className="a11y-icon" viewBox="0 0 24 24" width="22" height="22" aria-hidden="true" focusable="false">{children}</svg>
}

export const A11Y_BUTTON_ID = 'a11y-button'

export function AccessibilityMenu() {
  const { s, toggle, grow, reset } = useA11y()
  useLang() // labels follow the language
  const [open, setOpen] = useState(false)
  const btn = useRef(null)
  const panel = useRef(null)

  // Esc closes and returns focus; a click outside closes
  useEffect(() => {
    if (!open) return
    panel.current?.querySelector('button')?.focus()
    const onKey = (e) => { if (e.key === 'Escape') { setOpen(false); btn.current?.focus() } }
    const onDown = (e) => {
      if (!panel.current?.contains(e.target) && !btn.current?.contains(e.target)) setOpen(false)
    }
    document.addEventListener('keydown', onKey)
    document.addEventListener('pointerdown', onDown)
    return () => {
      document.removeEventListener('keydown', onKey)
      document.removeEventListener('pointerdown', onDown)
    }
  }, [open])

  // the "Go to accessibility menu" skip link opens it
  useEffect(() => {
    const on = () => setOpen(true)
    window.addEventListener('a11y:open', on)
    return () => window.removeEventListener('a11y:open', on)
  }, [])

  const pct = Math.round(SIZES[s.size] * 100)

  return (
    <div className="a11y">
      <button
        ref={btn} id={A11Y_BUTTON_ID} type="button" className="topbar-btn"
        aria-expanded={open} aria-controls="a11y-panel" onClick={() => setOpen((o) => !o)}
      >
        <svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true" focusable="false">
          <circle cx="12" cy="4.2" r="2.2" fill="currentColor" />
          <path d="M4 7.5c2.6.8 5.3 1.2 8 1.2s5.4-.4 8-1.2M12 8.7v5.3m0 0-3.2 7.2M12 14l3.2 7.2" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" />
        </svg>
        <span>{t('Accessibility')}</span>
      </button>

      {open && (
        <div ref={panel} id="a11y-panel" className="a11y-panel" role="dialog" aria-label={t('Accessibility options')}>
          <div className="a11y-head">
            <h2>{t('Accessibility options')}</h2>
            <button type="button" className="a11y-x" aria-label={t('Close')} onClick={() => { setOpen(false); btn.current?.focus() }}>×</button>
          </div>

          <div className="a11y-size" role="group" aria-label={t('Text size')}>
            <button type="button" onClick={() => grow(-1)} disabled={s.size === 0} aria-label={t('Decrease text')}>
              <span aria-hidden="true">A−</span><small>{t('Decrease text')}</small>
            </button>
            <button type="button" onClick={() => grow(NORMAL - s.size)} disabled={s.size === NORMAL} aria-label={t('Normal text size')}>
              <span aria-hidden="true">A</span><small aria-live="polite">{t(`Text size ${pct}%`)}</small>
            </button>
            <button type="button" onClick={() => grow(1)} disabled={s.size === SIZES.length - 1} aria-label={t('Increase text')}>
              <span aria-hidden="true">A+</span><small>{t('Increase text')}</small>
            </button>
          </div>

          <div className="a11y-grid">
            {TOGGLES.map((k) => (
              <button key={k} type="button" aria-pressed={s[k]} onClick={() => toggle(k)}>
                <Icon>{ICONS[k]}</Icon>
                <span>{t(LABELS[k])}</span>
              </button>
            ))}
          </div>

          <button type="button" className="a11y-reset" onClick={reset}>{t('Reset all')}</button>

          <a className="a11y-sr" href="https://www.nvaccess.org/download/" target="_blank" rel="noreferrer">
            {t('Download a free screen reader (NVDA)')}
          </a>
          <p className="a11y-note">{t('Settings are saved on this device.')} {t('Keyboard: Tab moves between controls, Esc closes this menu.')}</p>
        </div>
      )}
    </div>
  )
}

export function LanguageSwitch() {
  const { lang, setLang } = useLang()
  return (
    <div className="lang-switch" role="group" aria-label={t('Language')} translate="no">
      <button type="button" lang="en" aria-pressed={lang === 'en'} onClick={() => setLang('en')}>English</button>
      <button type="button" lang="bn" aria-pressed={lang === 'bn'} onClick={() => setLang('bn')}>বাংলা</button>
    </div>
  )
}

// Today's date in Bangladesh, in the interface language.
function Today() {
  const { lang } = useLang()
  const [now, setNow] = useState(() => new Date())
  useEffect(() => {
    const id = setInterval(() => setNow(new Date()), 60_000)
    return () => clearInterval(id)
  }, [])
  const text = new Intl.DateTimeFormat(lang === 'bn' ? 'bn-BD' : 'en-GB', {
    timeZone: 'Asia/Dhaka', weekday: 'long', day: 'numeric', month: 'long', year: 'numeric',
  }).format(now)
  return <span className="topbar-date" translate="no">{text}</span>
}

// The thin bar above the masthead: date, language, accessibility.
export function TopBar() {
  return (
    <div className="topbar">
      <div className="wrap">
        <Today />
        <div className="topbar-tools">
          <LanguageSwitch />
          <AccessibilityMenu />
        </div>
      </div>
    </div>
  )
}
