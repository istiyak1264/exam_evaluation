import { useState } from 'react'
import { Link } from 'react-router-dom'
import { api, money, when } from '../api'
import { useAuth } from '../auth'
import { Badge, Empty, Loading, Note, StudentError, useFetch } from '../components/ui'

const blank = { course_id: '', title: '', total_marks: '20', due_at: '', instructions: '', question_text: '', model_answer: '' }

function CreateTest({ courses, onCreated }) {
  const [form, setForm] = useState(blank)
  const [file, setFile] = useState(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState(null)
  const set = (k) => (e) => setForm({ ...form, [k]: e.target.value })

  async function submit(e) {
    e.preventDefault()
    setError(null)
    if (!form.question_text.trim() && !file) { setError('Type the question or upload the question paper.'); return }
    const fd = new FormData()
    for (const [k, v] of Object.entries(form)) if (v !== '') fd.append(k, v)
    if (file) fd.append('file', file)
    setBusy(true)
    try {
      const t = await api.createClassTest(fd)
      setForm({ ...blank, course_id: form.course_id })
      setFile(null)
      e.target.reset()
      onCreated(t)
    } catch (err) {
      setError(err.message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <form className="card stack" onSubmit={submit}>
      <h2>Set a class test</h2>
      {error && <Note kind="danger">{error}</Note>}
      <div className="row-fields">
        <div className="field">
          <label htmlFor="ct-course">Course</label>
          <select id="ct-course" required value={form.course_id} onChange={set('course_id')}>
            <option value="">Select a course…</option>
            {courses.map((c) => <option key={c.id} value={c.id}>{c.code} — {c.title} ({c.session})</option>)}
          </select>
        </div>
        <div className="field">
          <label htmlFor="ct-title">Title</label>
          <input id="ct-title" required maxLength={200} value={form.title} onChange={set('title')} placeholder="e.g. Class test 1 — Parsing" />
        </div>
      </div>
      <div className="row-fields">
        <div className="field">
          <label htmlFor="ct-total">Total marks</label>
          <input id="ct-total" type="number" min="0.5" max="1000" step="0.5" required value={form.total_marks} onChange={set('total_marks')} />
        </div>
        <div className="field">
          <label htmlFor="ct-due">Answers due (BST, optional)</label>
          <input id="ct-due" type="datetime-local" value={form.due_at} onChange={set('due_at')} />
        </div>
      </div>
      <div className="field field-wide">
        <label htmlFor="ct-instr">Instructions to students (optional)</label>
        <textarea id="ct-instr" rows={2} value={form.instructions} onChange={set('instructions')} placeholder="Answer all questions. Show your working." />
      </div>
      <div className="field field-wide">
        <label htmlFor="ct-q">Question</label>
        <span className="hint">Type it here, upload the question paper below, or both.</span>
        <textarea id="ct-q" rows={6} value={form.question_text} onChange={set('question_text')} />
      </div>
      <div className="field">
        <label htmlFor="ct-file">Question paper (PDF or image, optional)</label>
        <input id="ct-file" type="file" accept="application/pdf,image/png,image/jpeg,image/webp,image/gif" onChange={(e) => setFile(e.target.files?.[0] ?? null)} />
      </div>
      <div className="field field-wide">
        <label htmlFor="ct-model">Model answer or marking scheme (optional, never shown to students)</label>
        <span className="hint">The AI marks against this. Give marks per part where you can, e.g. “(a) 4 marks: …”.</span>
        <textarea id="ct-model" rows={5} value={form.model_answer} onChange={set('model_answer')} />
      </div>
      <div className="row">
        <button className="btn primary" disabled={busy}>{busy ? 'Saving…' : 'Save as draft'}</button>
        <span className="hint">Students see the test once you open it.</span>
      </div>
    </form>
  )
}

function TeacherView() {
  const tests = useFetch(() => api.classTests(), [])
  const courses = useFetch(() => api.teachingCourses(), [])
  const [msg, setMsg] = useState(null)
  const list = courses.data?.courses ?? []

  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <h1>Class tests</h1>
          <p>{courses.data && !courses.data.ai_enabled
            ? 'Set short tests for the courses you teach. AI marking is switched off on this server, so you mark the answers yourself and publish the results when ready.'
            : 'Set short tests for the courses you teach. Answers are marked by AI as they arrive; you review, change or confirm every mark before publishing.'}</p>
        </div>
      </div>

      {msg && <Note kind="info">{msg}</Note>}
      {courses.data && list.length === 0 && (
        <Note>You are not the teacher of any course yet. The administrator appoints course teachers under Sessions &amp; courses.</Note>
      )}
      {list.length > 0 && (
        <CreateTest courses={list} onCreated={(t) => { setMsg(<>Draft “{t.title}” saved. <Link to={`/class-tests/${t.id}`}>Open it</Link> to review and publish it to students.</>); tests.reload() }} />
      )}

      {tests.error && <Note kind="danger">{tests.error}</Note>}
      {tests.loading && <Loading />}
      {tests.data && tests.data.tests.length === 0 && <Empty>No class tests yet.</Empty>}
      {tests.data && tests.data.tests.length > 0 && (
        <div className="card">
          <div className="table-scroll"><table>
            <thead><tr><th>Test</th><th>Course</th><th>Status</th><th>Due</th><th>Answers</th><th>Marked</th><th>Results</th><th /></tr></thead>
            <tbody>
              {tests.data.tests.map((t) => (
                <tr key={t.id}>
                  <td>{t.title}<div className="hint">{`out of ${money(t.total_marks)}`}</div></td>
                  <td>{t.course_code}<div className="hint">{t.session}</div></td>
                  <td><Badge status={t.status} /></td>
                  <td className="hint">{t.due_at ? when(t.due_at) : '—'}</td>
                  <td className="mono">{t.submission_count}</td>
                  <td className="mono">{t.evaluated_count}</td>
                  <td>{t.results_published ? <span className="badge ok">published</span> : <span className="hint">withheld</span>}</td>
                  <td><Link className="btn sm" to={`/class-tests/${t.id}`}>Open</Link></td>
                </tr>
              ))}
            </tbody>
          </table></div>
        </div>
      )}
    </div>
  )
}

function StudentView() {
  const { data, error, loading } = useFetch(() => api.classTests(), [])
  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <h1>Class tests</h1>
          <p>Tests set by your course teachers. Open one to read the question and submit your answer before it closes.</p>
        </div>
      </div>
      {error && <StudentError error={error} />}
      {loading && <Loading />}
      {data && data.tests.length === 0 && <Empty>No class tests for your courses yet.</Empty>}
      {data && data.tests.map((t) => {
        const sub = t.my_submission
        return (
          <div className="card spread" key={t.id}>
            <div>
              <span className="caption">{t.course_code} · {t.course_title}</span>
              <h2 style={{ margin: 0 }}>{t.title}</h2>
              <div className="hint">
                {`Out of ${money(t.total_marks)}`}{t.due_at && <> · <span>{`due ${when(t.due_at)}`}</span></>}
              </div>
            </div>
            <div className="row">
              <Badge status={t.status} />
              {sub?.final_score !== undefined && sub?.final_score !== null
                ? <strong className="mono">{money(sub.final_score)} / {money(t.total_marks)}</strong>
                : sub ? <span className="badge info">answer submitted</span>
                  : t.status === 'OPEN' ? <span className="badge warn">not answered</span> : <span className="hint">no answer</span>}
              <Link className="btn sm" to={`/class-tests/${t.id}`}>Open</Link>
            </div>
          </div>
        )
      })}
    </div>
  )
}

export default function ClassTests() {
  const { user } = useAuth()
  return user?.role === 'STUDENT' ? <StudentView /> : <TeacherView />
}
