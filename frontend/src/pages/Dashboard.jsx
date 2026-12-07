import { useMemo } from 'react'
import { api } from '../api'
import { Chart, PALETTE, barOption, pieOption, ringOption } from '../components/Chart'
import { Loading, Note, useFetch } from '../components/ui'
import { t, useLang } from '../i18n'

const STAGES = ['REGISTERED', 'ASSIGNED', 'EVAL_PENDING', 'THIRD_REVIEW', 'RESOLVED']
const GRADES = ['A', 'B', 'C', 'D', 'E', 'F']
const GRADE_COLORS = ['#05603a', '#4c8c2b', '#2f7fa8', '#c19a3f', '#d97706', '#b42318']
const METHODS = { AVERAGE_OF_TWO: 'Average of two', MEDIAN_OF_THREE: 'Median of three', ADMIN_OVERRIDE: 'Board override' }
const BANDS = ['0–9', '10–19', '20–29', '30–39', '40–49', '50–59', '60–69', '70–79', '80–89', '90–100']

// Course codes and titles are typed by people: escape them for the HTML tooltip.
const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c])
const words = (s) => s.replace(/_/g, ' ').toLowerCase()

function ChartCard({ option, label, height, wide }) {
  return (
    <div className={`card chart-card${wide ? ' wide' : ''}`}>
      <Chart option={option} label={label} height={height} />
    </div>
  )
}

export default function Dashboard() {
  const { data, error, loading } = useFetch(() => api.stats(), [])
  const { lang } = useLang()

  const charts = useMemo(() => {
    if (!data) return null
    const byStatus = data.scripts_by_status ?? {}
    const users = Object.entries(data.users_by_role ?? {}).map(([role, n]) => ({ name: t(words(role)), value: n }))
    const grades = GRADES.map((g) => ({ name: g, value: data.grades?.[g] ?? 0 }))
    const methods = Object.entries(data.methods ?? {}).map(([m, n]) => ({ name: t(METHODS[m] ?? words(m)), value: n }))
    const outcome = [{ name: t('Passed'), value: data.passed ?? 0 }, { name: t('Below the pass mark'), value: data.failed ?? 0 }]
    const spread = data.score_distribution ?? []
    const courses = data.courses ?? []
    const total = Object.values(byStatus).reduce((a, b) => a + b, 0)
    const resolved = data.results_resolved ?? 0
    const rate = Number(data.third_review_rate ?? 0)
    const third = Math.round((rate * total) / 100)
    const mean = Math.min(100, Math.max(0, Number(data.average_final_marks ?? 0)))
    const one = (x) => Number(x ?? 0).toFixed(1)

    // Summary tiles: each figure as a doughnut with the number in the middle.
    const tiles = [
      {
        label: 'Scripts registered',
        option: ringOption({
          center: String(total),
          items: STAGES.map((st, i) => ({ name: words(st), value: byStatus[st] ?? 0, color: PALETTE[i % PALETTE.length] })),
        }),
      },
      {
        label: 'Results resolved',
        option: ringOption({
          center: String(resolved),
          items: [{ name: 'resolved', value: resolved, color: PALETTE[0] }, { track: true, value: Math.max(0, total - resolved) }],
        }),
      },
      {
        label: 'Sent to third review',
        option: ringOption({
          center: `${one(rate)}%`,
          items: [{ name: 'third review', value: third, color: '#b42318' }, { track: true, value: Math.max(0, total - third) }],
        }),
      },
      {
        label: 'Mean final mark',
        option: ringOption({
          center: one(data.average_final_marks),
          items: [{ name: 'Mean final mark', value: mean, color: PALETTE[1], display: `${one(mean)} / 100` }, { track: true, value: 100 - mean }],
        }),
      },
    ]

    return {
      tiles,
      pipeline: barOption({
        title: 'Scripts by stage',
        name: 'Scripts',
        categories: STAGES.map((s) => t(words(s))),
        values: STAGES.map((s) => byStatus[s] ?? 0),
        colorByItem: true,
      }),
      accounts: pieOption({ title: 'Accounts by role', name: 'Accounts', items: users }),
      spread: barOption({ title: 'Final mark distribution', name: 'Results', categories: BANDS, values: BANDS.map((_, i) => spread[i] ?? 0) }),
      grades: pieOption({ title: 'Grade breakdown', name: 'Grade', items: grades, colors: GRADE_COLORS }),
      outcome: pieOption({ title: 'Pass and fail', name: 'Results', items: outcome, colors: [PALETTE[0], '#b42318'] }),
      methods: pieOption({ title: 'How results were reached', name: 'Results', items: methods }),
      courses: barOption({
          title: 'Resolved by course',
          name: 'Resolved',
          categories: courses.map((c) => c.code),
          values: courses.map((c) => (c.scripts ? Math.round((c.resolved / c.scripts) * 100) : 0)),
          percent: true,
          zoom: courses.length > 8,
          rotate: courses.length > 12 ? 40 : 0,
          tooltip: (params) => {
            const c = courses[params[0].dataIndex]
            const avg = c.average_final_marks == null ? '—' : Number(c.average_final_marks).toFixed(1)
            return `<strong>${esc(c.code)}</strong> ${esc(c.title)}<br/>${t('Resolved')}: ${c.resolved} / ${c.scripts} (${params[0].value}%)<br/>${t('Mean final mark')}: ${avg}`
          },
        }),
    }
    // lang: rebuild the labels when the interface language changes
  }, [data, lang])

  if (loading) return <Loading />
  if (error) return <Note kind="danger">{error}</Note>
  if (!data || !charts) return null

  return (
    <div className="stack">
      <div className="page-head">
        <div>
          <h1>Examination overview</h1>
          <p>Live position of every script in the double-blind pipeline. The third-examiner rule fires automatically at a gap of 13 marks or more.</p>
        </div>
      </div>

      <div className="kpi-grid">
        {charts.tiles.map((k) => (
          <div className="card kpi kpi-ring" key={k.label}>
            <Chart option={k.option} label={k.label} height={140} />
            <span className="l">{k.label}</span>
          </div>
        ))}
      </div>

      <div className="chart-grid">
        <ChartCard option={charts.pipeline} label="Scripts by stage" />
        <ChartCard option={charts.accounts} label="Accounts by role" />
        <ChartCard option={charts.spread} label="Final mark distribution" />
        <ChartCard option={charts.grades} label="Grade breakdown" />
        <ChartCard option={charts.outcome} label="Pass and fail" />
        <ChartCard option={charts.methods} label="How results were reached" />
        <ChartCard option={charts.courses} label="Resolved by course" height={360} wide />
      </div>
    </div>
  )
}
