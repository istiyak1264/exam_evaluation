import { useState } from 'react'
import { api, money, when } from '../api'
import { PdfPanel } from '../components/PdfPanel'
import { Breadcrumbs, SummaryList } from '../components/gov'
import { Badge, Empty, Grade, Loading, StudentError, useFetch } from '../components/ui'

export default function MyResults() {
  const { data, error, loading } = useFetch(() => api.myResults(), [])
  const [open, setOpen] = useState(null)

  if (loading) return <Loading />
  if (error) return <StudentError error={error} />

  return (
    <div className="stack">
      <Breadcrumbs items={[{ label: 'My results' }]} />
      <div className="page-head">
        <div>
          <span className="caption">Candidate record</span>
          <h1>My results</h1>
          {data && <p>{data.student.full_name} · <span className="mono">{data.student.student_no}</span> · {data.student.session}</p>}
        </div>
      </div>


      {data && data.results.length === 0 && <Empty>No scripts on record yet.</Empty>}

      {data && data.results.map((r) => (
        <div className="card stack" key={r.script_id}>
          <div className="spread">
            <div>
              <span className="caption">{r.script_code}</span>
              <h2>{r.course_code} — {r.course_title}</h2>
              <div className="hint">registered {when(r.registered_at)}</div>
            </div>
            <div className="row">
              <Badge status={r.status} />
              {r.revealed
                ? <><strong className="mono" style={{ fontSize: '1.3rem' }}>{money(r.final_marks)}</strong><Grade grade={r.grade} /></>
                : <span className="badge warn">marks pending</span>}
            </div>
          </div>

          {r.revealed ? (
            <SummaryList
              rows={[
                ...(r.marks ?? []).map((m) => ({
                  key: `${m.slot.toLowerCase()} examiner`,
                  value: <><strong className="mono">{money(m.score)}</strong>{m.comment ? <div className="hint">{m.comment}</div> : null}</>,
                })),
                { key: 'Final marks', value: <><strong className="mono">{money(r.final_marks)}</strong><div className="hint">{r.passed ? 'Passed' : 'Below the pass mark'}</div></> },
              ]}
            />
          ) : (
            <p className="hint" style={{ margin: 0 }}>Marking is still in progress. Your marks appear here once the script is resolved.</p>
          )}

          <div className="row">
            <button className="btn sm secondary" onClick={() => setOpen(open === r.script_id ? null : r.script_id)}>
              {open === r.script_id ? 'Hide script' : 'View script'}
            </button>
          </div>

          {open === r.script_id && (
            <div className="stack">
              <PdfPanel scriptId={r.script_id} />
            </div>
          )}
        </div>
      ))}
    </div>
  )
}
