import { useEffect, useState } from 'react'

// Page-level feedback ("Mark recorded.", "that email is already registered").
// It shows at the bottom of the screen, so it is seen wherever the page is
// scrolled: on a phone the button pressed is often far below the page title.
// Errors stay longer than confirmations and can be dismissed.

const listeners = new Set()
let nextId = 1

function push(kind, text) {
  const item = { id: nextId++, kind, text: String(text ?? '') }
  listeners.forEach((l) => l(item))
}

export const toast = {
  ok: (text) => push('ok', text),
  fail: (text) => push('error', text),
}

export function Toaster() {
  const [items, setItems] = useState([])

  useEffect(() => {
    const timers = new Set()
    const on = (item) => {
      setItems((xs) => [...xs.slice(-2), item])
      const t = setTimeout(() => {
        timers.delete(t)
        setItems((xs) => xs.filter((x) => x.id !== item.id))
      }, item.kind === 'error' ? 9000 : 4500)
      timers.add(t)
    }
    listeners.add(on)
    return () => {
      listeners.delete(on)
      timers.forEach(clearTimeout)
    }
  }, [])

  const dismiss = (id) => setItems((xs) => xs.filter((x) => x.id !== id))

  return (
    <div className="toasts" aria-live="polite">
      {items.map((t) => (
        <div key={t.id} className={`toast ${t.kind}`} role={t.kind === 'error' ? 'alert' : 'status'}>
          <span className="toast-text">{t.text}</span>
          <button type="button" className="toast-close" aria-label="Close notification" onClick={() => dismiss(t.id)}>×</button>
        </div>
      ))}
    </div>
  )
}
