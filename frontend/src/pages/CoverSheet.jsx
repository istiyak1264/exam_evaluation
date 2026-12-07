import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { api } from '../api'
import { Loading, Note } from '../components/ui'

// The printed PUST answer-script cover page: one A4 sheet, portrait, in two
// 105 mm halves side by side, split by a perforation.
//
//  left  — stays on the script: the cover-sheet code, the invigilator's and
//          examiners' signatures. This is all an examiner ever sees.
//  right — the counterfoil with the student's identity. It is torn off at the
//          perforation and kept by the exam controller before the script is
//          scanned, which is what makes the marking blind.
//
// /scripts/:id/cover fills both halves for a registered script;
// /scripts/cover prints a blank sheet. The form itself is English, as printed.

const DEPARTMENT = 'Computer Science and Engineering'
const ORD = (n) => (n === 1 ? '1st' : n === 2 ? '2nd' : n === 3 ? '3rd' : `${n}th`)

// PUST course codes carry the level: CSE 3103 is 3rd year, 1st semester.
function levelOf(code) {
  const m = /(\d)(\d)\d{2}\b/.exec(code ?? '')
  if (!m) return null
  const year = Number(m[1])
  const semester = Number(m[2])
  if (year < 1 || year > 5 || semester < 1 || semester > 2) return null
  return { year: ORD(year), semester: ORD(semester) }
}

// A labelled entry on a dotted line; blank values print as an empty line to
// be filled in by hand.
function Line({ label, children }) {
  return (
    <div className="cs-line">
      <span className="cs-label">{label}</span>
      <span className="cs-colon">:</span>
      <span className="cs-dots">{children}</span>
    </div>
  )
}

function Heading({ serial }) {
  return (
    <div className="cs-head">
      {serial !== undefined && (
        <div className="cs-serial">Sl No.<span className="cs-serial-no">{serial}</span></div>
      )}
      <div className="cs-crest-row">
        <img className="cs-crest" src="/pust-logo.png" alt="" />
        <div className="cs-seal" aria-hidden="true"><span>Official<br />Seal</span></div>
      </div>
      <div className="cs-uni">PABNA UNIVERSITY OF SCIENCE AND TECHNOLOGY</div>
      <div className="cs-city">PABNA</div>
      <div className="cs-title">Answer Script</div>
    </div>
  )
}

function Code({ code }) {
  return (
    <div className="cs-code">
      Code<span className="cs-dots cs-code-val">{code}</span>
    </div>
  )
}

function Invigilator() {
  return (
    <div className="cs-sign cs-invig">
      <div className="cs-sign-line" />
      <div>Invigilator&rsquo;s Signature</div>
    </div>
  )
}

export function CoverSheetPaper({ s }) {
  const level = levelOf(s?.course_code)
  const examYear = s?.registered_at ? new Date(s.registered_at).getFullYear() : ''
  const examName = s ? 'B.Sc. (Engg.) Final Examination' : ''
  return (
    <div className="cs-sheet" translate="no" lang="en">
      {/* examiner's half: stays on the script */}
      <section className="cs-half cs-left" aria-label="Examiner's half">
        <Heading />
        <Code code={s?.script_code} />
        <Invigilator />
        <div className="cs-extra">
          <div className="cs-extra-title">No. of Additional Answer Script(s)</div>
          <div className="cs-serials">
            <div className="cs-serial-line">Serial No.<span className="cs-dots" /></div>
            <div className="cs-serial-line"><span className="cs-dots" /></div>
            <div className="cs-serial-line"><span className="cs-dots" /></div>
            <div className="cs-serial-line"><span className="cs-dots" /></div>
          </div>
        </div>
        <div className="cs-examiners">
          <div className="cs-sign"><div className="cs-sign-line" />Examiner&rsquo;s Signature with Date (Internal)</div>
          <div className="cs-sign"><div className="cs-sign-line" />Examiner&rsquo;s Signature with Date (External)</div>
        </div>
        <p className="cs-consult">Please consult the next page for the relevant instructions.</p>
      </section>

      <div className="cs-perforation" aria-hidden="true" />

      {/* student's counterfoil: detached before scanning */}
      <section className="cs-half cs-right" aria-label="Student's counterfoil">
        <Heading serial={s?.serial ?? ''} />
        <Code code={s?.script_code} />
        <Invigilator />
        <div className="cs-fields cs-exam">
          <Line label="Name of the Exam.">{examName}</Line>
          <Line label="Exam. Year">{examYear}</Line>
          <div className="cs-line">
            <span className="cs-label">Academic Year</span>
            <span className="cs-colon">:</span>
            <span className="cs-dots cs-short">{level?.year.replace(/\D+$/, '')}</span>
            <span className="cs-unit">Year</span>
            <span className="cs-dots cs-short">{level?.semester.replace(/\D+$/, '')}</span>
            <span className="cs-unit">Semester</span>
          </div>
          <Line label="Department">{s ? DEPARTMENT : ''}</Line>
        </div>
        <div className="cs-total">
          Total Number of Additional Answer Script(s):<span className="cs-box" />
        </div>
        <div className="cs-fields cs-identity">
          <Line label="Roll No.">{s?.student_no}</Line>
          <Line label="Registration No.">{s?.registration_no}</Line>
          <Line label="Session">{s?.session}</Line>
          <Line label="Course Code">{s?.course_code}</Line>
          <Line label="Course Title">{s?.course_title}</Line>
          <Line label="Date of Exam." />
        </div>
      </section>
    </div>
  )
}

export default function CoverSheet() {
  const { id } = useParams()
  const [script, setScript] = useState(null)
  const [error, setError] = useState(null)

  useEffect(() => {
    if (!id) return
    api.script(id).then(setScript).catch((e) => setError(e.message))
  }, [id])

  if (id && error) return <Note kind="danger">{error}</Note>
  if (id && !script) return <Loading />

  return (
    <div className="stack">
      <div className="page-head no-print">
        <div>
          <h1>{id ? 'Answer script cover page' : 'Blank answer script cover page'}</h1>
          <p>
            Print on A4 paper, portrait. Before the script is scanned, tear off the right half
            along the perforation and keep it with the exam controller — examiners only
            ever see the coded left half.
          </p>
        </div>
        <div className="row">
          <button className="btn primary" type="button" onClick={() => window.print()}>Print cover page</button>
          <Link className="btn" to={id ? `/scripts/${id}` : '/scripts'}>Back</Link>
        </div>
      </div>
      <div className="cs-frame">
        <CoverSheetPaper s={script ? { ...script, serial: serialOf(script.script_code) } : null} />
      </div>
    </div>
  )
}

// The running number of the code (CSE3103-26-0007 → 000007), printed as the
// sheet's serial number.
function serialOf(code) {
  const m = /-(\d+)$/.exec(code ?? '')
  return m ? m[1].padStart(6, '0') : ''
}
