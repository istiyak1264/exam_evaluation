import { useEffect, useState } from 'react'
import { api } from '../api'
import { ErrorBox, Loading } from './ui'

// PdfPanel mints a short-lived URL, then embeds the script in the browser viewer.
export function PdfPanel({ scriptId }) {
  const [url, setUrl] = useState(null)
  const [error, setError] = useState(null)

  useEffect(() => {
    let alive = true
    setUrl(null)
    setError(null)
    api.pdfToken(scriptId)
      .then((r) => { if (alive) setUrl(r.url) })
      .catch((e) => { if (alive) setError(e?.message ?? 'could not open document') })
    return () => { alive = false }
  }, [scriptId])

  if (error) return <ErrorBox message={error} />
  if (!url) return <Loading />
  return <PdfView url={url} title="Exam script" />
}

// PdfView embeds a PDF where the browser can show it, and always offers a direct
// link: phone and tablet browsers do not render PDFs inside an iframe.
export function PdfView({ url, title }) {
  return (
    <>
      <div className="pdf-frame">
        <iframe src={url} title={title} />
      </div>
      <div className="pdf-open-card">
        <span className="hint">{`${title} (PDF). The link stays valid for 10 minutes.`}</span>
        <a className="btn primary" href={url} target="_blank" rel="noreferrer">Open PDF</a>
      </div>
      <div className="pdf-open desk">
        <span className="hint">Not showing? Your browser may block embedded PDFs.</span>
        <a href={url} target="_blank" rel="noreferrer">Open in a new tab</a>
      </div>
    </>
  )
}
