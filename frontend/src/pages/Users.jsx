import { useState } from 'react'
import { api, when } from '../api'
import { Empty, Loading, Note, useFetch } from '../components/ui'
import { toast } from '../components/toast'
import { ask } from '../i18n'

const ROLES = ['ADMIN', 'EVALUATOR', 'STUDENT']

export default function Users() {
  const [role, setRole] = useState('')
  const { data, error, loading, reload } = useFetch(() => api.users(role), [role])
  const [form, setForm] = useState({ email: '', full_name: '', role: 'EVALUATOR', password: '', student_no: '', registration_no: '' })

  async function create(e) {
    e.preventDefault()
    try {
      await api.createUser(form)
      toast.ok(`${form.full_name} created.`)
      setForm({ email: '', full_name: '', role: 'EVALUATOR', password: '', student_no: '', registration_no: '' })
      reload()
    } catch (err) {
      toast.fail(err.message)
    }
  }

  async function changeRole(id, role) {
    try { await api.patchUser(id, { role }); reload() } catch (e) { toast.fail(e.message) }
  }

  async function remove(u) {
    if (!ask(`Delete ${u.full_name}? Accounts with marking history can only be disabled.`)) return
    try { await api.deleteUser(u.id); toast.ok(`${u.full_name} deleted.`); reload() } catch (e) { toast.fail(e.message) }
  }

  async function toggle(id, active) {
    try { await api.patchUser(id, { is_active: active }); reload() } catch (e) { toast.fail(e.message) }
  }

  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <h1>People</h1>
          <p>Administrators, examiners and students. Deactivating keeps history intact.</p>
        </div>
        <select value={role} onChange={(e) => setRole(e.target.value)}>
          <option value="">All roles</option>
          {ROLES.map((r) => <option key={r} value={r}>{r.replace('_', ' ').toLowerCase()}</option>)}
        </select>
      </div>

      {error && <Note kind="danger">{error}</Note>}

      <form className="card grid" onSubmit={create}>
        <div className="field"><label>Full name</label><input required value={form.full_name} onChange={(e) => setForm({ ...form, full_name: e.target.value })} /></div>
        <div className="field"><label>Email</label><input type="email" required value={form.email} onChange={(e) => setForm({ ...form, email: e.target.value })} /></div>
        <div className="field">
          <label>Role</label>
          <select value={form.role} onChange={(e) => setForm({ ...form, role: e.target.value})}>
            {ROLES.map((r) => <option key={r} value={r}>{r.replace('_', ' ').toLowerCase()}</option>)}
          </select>
        </div>
        <div className="field"><label>Password</label><input type="text" minLength={10} required value={form.password} onChange={(e) => setForm({ ...form, password: e.target.value })} /></div>
        {form.role === 'STUDENT' && (
          <>
            <div className="field"><label>Student ID</label><input value={form.student_no} onChange={(e) => setForm({ ...form, student_no: e.target.value })} placeholder="e.g. 210101" /></div>
            <div className="field"><label>Registration number</label><input value={form.registration_no} onChange={(e) => setForm({ ...form, registration_no: e.target.value })} placeholder="e.g. 1011956" /></div>
          </>
        )}
        <div className="field" style={{ justifyContent: 'end' }}><button className="btn primary">Create account</button></div>
      </form>

      {loading && <Loading />}
      {data && data.users.length === 0 && <Empty>No accounts.</Empty>}
      {data && data.users.length > 0 && (
        <div className="card">
          <div className="table-scroll"><table>
            <thead><tr><th>Name</th><th>Email</th><th>Role</th><th>Status</th><th>Created</th><th /></tr></thead>
            <tbody>
              {data.users.map((u) => (
                <tr key={u.id}>
                  <td>{u.full_name}</td>
                  <td className="mono">{u.email}</td>
                  <td>
                    <select value={u.role} onChange={(e) => void changeRole(u.id, e.target.value)}>
                      {ROLES.map((r) => <option key={r} value={r}>{r.toLowerCase()}</option>)}
                    </select>
                  </td>
                  <td><span className={`badge ${u.is_active ? 'ok' : 'danger'}`}>{u.is_active ? 'active' : 'disabled'}</span></td>
                  <td className="hint">{when(u.created_at)}</td>
                  <td className="cell-actions">
                    <div className="row-actions">
                      <button className="btn sm" onClick={() => void toggle(u.id, !u.is_active)}>{u.is_active ? 'Disable' : 'Enable'}</button>
                      <button className="btn sm danger" onClick={() => void remove(u)}>Delete</button>
                    </div>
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
