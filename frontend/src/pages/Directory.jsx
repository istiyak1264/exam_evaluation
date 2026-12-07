import { ADMINISTRATION, CSE_FACULTY, CSE_STAFF, DEPARTMENT, EXAM_OFFICE, UNIVERSITY } from '../institution'

function People({ rows, contact = true }) {
  return (
    <div className="table-scroll"><table>
      <thead><tr><th>Name</th><th>Designation</th>{contact && <><th>Email</th><th>Phone</th></>}</tr></thead>
      <tbody>
        {rows.map((p) => (
          <tr key={p.name + p.title}>
            <td>{p.name}</td>
            <td>{p.title}</td>
            {contact && <td className="mono">{p.email ? <a href={`mailto:${p.email}`}>{p.email}</a> : '—'}</td>}
            {contact && <td className="mono nowrap">{p.phone ?? '—'}</td>}
          </tr>
        ))}
      </tbody>
    </table></div>
  )
}

function Teacher({ t }) {
  return (
    <article className="teacher">
      <header>
        <h3>{t.name}</h3>
        <div className="teacher-title">{t.title}</div>
        {t.roles?.map((r) => <div className="teacher-role" key={r}>{r}</div>)}
      </header>
      <a className="teacher-mail" href={`mailto:${t.email}`}>{t.email}</a>
      {t.education?.length > 0 && (
        <div>
          <div className="teacher-label">Education</div>
          <ul className="teacher-edu">{t.education.map((e) => <li key={e}>{e}</li>)}</ul>
        </div>
      )}
      {t.research?.length > 0 && (
        <div>
          <div className="teacher-label">Research interests</div>
          <ul className="tags">{t.research.map((r) => <li key={r}>{r}</li>)}</ul>
        </div>
      )}
      {t.profile && <a className="teacher-link" href={t.profile} target="_blank" rel="noreferrer">Full profile and publications on pust.ac.bd</a>}
    </article>
  )
}

export default function Directory() {
  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <h1>Directory</h1>
          <p>{DEPARTMENT.name}, {DEPARTMENT.faculty}, {UNIVERSITY.name}. <span>Source:</span> <a href={UNIVERSITY.website}>pust.ac.bd</a>.</p>
        </div>
      </div>

      <section className="card">
        <h2>{DEPARTMENT.name}</h2>
        <p className="hint">
          <span>Chairman:</span> {DEPARTMENT.chairman} · <a href={`mailto:${DEPARTMENT.email}`}>{DEPARTMENT.email}</a> · {DEPARTMENT.phone}
        </p>
        <div className="teacher-grid">
          {CSE_FACULTY.filter((t) => !t.onLeave).map((t) => <Teacher key={t.email} t={t} />)}
        </div>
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
