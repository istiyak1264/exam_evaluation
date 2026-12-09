import { currentLang } from './i18n'

// Thin API client: attaches the access token and refreshes once on 401.
//
// The access token lives only in this module's memory: it is never written to
// localStorage, where any script on the page (an XSS payload included) could
// read it. The refresh token never reaches JavaScript at all: the server keeps
// it in an HttpOnly cookie that only /api/auth receives. localStorage holds
// just a "signed in" flag, which tells a reloaded page to try a refresh and
// lets other tabs follow sign-in and sign-out.

const SESSION = 'see.session'
// Keys of the old scheme, which kept both tokens in localStorage.
for (const k of ['see.access', 'see.refresh']) {
  try { localStorage.removeItem(k) } catch { /* private mode */ }
}

let accessToken = null

function hasSession() {
  try { return localStorage.getItem(SESSION) !== null } catch { return accessToken !== null }
}

export const tokens = {
  get access() {
    return accessToken
  },
  get session() {
    return hasSession()
  },
  set(access) {
    accessToken = access
    try { localStorage.setItem(SESSION, '1') } catch { /* private mode */ }
  },
  // reason 'expired' tells the app the session ended on its own, not by sign-out.
  clear(reason = 'signout') {
    const had = hasSession() || accessToken !== null
    accessToken = null
    try { localStorage.removeItem(SESSION) } catch { /* private mode */ }
    if (had) window.dispatchEvent(new CustomEvent('auth:cleared', { detail: { reason } }))
  },
  // Another tab signed out: forget this tab's token without a second event.
  forget() {
    accessToken = null
  },
}

// Key the auth provider watches for sign-in and sign-out in other tabs.
export const SESSION_KEY = SESSION

export class ApiError extends Error {
  constructor(status, message) {
    super(message)
    this.status = status
  }
}

let refreshing = null

const postRefresh = () =>
  fetch('/api/auth/refresh', { method: 'POST', credentials: 'same-origin' })

async function refreshOnce() {
  if (!refreshing) {
    refreshing = (async () => {
      if (!hasSession()) return false
      let res = await postRefresh()
      if (!res.ok && hasSession()) {
        // Another tab may have used the shared cookie a moment ago; the
        // browser now holds the new one, so try once more with it.
        await new Promise((r) => setTimeout(r, 400))
        res = await postRefresh()
      }
      if (!res.ok) {
        tokens.clear('expired')
        return false
      }
      const body = await res.json()
      tokens.set(body.access_token)
      return true
    })().finally(() => {
      setTimeout(() => {
        refreshing = null
      }, 50)
    })
  }
  return refreshing
}

async function request(method, path, body, retry = true) {
  // A reloaded page has a session but no access token in memory yet: get one
  // first instead of sending a call that is bound to come back 401.
  if (!accessToken && hasSession() && !path.startsWith('/api/auth/login')) await refreshOnce()
  const headers = {}
  const access = tokens.access
  if (access) headers.Authorization = `Bearer ${access}`
  let payload
  if (body instanceof FormData) {
    payload = body
  } else if (body !== undefined) {
    headers['Content-Type'] = 'application/json'
    payload = JSON.stringify(body)
  }
  const res = await fetch(path, { method, headers, body: payload })
  if (res.status === 401 && retry && hasSession()) {
    if (await refreshOnce()) return request(method, path, body, false)
    tokens.clear('expired')
  }
  if (!res.ok) {
    let msg = res.statusText
    try {
      const b = await res.json()
      if (b?.error) msg = b.error
    } catch {
      /* non-JSON error */
    }
    throw new ApiError(res.status, msg)
  }
  if (res.status === 204) return undefined
  const ct = res.headers.get('Content-Type') ?? ''
  if (!ct.includes('application/json')) return await res.text()
  return await res.json()
}

export const api = {
  login: (email, password) => request('POST', '/api/auth/login', { email, password }),
  logout: () => request('POST', '/api/auth/logout'),
  me: () => request('GET', '/api/auth/me'),
  // A password change ends every session; the server sends this one new tokens.
  changePassword: async (current_password, new_password) => {
    const body = await request('POST', '/api/auth/password', { current_password, new_password })
    if (body?.access_token) tokens.set(body.access_token)
    return body
  },

  sessions: () => request('GET', '/api/sessions'),
  createSession: (name) => request('POST', '/api/sessions', { name }),
  setSessionActive: (id, is_active) => request('PATCH', `/api/sessions/${id}`, { is_active }),
  deleteSession: (id) => request('DELETE', `/api/sessions/${id}`),

  students: (q = '', session_id = '') =>
    request('GET', `/api/students?${query({ q, session_id })}`),
  createStudent: (student) => request('POST', '/api/students', student),
  linkStudentUser: (id, user_id) => request('POST', `/api/students/${id}/link-user`, { user_id }),
  deleteStudent: (id) => request('DELETE', `/api/students/${id}`),

  courseCatalog: () => request('GET', '/api/course-catalog'),
  courses: (session_id = '') => request('GET', `/api/courses?${query({ session_id })}`),
  createCourse: (course) => request('POST', '/api/courses', course),
  deleteCourse: (id) => request('DELETE', `/api/courses/${id}`),

  users: (role = '', q = '') => request('GET', `/api/users?${query({ role, q })}`),
  createUser: (user) => request('POST', '/api/users', user),
  patchUser: (id, patch) => request('PATCH', `/api/users/${id}`, patch),
  deleteUser: (id) => request('DELETE', `/api/users/${id}`),

  scripts: (params = {}) => request('GET', `/api/scripts?${query(params)}`),
  script: (id) => request('GET', `/api/scripts/${id}`),
  registerScript: (form) => request('POST', '/api/scripts', form),
  assign: (id, first, second) =>
    request('POST', `/api/scripts/${id}/assign`, { first_evaluator_id: first, second_evaluator_id: second }),
  assignThird: (id, evaluator_id) => request('POST', `/api/scripts/${id}/assign-third`, { evaluator_id }),
  pdfToken: (id) => request('POST', `/api/scripts/${id}/pdf-token`),
  mark: (id, score, comment) => request('POST', `/api/scripts/${id}/marks`, { score, comment }),
  queue: (status = '') => request('GET', `/api/queue?${query({ status })}`),
  override: (id, score, note) => request('POST', `/api/scripts/${id}/override`, { score, note }),

  results: (params) => request('GET', `/api/results?${query(params)}`),
  myResults: () => request('GET', '/api/results/mine'),


  setCourseTeacher: (id, instructor_id) => request('PATCH', `/api/courses/${id}`, { instructor_id }),

  // Class tests
  classTests: (course_id = '') => request('GET', `/api/class-tests?${query({ course_id })}`),
  teachingCourses: () => request('GET', '/api/class-tests/courses'),
  classTest: (id) => request('GET', `/api/class-tests/${id}`),
  createClassTest: (form) => request('POST', '/api/class-tests', form),
  patchClassTest: (id, patch) => request('PATCH', `/api/class-tests/${id}`, patch),
  deleteClassTest: (id) => request('DELETE', `/api/class-tests/${id}`),
  setQuestionFile: (id, form) => request('POST', `/api/class-tests/${id}/question`, form),
  deleteQuestionFile: (id) => request('DELETE', `/api/class-tests/${id}/question`),
  questionFileToken: (id) => request('POST', `/api/class-tests/${id}/question-token`),
  submitAnswer: (id, form) => request('POST', `/api/class-tests/${id}/submissions`, form),
  aiEvaluateTest: (id, all = false) => request('POST', `/api/class-tests/${id}/ai-evaluate`, { all }),
  aiEvaluateSubmission: (id) => request('POST', `/api/class-submissions/${id}/ai-evaluate`),
  gradeSubmission: (id, body) => request('POST', `/api/class-submissions/${id}/grade`, body),
  answerFileToken: (id) => request('POST', `/api/class-submissions/${id}/file-token`),

  stats: () => request('GET', '/api/admin/stats'),
  clearAudit: (password) => request('DELETE', '/api/admin/audit', { password }),
  audit: (entity = '', entity_id = '') => request('GET', `/api/admin/audit?${query({ entity, entity_id })}`),
}

// download fetches a file with the access token (a plain <a href> cannot send
// the Authorization header) and hands it to the browser as a download.
export async function download(path, filename) {
  if (!accessToken && hasSession()) await refreshOnce()
  const send = () => fetch(path, { headers: tokens.access ? { Authorization: `Bearer ${tokens.access}` } : {} })
  let res = await send()
  if (res.status === 401 && hasSession() && (await refreshOnce())) res = await send()
  if (!res.ok) {
    let msg = res.statusText
    try { msg = (await res.json())?.error ?? msg } catch { /* non-JSON */ }
    throw new ApiError(res.status, msg)
  }
  const url = URL.createObjectURL(await res.blob())
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  document.body.appendChild(a)
  a.click()
  a.remove()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}

export const query = (params) =>
  new URLSearchParams(Object.entries(params).filter(([, v]) => v !== '' && v !== undefined && v !== null)).toString()

export function money(n) {
  return n === null || n === undefined ? '—' : n.toFixed(2)
}

// Dates are always shown in Bangladesh time (Asia/Dhaka), in the interface
// language: "13 Nov 2026, 14:02" or "১৩ নভেম্বর, ২০২৬ ১৪:০২".
// when is for pages; whenBST, with seconds, is for the audit trail.
const formats = {}
function fmt(kind) {
  const lang = currentLang()
  const key = kind + lang
  if (!formats[key]) {
    const opts = kind === 'readable'
      ? { day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit' }
      : { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit' }
    formats[key] = new Intl.DateTimeFormat(lang === 'bn' ? 'bn-BD' : 'en-GB', { timeZone: 'Asia/Dhaka', hour12: false, ...opts })
  }
  return formats[key]
}

function valid(iso) {
  if (!iso) return null
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? null : d
}

export function when(iso) {
  const d = valid(iso)
  return d ? fmt('readable').format(d) : '—'
}

export function whenBST(iso) {
  const d = valid(iso)
  if (!d) return '—'
  return currentLang() === 'bn' ? fmt('bst').format(d) : `${fmt('bst').format(d)} BST`
}
