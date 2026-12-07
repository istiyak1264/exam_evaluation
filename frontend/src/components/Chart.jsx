import { useEffect, useRef } from 'react'
import * as echarts from 'echarts/core'
import { BarChart, PieChart } from 'echarts/charts'
import {
  AriaComponent, DataZoomComponent, GridComponent, LegendComponent,
  TitleComponent, ToolboxComponent, TooltipComponent,
} from 'echarts/components'
import { SVGRenderer } from 'echarts/renderers'
import { t } from '../i18n'

// Dashboard charts in the manner of CTFd's admin statistics page: Apache
// ECharts, a title in the top-left corner, a toolbox to zoom and save the
// chart as an image, axis tooltips and doughnut breakdowns with a legend.
echarts.use([
  BarChart, PieChart, AriaComponent, DataZoomComponent, GridComponent, LegendComponent,
  TitleComponent, ToolboxComponent, TooltipComponent, SVGRenderer,
])

// The portal's own palette: green and gold first, then supporting tones.
export const PALETTE = ['#0a5c43', '#c19a3f', '#2f7fa8', '#b42318', '#6b4fa0', '#4c8c2b', '#d97706', '#4c5a54']

const FONT = '"Segoe UI", Roboto, "Helvetica Neue", Arial, "Noto Sans Bengali", "Nirmala UI", sans-serif'

function base(title) {
  return {
    color: PALETTE,
    textStyle: { fontFamily: FONT, color: '#131f1a' },
    aria: { enabled: true },
    title: { left: 'left', text: t(title), textStyle: { fontSize: 15, fontWeight: 700, color: '#082b1f' } },
    toolbox: {
      show: true,
      right: 4,
      feature: { saveAsImage: { title: t('Save as image'), name: title.toLowerCase().replace(/\W+/g, '-') } },
    },
    tooltip: { confine: true },
  }
}

// noData puts a quiet "No data yet." in the middle of an empty chart, so
// the card keeps its axes or ring instead of collapsing to a blank box.
function noData(o) {
  o.title = [o.title, {
    text: t('No data yet.'), left: 'center', top: 'middle',
    textStyle: { fontSize: 13, fontWeight: 'normal', fontStyle: 'italic', color: '#4c5a54' },
  }]
  return o
}

// barOption: one series of bars over named categories (CTFd's "Solve Counts").
// zoom adds a slider and wheel zoom for long category lists.
export function barOption({ title, categories, values, name, zoom = false, percent = false, rotate = 0, colorByItem = false, tooltip }) {
  const o = base(title)
  o.toolbox.feature = { dataZoom: { yAxisIndex: 'none', title: { zoom: t('Zoom'), back: t('Reset zoom') } }, ...o.toolbox.feature }
  o.tooltip = { ...o.tooltip, trigger: 'axis', axisPointer: { type: 'shadow' }, ...(tooltip ? { formatter: tooltip } : {}) }
  o.grid = { left: 8, right: 16, top: 52, bottom: zoom ? 56 : 8, containLabel: true }
  o.xAxis = {
    type: 'category',
    data: categories,
    axisTick: { alignWithLabel: true },
    axisLabel: { interval: 0, rotate, hideOverlap: true },
    axisLine: { lineStyle: { color: '#8a958f' } },
  }
  o.yAxis = {
    type: 'value',
    minInterval: 1,
    max: percent ? 100 : undefined,
    axisLabel: percent ? { formatter: '{value}%' } : {},
    splitLine: { lineStyle: { color: '#ebe7dd' } },
  }
  if (zoom) {
    o.dataZoom = [
      { type: 'slider', show: true, start: 0, end: 100, height: 18, bottom: 8 },
      { type: 'inside', start: 0, end: 100 },
    ]
  }
  o.series = [{
    name: t(name),
    type: 'bar',
    barMaxWidth: 48,
    data: colorByItem ? values.map((v, i) => ({ value: v, itemStyle: { color: PALETTE[i % PALETTE.length] } })) : values,
    itemStyle: { borderRadius: [2, 2, 0, 0] },
    emphasis: { focus: 'series' },
    label: { show: true, position: 'top', color: '#4c5a54', formatter: percent ? '{c}%' : '{c}' },
  }]
  return values.some((v) => v > 0) ? o : noData(o)
}

// pieOption: a doughnut with a scrolling legend (CTFd's "Category Breakdown").
export function pieOption({ title, items, name, colors }) {
  const o = base(title)
  o.tooltip = { ...o.tooltip, trigger: 'item', formatter: '{b}: {c} ({d}%)' }
  o.legend = { type: 'scroll', orient: 'vertical', top: 'middle', right: 4, data: items.map((i) => i.name) }
  o.series = [{
    name: t(name),
    type: 'pie',
    radius: ['38%', '68%'],
    center: ['38%', '55%'],
    avoidLabelOverlap: false,
    itemStyle: { borderColor: '#fff', borderWidth: 2 },
    label: { show: false, position: 'center' },
    emphasis: { label: { show: true, fontSize: 18, fontWeight: 'bold', formatter: '{c}\n{b}' } },
    labelLine: { show: false },
    data: items,
    ...(colors ? { color: colors } : {}),
  }]
  if (!items.some((i) => i.value > 0)) {
    // An empty grey ring, without a legend of zeros.
    o.legend.show = false
    o.series[0].center = ['50%', '55%']
    o.series[0].data = [{ name: '', value: 1, itemStyle: { color: '#ebe7dd' }, tooltip: { show: false }, emphasis: { disabled: true } }]
    o.series[0].itemStyle.borderWidth = 0
    return noData(o)
  }
  // On a narrow card the legend moves under the doughnut instead of beside it.
  o.narrow = {
    legend: { orient: 'horizontal', top: 'auto', bottom: 0, left: 'center', right: 'auto' },
    series: [{ center: ['50%', '44%'], radius: ['30%', '56%'] }],
  }
  return o
}

// ringOption: a small doughnut with its headline figure in the middle, for
// the dashboard's summary tiles. items: [{ name, value, color }]; an item with
// display overrides the tooltip value; track: true is the unfilled rest of the ring and shows no tooltip.
export function ringOption({ items, center }) {
  const TRACK = '#ebe7dd'
  const empty = !items.some((i) => !i.track && i.value > 0)
  const data = empty
    ? [{ name: '', value: 1, itemStyle: { color: TRACK }, tooltip: { show: false }, emphasis: { disabled: true } }]
    : items.filter((i) => i.value > 0).map((i) => ({
      name: i.track ? '' : t(i.name),
      value: i.value,
      display: i.display,
      itemStyle: { color: i.track ? TRACK : i.color },
      ...(i.track ? { tooltip: { show: false }, emphasis: { disabled: true } } : {}),
    }))
  return {
    textStyle: { fontFamily: FONT, color: '#131f1a' },
    aria: { enabled: true },
    title: {
      text: center,
      left: 'center',
      top: 'middle',
      textStyle: { fontFamily: 'Georgia, "Times New Roman", serif', fontSize: 22, fontWeight: 700, color: '#082b1f' },
    },
    tooltip: { trigger: 'item', confine: true, formatter: (p) => `${p.name}: ${p.data.display ?? p.value}` },
    series: [{
      type: 'pie',
      radius: ['64%', '88%'],
      center: ['50%', '50%'],
      startAngle: 90,
      avoidLabelOverlap: false,
      itemStyle: { borderColor: '#fff', borderWidth: empty ? 0 : 2 },
      label: { show: false },
      labelLine: { show: false },
      emphasis: { scale: true, scaleSize: 4 },
      data,
    }],
  }
}

// Chart renders an ECharts option and keeps it sized to its card.
export function Chart({ option, height = 320, label }) {
  const el = useRef(null)
  const chart = useRef(null)

  const narrow = useRef(null)
  const current = useRef(option)

  // apply draws the option, with its narrow layout when the card is small.
  const apply = (force) => {
    const c = chart.current
    if (!c) return
    const isNarrow = !!current.current.narrow && el.current.clientWidth < 480
    if (!force && isNarrow === narrow.current) return
    narrow.current = isNarrow
    const { narrow: small, ...opt } = current.current
    c.setOption(opt, true)
    if (isNarrow) c.setOption(small)
  }

  useEffect(() => {
    chart.current = echarts.init(el.current, null, { renderer: 'svg' })
    apply(true)
    const ro = new ResizeObserver(() => {
      chart.current?.resize()
      apply(false)
    })
    ro.observe(el.current)
    return () => {
      ro.disconnect()
      chart.current?.dispose()
      chart.current = null
    }
  }, [])

  useEffect(() => {
    current.current = option
    apply(true)
  }, [option])

  // translate="no": the labels are already in the interface language, and the
  // page translator must not rewrite text ECharts manages itself.
  return <div ref={el} className="chart" style={{ height }} translate="no" role="img" aria-label={label ? t(label) : undefined} />
}
