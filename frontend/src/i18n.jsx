import { createContext, useCallback, useContext, useEffect, useState } from 'react'
import { bn, bnDigits, bnPatterns } from './i18n-bn'

// English / Bangla interface.
//
// The interface is written in English. In Bangla mode a translator replaces
// every piece of interface text (text, placeholders, labels, tooltips) whose
// English wording is in the dictionary in i18n-bn.js, and puts it back when
// the user switches to English. Text that is not in the dictionary stays as it
// is: names, course titles, codes, marks, answers and anything a user typed.
// Mark an element translate="no" (or class "mono") to keep it untouched.

const KEY = 'see.lang'
export const LANGS = ['en', 'bn']

function stored() {
  try {
    const v = localStorage.getItem(KEY)
    return LANGS.includes(v) ? v : 'en'
  } catch {
    return 'en'
  }
}

// The current language, readable outside React (date formatting in api.js).
let current = stored()
export const currentLang = () => current

export { bnDigits }

// lookup returns the Bangla for one piece of English interface text, or null.
function lookup(text) {
  const key = text.replace(/\s+/g, ' ')
  if (Object.prototype.hasOwnProperty.call(bn, key)) return bn[key]
  for (const [re, fn] of bnPatterns) {
    const m = key.match(re)
    if (m) return fn(...m.slice(1))
  }
  return null
}

// t: translate a string in code ("t('Sign out')"); English when in English.
export function t(text) {
  if (current !== 'bn' || !text) return text
  return lookup(text) ?? text
}

// ask: a confirmation dialog in the interface language (the DOM translator
// cannot reach the browser's own dialogs).
export const ask = (text) => window.confirm(t(text))

// ---------------------------------------------------------------------------
// DOM translator

const ATTRS = ['placeholder', 'aria-label', 'title', 'alt']
const SKIP = 'script, style, textarea, code, pre, [translate="no"], .mono'
const textRec = new WeakMap() // text node -> { en, bn }
const attrRec = new WeakMap() // element -> { [attr]: { en, bn } }
let observer = null

function skipped(el) {
  return !el || !!el.closest(SKIP)
}

// a text box's contents are the user's, but its placeholder and label are not
const SKIP_ATTRS = '[translate="no"], .mono'
function attrsSkipped(el) {
  return !el || !!el.closest(SKIP_ATTRS)
}

// keep the spaces around a piece of text: "Due " + date
function translateValue(value) {
  const m = value.match(/^(\s*)([\s\S]*?)(\s*)$/)
  if (!m[2] || !/[A-Za-z]/.test(m[2])) return null
  const hit = lookup(m[2])
  return hit == null ? null : m[1] + hit + m[3]
}

function doText(node) {
  const rec = textRec.get(node)
  if (rec && node.data === rec.bn) return // already ours
  if (skipped(node.parentElement)) return
  const out = translateValue(node.data)
  if (out == null) { textRec.delete(node); return }
  textRec.set(node, { en: node.data, bn: out })
  node.data = out
}

function doAttrs(el) {
  if (attrsSkipped(el)) return
  let recs = attrRec.get(el)
  for (const a of ATTRS) {
    const v = el.getAttribute(a)
    if (v == null) continue
    if (recs?.[a] && v === recs[a].bn) continue
    const out = translateValue(v)
    if (out == null) continue
    recs = recs ?? {}
    recs[a] = { en: v, bn: out }
    attrRec.set(el, recs)
    el.setAttribute(a, out)
  }
}

function walk(root) {
  if (root.nodeType === Node.TEXT_NODE) { doText(root); return }
  if (root.nodeType !== Node.ELEMENT_NODE) return
  doAttrs(root)
  if (skipped(root) && root.matches(SKIP)) return
  const it = document.createTreeWalker(root, NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT)
  for (let n = it.nextNode(); n; n = it.nextNode()) {
    if (n.nodeType === Node.TEXT_NODE) doText(n)
    else doAttrs(n)
  }
}

function startTranslating() {
  if (observer) return
  walk(document.body)
  observer = new MutationObserver((list) => {
    for (const m of list) {
      if (m.type === 'characterData') doText(m.target)
      else if (m.type === 'attributes') doAttrs(m.target)
      else m.addedNodes.forEach(walk)
    }
  })
  observer.observe(document.body, {
    subtree: true, childList: true, characterData: true, attributes: true, attributeFilter: ATTRS,
  })
}

function stopTranslating() {
  observer?.disconnect()
  observer = null
  const it = document.createTreeWalker(document.body, NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT)
  for (let n = it.nextNode(); n; n = it.nextNode()) {
    if (n.nodeType === Node.TEXT_NODE) {
      const rec = textRec.get(n)
      if (rec && n.data === rec.bn) n.data = rec.en
      textRec.delete(n)
    } else {
      const recs = attrRec.get(n)
      if (!recs) continue
      for (const [a, r] of Object.entries(recs)) if (n.getAttribute(a) === r.bn) n.setAttribute(a, r.en)
      attrRec.delete(n)
    }
  }
}

const TITLE = { en: 'Script Evaluation System · CSE, PUST', bn: 'উত্তরপত্র মূল্যায়ন ব্যবস্থা · সিএসই, পাবিপ্রবি' }

// applyLang sets the page language (screen readers switch voice on it).
export function applyLang(lang) {
  current = lang
  document.documentElement.lang = lang
  document.title = TITLE[lang]
  if (lang === 'bn') startTranslating()
  else stopTranslating()
}

// ---------------------------------------------------------------------------

const LangContext = createContext({ lang: 'en', setLang: () => {} })

export function LangProvider({ children }) {
  const [lang, setLangState] = useState(current)

  // after the first render, so the page exists to translate
  useEffect(() => { applyLang(lang) }, [lang])

  const setLang = useCallback((l) => {
    if (!LANGS.includes(l)) return
    try { localStorage.setItem(KEY, l) } catch { /* private mode */ }
    current = l // before the re-render, so dates format in the new language
    setLangState(l)
  }, [])

  // another tab switched language
  useEffect(() => {
    const on = (e) => {
      if (e.key === KEY && LANGS.includes(e.newValue)) { current = e.newValue; setLangState(e.newValue) }
    }
    window.addEventListener('storage', on)
    return () => window.removeEventListener('storage', on)
  }, [])

  return <LangContext.Provider value={{ lang, setLang }}>{children}</LangContext.Provider>
}

export const useLang = () => useContext(LangContext)
