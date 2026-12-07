import { api } from '../api'
import { Loading, Note, useFetch } from '../components/ui'

export default function Dashboard() {
  const { data, error, loading } = useFetch(() => api.stats(), [])
  if (loading) return <Loading />
  if (error) return <Note kind="danger">{error}</Note>
  if (!data) return null

  const statuses = ['REGISTERED', 'ASSIGNED', 'EVAL_PENDING', 'THIRD_REVIEW', 'RESOLVED']
  const byStatus = data.scripts_by_status ?? {}
  const total = Object.values(byStatus).reduce((a, b) => a + b, 0)
  const num = (x, d = 1) => Number(x ?? 0).toFixed(d)

  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <h1>Examination overview</h1>
          <p>Live position of every script in the double-blind pipeline. The third-examiner rule fires automatically at a gap of 13 marks or more.</p>
        </div>
      </div>

      <div className="kpi-grid">
        <div className="card kpi"><span className="n">{total}</span><span className="l">Scripts registered</span></div>
        <div className="card kpi"><span className="n">{data.results_resolved ?? 0}</span><span className="l">Results resolved</span></div>
        <div className="card kpi"><span className="n">{num(data.third_review_rate)}%</span><span className="l">Sent to third review</span></div>
        <div className="card kpi"><span className="n">{num(data.average_final_marks)}</span><span className="l">Mean final mark</span></div>
        <div className="card kpi"><span className="n">{data.open_challenges ?? 0}</span><span className="l">Open challenges</span></div>
      </div>

      <div className="card stack">
        <h2>Pipeline</h2>
        <div className="table-scroll"><table>
          <thead><tr><th>Stage</th><th>Scripts</th></tr></thead>
          <tbody>
            {statuses.map((s) => (
              <tr key={s}>
                <td>{s.replace(/_/g, ' ').toLowerCase()}</td>
                <td className="mono">{byStatus[s] ?? 0}</td>
              </tr>
            ))}
          </tbody>
        </table></div>
      </div>

      <div className="card stack">
        <h2>Accounts</h2>
        <div className="table-scroll"><table>
          <thead><tr><th>Role</th><th>Accounts</th></tr></thead>
          <tbody>
            {Object.entries(data.users_by_role ?? {}).map(([role, n]) => (
              <tr key={role}><td>{role.replace('_', ' ').toLowerCase()}</td><td className="mono">{n}</td></tr>
            ))}
          </tbody>
        </table></div>
      </div>
    </div>
  )
}
