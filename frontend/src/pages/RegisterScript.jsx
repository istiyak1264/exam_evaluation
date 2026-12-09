import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { api } from '../api'
import { Note } from '../components/ui'

export default function RegisterScript() {
  const [sessions, setSessions] = useState([])
  const [sessionId, setSessionId] = useState('')
  const [courses, setCourses] = useState([])
  const [courseId, setCourseId] = useState('')
  const [term, setTerm] = useState('')
  const [students, setStudents] = useState([])
  const [studentId, setStudentId] = useState('')
  const [code, setCode] = useState('')
  const [file, setFile] = useState(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState(null)
  const [done, setDone] = useState(null)
  // bumped after a registration so the file input is emptied too
  const [fileKey, setFileKey] = useState(0)
  // student id → cover code of the script they already have for the chosen
  // course. A student has one script per course, and one in each course.
  const [registered, setRegistered] = useState(new Map())

  useEffect(() => {
    api.sessions().then((r) => {
      setSessions(r.sessions)
      // Start on the open session, or the first one listed, so the course and
      // student pickers are never stuck empty for want of a session choice.
      const pick = r.sessions.find((s) => s.is_active) ?? r.sessions[0]
      if (pick) setSessionId(pick.id)
    }).catch((e) => setError(e.message))
  }, [])

  useEffect(() => {
    if (!sessionId) return
    api.courses(sessionId).then((r) => setCourses(r.courses)).catch(() => setCourses([]))
  }, [sessionId])

  useEffect(() => {
    if (!courseId) { setRegistered(new Map()); return }
    let alive = true
    api.scripts({ course_id: courseId, limit: 500 })
      .then((r) => { if (alive) setRegistered(new Map(r.scripts.map((sc) => [sc.student_id, sc.script_code]))) })
      .catch(() => { if (alive) setRegistered(new Map()) })
    return () => { alive = false }
  }, [courseId, done])

  useEffect(() => {
    const t = setTimeout(() => {
      api.students(term, sessionId).then((r) => setStudents(r.students.slice(0, 25))).catch(() => setStudents([]))
    }, 220)
    return () => clearTimeout(t)
  }, [term, sessionId])

  async function submit(e) {
    e.preventDefault()
    setError(null)
    if (!courseId) { setError('Choose the course this script belongs to.'); return }
    if (!studentId) { setError('Choose the student who wrote this script.'); return }
    if (registered.has(studentId)) {
      setError(`This student already has a script for this course (code ${registered.get(studentId)}). Pick another course to register their next script.`)
      return
    }
    if (!file) { setError('Attach the scanned PDF, with the student identity already removed.'); return }
    const form = new FormData()
    form.append('course_id', courseId)
    form.append('student_id', studentId)
    if (code.trim()) form.append('script_code', code.trim())
    form.append('file', file)
    setBusy(true)
    setDone(null)
    try {
      const res = await api.registerScript(form)
      setDone({ id: res.script.id, code: res.script_code })
      setFile(null)
      setFileKey((k) => k + 1)
      window.scrollTo({ top: 0, behavior: 'smooth' })
      setCode('')
      setStudentId('')
    } catch (err) {
      setError((err).message)
    } finally {
      setBusy(false)
    }
  }

  const student = students.find((s) => s.id === studentId)

  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <h1>Register a script</h1>
        </div>
        <div className="row">
          <Link className="btn" to="/scripts/cover">Blank cover page</Link>
          <Link className="btn" to="/scripts">Back to scripts</Link>
        </div>
      </div>

      {done && (
        <Note kind="info">
          Registered. Cover-sheet code <strong className="mono">{done.code}</strong> — write this on the script bundle.{' '}
          <Link to={`/scripts/${done.id}/cover`}>Print the cover page</Link>{' · '}
          <Link to={`/scripts/${done.id}`}>Open the script</Link>
        </Note>
      )}
      {error && <Note kind="danger">{error}</Note>}

      <form className="card stack" onSubmit={submit}>
        <div className="row-fields">
          <div className="field">
            <label>Academic session</label>
            <select value={sessionId} onChange={(e) => { setSessionId(e.target.value); setCourseId(''); setStudentId('') }}>
              {sessions.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
            </select>
          </div>
          <div className="field">
            <label>Course</label>
            <select value={courseId} onChange={(e) => { setCourseId(e.target.value); setError(null) }} disabled={courses.length === 0}>
              <option value="">{courses.length === 0 ? 'No courses in this session' : 'Select a course…'}</option>
              {courses.map((c) => <option key={c.id} value={c.id}>{c.code} — {c.title}</option>)}
            </select>
            {courses.length === 0 && sessionId && (
              <span className="hint">Add a course first under <Link to="/admin/catalog">Sessions &amp; courses</Link>.</span>
            )}
          </div>
        </div>

        <div className="field">
          <label>Student (search by name or matriculation number)</label>
          <input value={term} onChange={(e) => setTerm(e.target.value)} placeholder="Student name or ID, e.g. 210101" />
          <select value={studentId} onChange={(e) => setStudentId(e.target.value)} size={5}>
            <option value="" disabled>Pick a student from the list</option>
            {students.map((s) => (
              <option key={s.id} value={s.id} disabled={registered.has(s.id)}>
                {s.full_name} — {s.student_no}{s.session ? ` (${s.session})` : ''}
                {registered.has(s.id) ? ` · already registered for this course (${registered.get(s.id)})` : ''}
              </option>
            ))}
          </select>
          {students.length === 0 && (
            <span className="hint">No students in this session yet — add them under <Link to="/admin/catalog">Sessions &amp; courses</Link>.</span>
          )}
          {student && <span className="hint">Selected: {student.full_name} · {student.student_no}</span>}
        </div>

        <div className="field-row">
          <div className="field">
            <label htmlFor="pdf">PDF scan</label>
            <input key={fileKey} id="pdf" type="file" accept="application/pdf" onChange={(e) => setFile(e.target.files?.[0] ?? null)} />
            <span className="hint">Exactly 5 pages, max 25 MB. The coded cover page is added in front automatically.</span>
          </div>
          <div className="field">
            <label htmlFor="code">Cover-sheet code (optional)</label>
            <input id="code" value={code} onChange={(e) => setCode(e.target.value)} placeholder="auto-generated if left blank" />
            <span className="hint">Printed on the cover sheet; leave blank to auto-generate.</span>
          </div>
        </div>

        <div className="row">
          <button className="btn primary" disabled={busy}>{busy ? 'Uploading…' : 'Register script'}</button>
          <span className="hint">One script per student in each course: a student in several courses gets one script for each.</span>
        </div>
      </form>
    </div>
  )
}
