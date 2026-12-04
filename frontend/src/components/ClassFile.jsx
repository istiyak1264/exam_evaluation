import { useEffect, useState } from 'react'
import { ErrorBox, Loading } from './ui'

// ClassFile mints a short-lived URL for a question paper or answer script and
// shows it: images inline, PDFs in the browser viewer.
export function ClassFile({ mint, type, title }) {
  const [url, setUrl] = useState(null)
  const [error, setError] = useState(null)

  useEffect(() => {
    let alive = true
    setUrl(null)
    setError(null)
    mint()
      .then((r) => { if (alive) setUrl(r.url) })
      .catch((e) => { if (alive) setError(e?.message ?? 'could not open the file') })
    return () => { alive = false }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  if (error) return <ErrorBox message={error} />
  if (!url) return <Loading />
  if (type?.startsWith('image/')) {
    return (
      <div className="class-image">
        <a href={url} target="_blank" rel="noreferrer"><img src={url} alt={title} /></a>
      </div>
    )
  }
  return (
    <div className="pdf-frame">
      <iframe src={url} title={title} />
    </div>
  )
}
