import { ADMINISTRATION, CSE_FACULTY, CSE_STAFF, DEPARTMENT, EXAM_OFFICE, UNIVERSITY } from '../institution'

function People({ rows, contact = true }) {
  return (
    <div className="table-scroll"><table>
      <thead><tr><th>Name</th><th>Designation</th>{contact && <><th>Email</th><th>Phone</th></>}</tr></thead>
      <tbody>
        {rows.map((p) => (
          <tr key={p.name + p.title}>
            <td>{p.name}</td>
            <td>{p.title}{p.onLeave && <> <span className="badge warn">on study leave</span></>}</td>
            {contact && <td className="mono">{p.email ? <a href={`mailto:${p.email}`}>{p.email}</a> : '—'}</td>}
            {contact && <td className="mono nowrap">{p.phone ?? '—'}</td>}
          </tr>
        ))}
      </tbody>
    </table></div>
  )
}

export default function Directory() {
  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <h1>Directory</h1>
          <p>{DEPARTMENT.name}, {DEPARTMENT.faculty}, {UNIVERSITY.name}. Source: <a href={UNIVERSITY.website}>pust.ac.bd</a>.</p>
        </div>
      </div>

      <section className="card">
        <h2>{DEPARTMENT.name}</h2>
        <p className="hint">
          Chairman: {DEPARTMENT.chairman} · <a href={`mailto:${DEPARTMENT.email}`}>{DEPARTMENT.email}</a> · {DEPARTMENT.phone}
        </p>
        <People rows={CSE_FACULTY} />
      </section>

      <section className="card">
        <h2>Department officers and staff</h2>
        <People rows={CSE_STAFF} contact={false} />
      </section>

      <section className="card">
        <h2>{EXAM_OFFICE.name}</h2>
        <p className="hint">
          <a href={`mailto:${EXAM_OFFICE.email}`}>{EXAM_OFFICE.email}</a> · {EXAM_OFFICE.phone}
        </p>
        <People rows={EXAM_OFFICE.officers} contact={false} />
      </section>

      <section className="card">
        <h2>University administration</h2>
        <People rows={ADMINISTRATION} />
      </section>
    </div>
  )
}
