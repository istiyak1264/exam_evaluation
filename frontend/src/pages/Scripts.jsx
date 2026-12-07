import { useState } from 'react'
import { Link } from 'react-router-dom'
import { api, money, when } from '../api'
import { Badge, Empty, Loading, Note, useFetch } from '../components/ui'

export default function Scripts() {
  const [status, setStatus] = useState('')
  const [q, setQ] = useState('')
  const [term, setTerm] = useState('')
  const { data, error, loading } = useFetch(() => api.scripts({ status, q: term }), [status, term])

  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <h1>Scripts</h1>
          <p>Every registered script, its cover-sheet code and where it sits in the workflow.</p>
        </div>
        <div className="row">
          <Link className="btn" to="/scripts/cover">Blank cover page</Link>
          <Link className="btn primary" to="/scripts/new">Register script</Link>
        </div>
      </div>

      <form className="card row" onSubmit={(e) => { e.preventDefault(); setTerm(q) }}>
        <input
          placeholder="Code, student name or matriculation number"
          value={q} onChange={(e) => setQ(e.target.value)} className="grow"
        />
        <select value={status} onChange={(e) => setStatus(e.target.value)}>
          <option value="">All stages</option>
          {['REGISTERED', 'ASSIGNED', 'EVAL_PENDING', 'THIRD_REVIEW', 'RESOLVED'].map((s) => (
            <option key={s} value={s}>{s.replace(/_/g, ' ').toLowerCase()}</option>
          ))}
        </select>
        <button className="btn">Filter</button>
      </form>

      {error && <Note kind="danger">{error}</Note>}
      {loading && <Loading />}
      {data && data.scripts.length === 0 && <Empty>No scripts match.</Empty>}

      {data && data.scripts.length > 0 && (
        <div className="card">
          <div className="table-scroll"><table>
            <thead>
              <tr><th>Code</th><th>Course</th><th>Student</th><th>Stage</th><th>Marks</th><th>Registered</th><th /></tr>
            </thead>
            <tbody>
              {data.scripts.map((s) => (
                <tr key={s.id}>
                  <td className="mono">{s.script_code}</td>
                  <td>{s.course_code}<div className="hint">{s.course_title}</div></td>
                  <td>{s.student_name}<div className="hint mono">{s.student_no}</div></td>
                  <td><Badge status={s.status} /></td>
                  <td className="mono">{s.marks.map((m) => m.score).join(' / ') || '—'}</td>
                  <td className="hint">{when(s.registered_at)}</td>
                  <td><Link className="btn sm" to={`/scripts/${s.id}`}>Open</Link></td>
                </tr>
              ))}
            </tbody>
          </table></div>
        </div>
      )}
      {data && <p className="hint">{`${data.scripts.length} shown`} · <span>Final marks are averaged below a 13-mark gap and mediated by a third examiner at or above it.</span></p>}
      {false && money(0)}
    </div>
  )
}
