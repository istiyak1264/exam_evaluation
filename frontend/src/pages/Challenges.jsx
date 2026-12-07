import { useState } from 'react'
import { Link } from 'react-router-dom'
import { api, when } from '../api'
import { Badge, Empty, Loading, Note, useFetch } from '../components/ui'
import { toast } from '../components/toast'

export default function Challenges() {
  const [status, setStatus] = useState('OPEN')
  const { data, error, loading, reload } = useFetch(() => api.challenges(status), [status])
  const [notes, setNotes] = useState({})
  const [busy, setBusy] = useState(null)

  async function decide(id, decision) {
    setBusy(id)
    try {
      await api.decideChallenge(id, decision, notes[id] ?? '')
      toast.ok(decision === 'UPHELD' ? 'Challenge upheld. The marks are now visible to the student.' : 'Challenge dismissed. The marks stay withheld.')
      reload()
    } catch (e) {
      toast.fail(e.message)
    } finally {
      setBusy(null)
    }
  }

  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <h1>Grade challenges</h1>
          <p>A student can challenge each resolved script once. Upholding releases the examiners' marks, the final mark and the grade to the student; dismissing keeps them withheld.</p>
        </div>
        <div className="segmented" role="group" aria-label="Show">
          {[['OPEN', 'Open'], ['UPHELD', 'Upheld'], ['DISMISSED', 'Dismissed'], ['', 'All']].map(([s, label]) => (
            <button key={label} type="button" aria-pressed={status === s} onClick={() => setStatus(s)}>{label}</button>
          ))}
        </div>
      </div>

      {error && <Note kind="danger">{error}</Note>}
      {loading && <Loading />}
      {data && data.challenges.length === 0 && <Empty>No challenges in this bucket.</Empty>}

      {data && data.challenges.map((c) => (
        <div className="card stack" key={c.id}>
          <div className="spread">
            <div>
              <strong>{c.student_name} <span className="mono hint">{c.student_no}</span></strong>
              <div className="hint">{c.course_code} · <span>script</span> <span className="mono">{c.script_code}</span> · {when(c.created_at)}</div>
            </div>
            <div className="row">
              <Badge status={c.status} />
              <Link className="btn sm" to={`/scripts/${c.script_id}`}>Open script</Link>
            </div>
          </div>
          <p style={{ margin: 0 }}>{c.reason}</p>
          {c.decision_note && <div className="hint">Decision note: {c.decision_note}</div>}
          {c.status === 'OPEN' && (
            <div className="row">
              <input
                placeholder="Decision note"
                value={notes[c.id] ?? ''}
                onChange={(e) => setNotes({ ...notes, [c.id]: e.target.value })}
                className="grow"
              />
              <button className="btn accent sm" disabled={busy === c.id} onClick={() => void decide(c.id, 'UPHELD')}>Uphold</button>
              <button className="btn sm secondary" disabled={busy === c.id} onClick={() => void decide(c.id, 'DISMISSED')}>Dismiss</button>
            </div>
          )}
        </div>
      ))}
    </div>
  )
}
