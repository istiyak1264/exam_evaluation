import { useState } from 'react'
import { api, whenBST } from '../api'
import { Empty, Loading, Note, useFetch } from '../components/ui'
import { toast } from '../components/toast'
import PasswordField from '../components/PasswordField'

export default function Audit() {
  const { data, error, loading, reload } = useFetch(() => api.audit(), [])
  const [busy, setBusy] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const [password, setPassword] = useState('')
  const [err, setErr] = useState('')

  function close() {
    setConfirming(false)
    setPassword('')
    setErr('')
  }

  async function purge(e) {
    e.preventDefault()
    setBusy(true)
    setErr('')
    try {
      const res = await api.clearAudit(password)
      toast.ok(`${res.cleared} entr${res.cleared === 1 ? 'y' : 'ies'} cleared.`)
      close()
      reload()
    } catch (ex) {
      setErr(ex.message)
      setPassword('')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <h1>Audit trail</h1>
          <p>Record of sign-ins, registrations, appointments, marks and overrides. Entries cannot be edited; a purge clears them all and is itself recorded. Newest first. Times are Bangladesh Standard Time (UTC+6).</p>
        </div>
        {!confirming && (
          <button className="btn danger" onClick={() => setConfirming(true)} disabled={!data?.entries.length}>Purge</button>
        )}
      </div>

      {confirming && (
        <form className="card stack" onSubmit={(e) => void purge(e)} style={{ maxWidth: 480 }}>
          <h2 style={{ margin: 0 }}>Purge the audit trail</h2>
          <p style={{ margin: 0 }}>Every audit entry will be deleted. The purge itself is recorded. This cannot be undone. Enter your password to confirm.</p>
          {err && <Note kind="danger">{err}</Note>}
          <PasswordField id="purge-password" label="Your password" value={password} onChange={(e) => setPassword(e.target.value)} />
          <div style={{ display: 'flex', gap: 8 }}>
            <button className="btn danger" disabled={busy || !password}>{busy ? 'Clearing…' : 'Purge all entries'}</button>
            <button type="button" className="btn" onClick={close} disabled={busy}>Cancel</button>
          </div>
        </form>
      )}

      {error && <Note kind="danger">{error}</Note>}
      {loading && <Loading />}
      {data && data.entries.length === 0 && <Empty>Nothing recorded yet.</Empty>}

      {data && data.entries.length > 0 && (
        <div className="card">
          <div className="table-scroll"><table>
            <thead><tr><th>When (BST)</th><th>Actor</th><th>Action</th><th>Entity</th><th>Detail</th></tr></thead>
            <tbody>
              {data.entries.map((e) => (
                <tr key={e.id}>
                  <td className="hint">{whenBST(e.created_at)}</td>
                  <td>{e.actor_name ?? 'system'}<div className="hint">{e.actor_role ?? ''}</div></td>
                  <td className="mono">{e.action}</td>
                  <td className="hint">{e.entity}</td>
                  <td className="mono wrap" style={{ fontSize: '.75rem', maxWidth: 320, wordBreak: 'break-all' }}>{JSON.stringify(e.meta)}</td>
                </tr>
              ))}
            </tbody>
          </table></div>
        </div>
      )}
    </div>
  )
}
