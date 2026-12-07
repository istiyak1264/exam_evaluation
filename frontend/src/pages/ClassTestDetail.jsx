import { useEffect, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { api, money, whenBST } from '../api'
import { useAuth } from '../auth'
import { ClassFile } from '../components/ClassFile'
import { Breadcrumbs, Caption, SummaryList } from '../components/gov'
import { Badge, Loading, Note, useFetch } from '../components/ui'

// toBSTInput renders an ISO time as a datetime-local value in Bangladesh time,
// which is how the server reads a due date without an offset.
function toBSTInput(iso) {
  if (!iso) return ''
  const parts = Object.fromEntries(new Intl.DateTimeFormat('en-CA', {
    timeZone: 'Asia/Dhaka', year: 'numeric', month: '2-digit', day: '2-digit',
    hour: '2-digit', minute: '2-digit', hour12: false,
  }).formatToParts(new Date(iso)).map((p) => [p.type, p.value]))
  return `${parts.year}-${parts.month}-${parts.day}T${parts.hour === '24' ? '00' : parts.hour}:${parts.minute}`
}

function QuestionBlock({ test }) {
  const [showFile, setShowFile] = useState(false)
  return (
    <section className="card stack">
      <h2>Question</h2>
      {test.instructions && <Note kind="info"><p className="prewrap">{test.instructions}</p></Note>}
      {test.question_text && <div className="answer-box"><p className="prewrap">{test.question_text}</p></div>}
      {test.has_question_file && (
        <div className="stack">
          <button type="button" className="btn sm secondary" onClick={() => setShowFile((v) => !v)} style={{ alignSelf: 'flex-start' }}>
            {showFile ? 'Hide question paper' : 'View question paper'}
          </button>
          {showFile && <ClassFile mint={() => api.questionFileToken(test.id)} type={test.question_file_type} title="Question paper" />}
        </div>
      )}
    </section>
  )
}

// ---------- student ----------

function StudentTest({ data, reload }) {
  const t = data.test
  const sub = t.my_submission
  const [text, setText] = useState('')
  const [file, setFile] = useState(null)
  const [busy, setBusy] = useState(false)
  const [msg, setMsg] = useState(null)
  const [showMine, setShowMine] = useState(false)

  async function submit(e) {
    e.preventDefault()
    setMsg(null)
    if (!text.trim() && !file) { setMsg({ kind: 'danger', text: 'Type your answer or attach your answer script.' }); return }
    if (sub && !window.confirm('Replace your earlier answer with this one?')) return
    const fd = new FormData()
    if (text.trim()) fd.append('answer_text', text)
    if (file) fd.append('file', file)
    setBusy(true)
    try {
      await api.submitAnswer(t.id, fd)
      setText('')
      setFile(null)
      e.target.reset()
      setMsg({ kind: 'info', text: 'Answer submitted. Marks appear here once your teacher publishes them.' })
      reload()
    } catch (err) {
      setMsg({ kind: 'danger', text: err.message })
    } finally {
      setBusy(false)
    }
  }

  const published = t.results_published && sub?.final_score !== undefined && sub?.final_score !== null
  return (
    <>
      <QuestionBlock test={t} />

      {sub && (
        <section className="card stack">
          <h2>Your answer</h2>
          <p className="hint" style={{ margin: 0 }}>Submitted {whenBST(sub.submitted_at)}</p>
          {sub.answer_text && <div className="answer-box"><p className="prewrap">{sub.answer_text}</p></div>}
          {sub.has_answer_file && (
            <>
              <button type="button" className="btn sm secondary" style={{ alignSelf: 'flex-start' }} onClick={() => setShowMine((v) => !v)}>
                {showMine ? 'Hide attached script' : 'View attached script'}
              </button>
              {showMine && <ClassFile mint={() => api.answerFileToken(sub.id)} type={sub.answer_file_type} title="Your answer script" />}
            </>
          )}
          {published ? (
            <SummaryList rows={[
              { key: 'Marks', value: <span className="score-big">{money(sub.final_score)} / {money(t.total_marks)}</span> },
              ...(sub.teacher_feedback ? [{ key: 'Teacher feedback', value: <p className="prewrap">{sub.teacher_feedback}</p> }] : []),
              ...(sub.ai_feedback ? [{ key: sub.final_source === 'AI' ? 'Feedback' : 'Further feedback', value: <p className="prewrap">{sub.ai_feedback}</p> }] : []),
            ]} />
          ) : (
            <Note kind="info">{t.results_published ? 'Your answer has not been marked.' : 'Marks are withheld until your teacher publishes the results.'}</Note>
          )}
        </section>
      )}

      {data.can_submit ? (
        <form className="card stack" onSubmit={submit}>
          <h2>{sub ? 'Replace your answer' : 'Submit your answer'}</h2>
          {msg && <Note kind={msg.kind}>{msg.text}</Note>}
          <div className="field field-wide">
            <label htmlFor="ans-text">Typed answer</label>
            <textarea id="ans-text" rows={10} value={text} onChange={(e) => setText(e.target.value)} />
          </div>
          <div className="field">
            <label htmlFor="ans-file">Answer script (optional PDF or photo of your written answer)</label>
            <input id="ans-file" type="file" accept="application/pdf,image/png,image/jpeg,image/webp,image/gif" onChange={(e) => setFile(e.target.files?.[0] ?? null)} />
            <span className="hint">Write clearly; photos should be straight and well lit.</span>
          </div>
          <div className="row">
            <button className="btn primary" disabled={busy}>{busy ? 'Submitting…' : sub ? 'Replace answer' : 'Submit answer'}</button>
            {t.due_at && <span className="hint">Due {whenBST(t.due_at)}</span>}
          </div>
        </form>
      ) : (
        !sub && <Note>This test is no longer accepting answers.</Note>
      )}
      {!data.can_submit && msg && <Note kind={msg.kind}>{msg.text}</Note>}
    </>
  )
}

// ---------- teacher ----------

function EditTest({ test, onSaved }) {
  const [form, setForm] = useState({
    title: test.title, instructions: test.instructions ?? '', question_text: test.question_text ?? '',
    model_answer: test.model_answer ?? '', total_marks: String(test.total_marks), due_at: toBSTInput(test.due_at),
  })
  const [file, setFile] = useState(null)
  const [error, setError] = useState(null)
  const set = (k) => (e) => setForm({ ...form, [k]: e.target.value })

  async function save(e) {
    e.preventDefault()
    setError(null)
    try {
      await api.patchClassTest(test.id, { ...form, total_marks: Number(form.total_marks) })
      if (file) {
        const fd = new FormData()
        fd.append('file', file)
        await api.setQuestionFile(test.id, fd)
      }
      onSaved('Test updated.')
    } catch (err) {
      setError(err.message)
    }
  }

  async function removeFile() {
    if (!window.confirm('Remove the question paper? The typed question stays.')) return
    try { await api.deleteQuestionFile(test.id); onSaved('Question paper removed.') } catch (err) { setError(err.message) }
  }

  return (
    <details className="card">
      <summary><strong>Edit test</strong> <span className="hint">— question, marking scheme, total, due date</span></summary>
      <form className="stack" style={{ marginTop: '1rem' }} onSubmit={save}>
        {error && <Note kind="danger">{error}</Note>}
        <div className="row-fields">
          <div className="field"><label htmlFor="e-title">Title</label><input id="e-title" required value={form.title} onChange={set('title')} /></div>
          <div className="field"><label htmlFor="e-total">Total marks</label><input id="e-total" type="number" min="0.5" step="0.5" required value={form.total_marks} onChange={set('total_marks')} /></div>
        </div>
        <div className="field"><label htmlFor="e-due">Answers due (BST, blank for none)</label><input id="e-due" type="datetime-local" value={form.due_at} onChange={set('due_at')} /></div>
        <div className="field field-wide"><label htmlFor="e-instr">Instructions</label><textarea id="e-instr" rows={2} value={form.instructions} onChange={set('instructions')} /></div>
        <div className="field field-wide"><label htmlFor="e-q">Question</label><textarea id="e-q" rows={6} value={form.question_text} onChange={set('question_text')} /></div>
        <div className="field">
          <label htmlFor="e-file">{test.has_question_file ? 'Replace question paper' : 'Add question paper'}</label>
          <input id="e-file" type="file" accept="application/pdf,image/png,image/jpeg,image/webp,image/gif" onChange={(e) => setFile(e.target.files?.[0] ?? null)} />
          {test.has_question_file && <button type="button" className="btn sm secondary" style={{ alignSelf: 'flex-start', marginTop: '.4rem' }} onClick={() => void removeFile()}>Remove current question paper</button>}
        </div>
        <div className="field field-wide"><label htmlFor="e-model">Model answer / marking scheme (hidden from students)</label><textarea id="e-model" rows={5} value={form.model_answer} onChange={set('model_answer')} /></div>
        <div className="row"><button className="btn primary">Save changes</button><span className="hint">Changing the scheme does not re-mark answers; use “Re-mark all with AI”.</span></div>
      </form>
    </details>
  )
}

function ReviewPanel({ test, sub, aiEnabled, onChanged }) {
  const [score, setScore] = useState(sub.teacher_score ?? sub.ai_score ?? '')
  const [feedback, setFeedback] = useState(sub.teacher_feedback ?? '')
  const [showFile, setShowFile] = useState(false)
  const [error, setError] = useState(null)

  useEffect(() => {
    setScore(sub.teacher_score ?? sub.ai_score ?? '')
    setFeedback(sub.teacher_feedback ?? '')
    setShowFile(false)
    setError(null)
  }, [sub.id, sub.teacher_score, sub.ai_score, sub.teacher_feedback])

  async function act(fn, note) {
    setError(null)
    try { await fn(); onChanged(note) } catch (err) { setError(err.message) }
  }

  return (
    <section className="card stack" id="review">
      <h2>{sub.student_name} <span className="hint mono">{sub.student_no}</span></h2>
      {error && <Note kind="danger">{error}</Note>}
      <p className="hint" style={{ margin: 0 }}>Submitted {whenBST(sub.submitted_at)}</p>
      {sub.answer_text
        ? <div className="answer-box"><p className="prewrap">{sub.answer_text}</p></div>
        : <p className="hint">No typed answer.</p>}
      {sub.has_answer_file && (
        <>
          <button type="button" className="btn sm secondary" style={{ alignSelf: 'flex-start' }} onClick={() => setShowFile((v) => !v)}>
            {showFile ? 'Hide answer script' : 'View answer script'}
          </button>
          {showFile && <ClassFile key={sub.id} mint={() => api.answerFileToken(sub.id)} type={sub.answer_file_type} title="Answer script" />}
        </>
      )}

      <div className="stack" style={{ borderTop: '1px solid var(--line-soft)', paddingTop: '.8rem' }}>
        <h3 style={{ margin: 0 }}>AI evaluation</h3>
        {sub.ai_status === 'PENDING' && <p className="hint">The AI is marking this answer…</p>}
        {sub.ai_status === 'FAILED' && <Note kind="danger">AI marking failed: {sub.ai_error}</Note>}
        {sub.ai_status === 'NONE' && <p className="hint">Not marked by AI.</p>}
        {sub.ai_status === 'DONE' && (
          <>
            <div className="row">
              <span className="score-big">{money(sub.ai_score)} / {money(test.total_marks)}</span>
              {sub.ai_flagged && <span className="badge warn">check suggested</span>}
            </div>
            <div className="answer-box"><p className="prewrap">{sub.ai_feedback}</p></div>
          </>
        )}
        {aiEnabled && sub.ai_status !== 'PENDING' && (
          <button type="button" className="btn sm" style={{ alignSelf: 'flex-start' }} onClick={() => void act(() => api.aiEvaluateSubmission(sub.id), 'Sent to the AI for marking.')}>
            {sub.ai_status === 'DONE' ? 'Re-mark with AI' : 'Mark with AI'}
          </button>
        )}
      </div>

      <form
        className="stack"
        style={{ borderTop: '1px solid var(--line-soft)', paddingTop: '.8rem' }}
        onSubmit={(e) => { e.preventDefault(); void act(() => api.gradeSubmission(sub.id, { score: Number(score), feedback }), 'Mark saved.') }}
      >
        <h3 style={{ margin: 0 }}>Your evaluation</h3>
        <p className="hint" style={{ margin: 0 }}>Your mark replaces the AI's. Students see it only after you publish results.</p>
        <div className="row-fields">
          <div className="field">
            <label htmlFor="g-score">Marks out of {money(test.total_marks)}</label>
            <input id="g-score" type="number" step="0.25" min="0" max={test.total_marks} required value={score} onChange={(e) => setScore(e.target.value)} />
          </div>
        </div>
        <div className="field field-wide">
          <label htmlFor="g-fb">Feedback to the student (optional)</label>
          <textarea id="g-fb" rows={4} value={feedback} onChange={(e) => setFeedback(e.target.value)} placeholder={sub.ai_feedback ? 'Leave blank to show the AI feedback instead' : ''} />
        </div>
        <div className="row">
          <button className="btn primary">Save my mark</button>
          {sub.ai_status === 'DONE' && sub.teacher_score == null && (
            <button type="button" className="btn" onClick={() => void act(() => api.gradeSubmission(sub.id, { score: sub.ai_score, feedback: '' }), 'AI mark confirmed.')}>
              Confirm AI mark
            </button>
          )}
          {sub.teacher_score != null && (
            <button type="button" className="btn secondary" onClick={() => void act(() => api.gradeSubmission(sub.id, { clear: true }), 'Your mark was removed.')}>
              Remove my mark
            </button>
          )}
        </div>
      </form>
    </section>
  )
}

function UploadOnBehalf({ test, students, onDone }) {
  const [studentId, setStudentId] = useState('')
  const [file, setFile] = useState(null)
  const [error, setError] = useState(null)

  async function submit(e) {
    e.preventDefault()
    setError(null)
    if (!file) { setError('Attach the scanned script.'); return }
    const fd = new FormData()
    fd.append('student_id', studentId)
    fd.append('file', file)
    try {
      await api.submitAnswer(test.id, fd)
      setStudentId('')
      setFile(null)
      e.target.reset()
      onDone('Paper script uploaded.')
    } catch (err) {
      setError(err.message)
    }
  }

  return (
    <details className="card">
      <summary><strong>Upload a paper script</strong> <span className="hint">— for a test written on paper in class</span></summary>
      <form className="stack" style={{ marginTop: '1rem' }} onSubmit={submit}>
        {error && <Note kind="danger">{error}</Note>}
        <div className="row-fields">
          <div className="field">
            <label htmlFor="ob-student">Student</label>
            <select id="ob-student" required value={studentId} onChange={(e) => setStudentId(e.target.value)}>
              <option value="">Select…</option>
              {students.map((s) => <option key={s.id} value={s.id}>{s.student_no} — {s.full_name}</option>)}
            </select>
          </div>
          <div className="field">
            <label htmlFor="ob-file">Scanned script (PDF or image)</label>
            <input id="ob-file" type="file" required accept="application/pdf,image/png,image/jpeg,image/webp,image/gif" onChange={(e) => setFile(e.target.files?.[0] ?? null)} />
          </div>
        </div>
        <div className="row"><button className="btn">Upload script</button><span className="hint">Replaces any answer that student already has on this test.</span></div>
      </form>
    </details>
  )
}

function TeacherTest({ data, reload }) {
  const nav = useNavigate()
  const t = data.test
  const subs = data.submissions
  const [selected, setSelected] = useState(null)
  const [msg, setMsg] = useState(null)
  const [error, setError] = useState(null)
  const pending = subs.some((s) => s.ai_status === 'PENDING')
  const current = subs.find((s) => s.id === selected)

  // Poll while the AI is still marking.
  useEffect(() => {
    if (!pending) return undefined
    const id = setInterval(reload, 4000)
    return () => clearInterval(id)
  }, [pending, reload])

  async function act(fn, note) {
    setError(null)
    setMsg(null)
    try { await fn(); setMsg(note); reload() } catch (err) { setError(err.message) }
  }

  function changed(note) { setMsg(note); reload() }

  async function remove() {
    if (!window.confirm(`Delete “${t.title}” and all ${subs.length} answer(s)? This cannot be undone.`)) return
    try { await api.deleteClassTest(t.id); nav('/class-tests') } catch (err) { setError(err.message) }
  }

  const unmarked = subs.filter((s) => s.final_score == null).length

  return (
    <>
      {msg && <Note kind="info">{msg}</Note>}
      {error && <Note kind="danger">{error}</Note>}

      <section className="card stack">
        <h2>Status</h2>
        <SummaryList rows={[
          { key: 'Students', value: t.status === 'DRAFT' ? 'Hidden (draft)' : t.status === 'OPEN' && !t.results_published ? 'Visible, accepting answers' : t.status === 'OPEN' ? 'Visible; answers locked because results are published' : 'Visible, closed to answers' },
          { key: 'Due', value: t.due_at ? whenBST(t.due_at) : 'No deadline' },
          { key: 'Answers', value: `${subs.length} received · ${subs.length - unmarked} marked` },
          { key: 'Results', value: t.results_published ? 'Published to students' : 'Withheld from students' },
        ]} />
        <div className="row">
          {t.status !== 'OPEN' && <button className="btn primary" onClick={() => void act(() => api.patchClassTest(t.id, { status: 'OPEN' }), 'Test opened to students.')}>Open to students</button>}
          {t.status === 'OPEN' && <button className="btn" onClick={() => void act(() => api.patchClassTest(t.id, { status: 'CLOSED' }), 'Test closed.')}>Close answers</button>}
          {t.status !== 'DRAFT' && subs.length === 0 && <button className="btn secondary" onClick={() => void act(() => api.patchClassTest(t.id, { status: 'DRAFT' }), 'Back to draft.')}>Back to draft</button>}
          {t.results_published
            ? <button className="btn secondary" onClick={() => void act(() => api.patchClassTest(t.id, { results_published: false }), 'Results withdrawn from students.')}>Withdraw results</button>
            : <button className="btn accent" disabled={subs.length === 0} onClick={() => {
                if (unmarked > 0 && !window.confirm(`${unmarked} answer(s) have no mark yet. Publish anyway?`)) return
                void act(() => api.patchClassTest(t.id, { results_published: true }), 'Results published to students.')
              }}>Publish results</button>}
          <button className="btn danger" onClick={() => void remove()}>Delete test</button>
        </div>
      </section>

      <QuestionBlock test={t} />
      {t.model_answer && (
        <details className="card"><summary><strong>Model answer / marking scheme</strong> <span className="hint">— hidden from students</span></summary>
          <div className="answer-box" style={{ marginTop: '.8rem' }}><p className="prewrap">{t.model_answer}</p></div>
        </details>
      )}
      <EditTest key={`${t.id}-${t.title}-${t.total_marks}-${t.due_at}-${t.has_question_file}`} test={t} onSaved={changed} />
      <UploadOnBehalf test={t} students={data.students} onDone={changed} />

      <section className="card stack">
        <div className="spread">
          <h2 style={{ margin: 0 }}>Answers</h2>
          {data.ai_enabled ? (
            <div className="row">
              <button className="btn sm" disabled={subs.length === 0} onClick={() => void act(() => api.aiEvaluateTest(t.id, false).then((r) => { if (r.queued === 0) throw new Error('Every answer already has an AI mark.') }), 'Unmarked answers sent to the AI.')}>Mark unmarked with AI</button>
              <button className="btn sm secondary" disabled={subs.length === 0} onClick={() => {
                if (!window.confirm('Ask the AI to mark every answer again? Your own marks are kept.')) return
                void act(() => api.aiEvaluateTest(t.id, true), 'All answers sent to the AI.')
              }}>Re-mark all with AI</button>
            </div>
          ) : <span className="hint">AI marking is off on this server — mark answers yourself.</span>}
        </div>
        {pending && <p className="hint" style={{ margin: 0 }}>The AI is marking… this list refreshes on its own.</p>}
        {subs.length === 0 ? <p className="hint">No answers yet.</p> : (
          <div className="table-scroll"><table>
            <thead><tr><th>Student</th><th>Submitted</th><th>AI</th><th>Teacher</th><th>Final</th><th /></tr></thead>
            <tbody>
              {subs.map((s) => (
                <tr key={s.id} className={s.id === selected ? 'is-selected' : ''}>
                  <td>{s.student_name}<div className="hint mono">{s.student_no}</div></td>
                  <td className="hint">{whenBST(s.submitted_at)}</td>
                  <td>
                    {s.ai_status === 'DONE'
                      ? <><span className="mono">{money(s.ai_score)}</span>{s.ai_flagged && <div className="badge warn">check</div>}</>
                      : <Badge status={s.ai_status === 'NONE' ? 'DRAFT' : s.ai_status} />}
                    {s.ai_status === 'NONE' && <span className="hint"> not run</span>}
                  </td>
                  <td className="mono">{s.teacher_score != null ? money(s.teacher_score) : '—'}</td>
                  <td><strong className="mono">{s.final_score != null ? money(s.final_score) : '—'}</strong>{s.final_source && <div className="hint">{s.final_source === 'AI' ? 'AI mark' : 'your mark'}</div>}</td>
                  <td><button className="btn sm" onClick={() => { setSelected(s.id); setTimeout(() => document.getElementById('review')?.scrollIntoView({ behavior: 'smooth' }), 50) }}>Review</button></td>
                </tr>
              ))}
            </tbody>
          </table></div>
        )}
      </section>

      {current && <ReviewPanel test={t} sub={current} aiEnabled={data.ai_enabled} onChanged={changed} />}
    </>
  )
}

export default function ClassTestDetail() {
  const { id = '' } = useParams()
  const { user } = useAuth()
  const isStudent = user?.role === 'STUDENT'
  const { data, error, loading, reload } = useFetch(() => api.classTest(id), [id])

  if (loading && !data) return <Loading />
  if (error && !data) return <Note kind="danger">{error}</Note>
  if (!data) return null
  const t = data.test

  return (
    <div className="stack">
      <Breadcrumbs items={[{ label: 'Class tests', href: '/class-tests' }, { label: t.title }]} />
      <div className="page-head">
        <div>
          <Caption>{t.course_code} · {t.course_title} · {t.session}</Caption>
          <h1>{t.title}</h1>
          <div className="row" style={{ marginTop: '.4rem' }}>
            <Badge status={t.status} />
            <span className="hint">Out of {money(t.total_marks)}{t.due_at ? ` · due ${whenBST(t.due_at)}` : ''}</span>
          </div>
        </div>
      </div>
      {isStudent ? <StudentTest data={data} reload={reload} /> : <TeacherTest data={data} reload={reload} />}
    </div>
  )
}
