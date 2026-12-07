import { useState } from 'react'
import { Link } from 'react-router-dom'
import { api, when } from '../api'
import { Badge, Empty, Loading, Note, useFetch } from '../components/ui'

export default function Queue() {
  const [view, setView] = useState('PENDING')
  const { data, error, loading } = useFetch(() => api.queue(view), [view])

  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <h1>My marking</h1>
          <p>Scripts appointed to you. Identity is withheld — mark against the cover-sheet code only.</p>
        </div>
        <div className="segmented" role="group" aria-label="Show">
          {[['PENDING', 'To mark'], ['MARKED', 'Submitted'], ['', 'All']].map(([v, label]) => (
            <button key={label} type="button" aria-pressed={view === v} onClick={() => setView(v)}>{label}</button>
          ))}
        </div>
      </div>

      {error && <Note kind="danger">{error}</Note>}
      {loading && <Loading />}
      {data && data.queue.length === 0 && <Empty>{view === 'PENDING' ? 'No scripts are waiting for your mark.' : view === 'MARKED' ? 'You have not submitted any marks yet.' : 'No scripts have been appointed to you yet.'}</Empty>}

      {data && data.queue.length > 0 && (
        <div className="card">
          <div className="table-scroll"><table>
            <thead><tr><th>Code</th><th>Course</th><th>Slot</th><th>Stage</th><th>Assigned</th><th /></tr></thead>
            <tbody>
              {data.queue.map((s) => (
                <tr key={s.id}>
                  <td className="mono">{s.script_code}</td>
                  <td>{s.course_code}<div className="hint">{s.course_title}</div></td>
                  <td><span className="badge info">{s.my_slot.toLowerCase()}</span></td>
                  <td><Badge status={s.status} /></td>
                  <td className="hint">{when(s.assigned_at)}</td>
                  <td>
                    <Link className="btn sm" to={`/scripts/${s.id}`}>
                      {s.marks.length ? 'Review' : 'Mark'}
                    </Link>
                  </td>
                </tr>
              ))}
            </tbody>
          </table></div>
        </div>
      )}
    </div>
  )
}
