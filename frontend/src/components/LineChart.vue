<template>
  <div ref="el" class="chart-box" :style="{ height: height + 'px' }"></div>
</template>

<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import * as echarts from 'echarts/core'
import { LineChart as ELineChart, BarChart, ScatterChart } from 'echarts/charts'
import {
  GridComponent, TooltipComponent, LegendComponent, DataZoomComponent, GraphicComponent,
} from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import type { EChartsType } from 'echarts/core'
import { fmtClock, fmtDay, fmtNum } from '../utils'

echarts.use([
  ELineChart, BarChart, ScatterChart,
  GridComponent, TooltipComponent, LegendComponent, DataZoomComponent, GraphicComponent,
  CanvasRenderer,
])

export interface ChartSeries {
  name: string
  color: string
  colorDark?: string
  unit?: string
  digits?: number
  data: Array<[number, number | null]>
  yAxisIndex?: number
}

const props = withDefaults(
  defineProps<{
    series: ChartSeries[]
    type?: 'line' | 'area' | 'bar' | 'scatter'
    height?: number
    yAxes?: Array<{ name?: string; min?: number; max?: number }>
    emptyText?: string
  }>(),
  {
    type: 'line',
    height: 340,
    emptyText: '所选时间范围内暂无数据',
    yAxes: () => [{}],
  },
)

const el = ref<HTMLDivElement>()
let chart: EChartsType | null = null
let ro: ResizeObserver | null = null
let mo: MutationObserver | null = null
let dark = false

function detectTheme() {
  dark = document.documentElement.classList.contains('mdui-theme-dark')
}

function axisColors() {
  return {
    text: dark ? '#a9b6c6' : '#6a7789',
    label: dark ? '#e3eaf3' : '#1b2533',
    grid: dark ? 'rgba(255,255,255,.08)' : 'rgba(24, 38, 58, .07)',
    tooltipBg: dark ? 'rgba(28,36,48,.95)' : 'rgba(255,255,255,.98)',
  }
}

function buildOption(): any {
  const c = axisColors()
  const all = props.series || []
  const first = all.find((s) => s.data?.length)
  const spanMs = first && first.data.length > 1
    ? Number(first.data[first.data.length - 1][0]) - Number(first.data[0][0])
    : 0
  const multiDay = spanMs > 36 * 3600 * 1000

  const series: any[] = all.map((s) => {
    const color = dark ? (s.colorDark || s.color) : s.color
    const base: any = {
      name: s.name,
      type: props.type === 'area' ? 'line' : props.type,
      data: s.data,
      yAxisIndex: s.yAxisIndex || 0,
      itemStyle: { color, borderRadius: props.type === 'bar' ? [4, 4, 0, 0] : 0 },
      emphasis: { focus: 'series' },
    }
    if (props.type === 'line' || props.type === 'area') {
      base.smooth = 0.28
      base.symbol = 'circle'
      base.showSymbol = false
      base.lineStyle = { width: 2.2 }
      base.sampling = 'lttb'
      base.connectNulls = false
    }
    if (props.type === 'area') {
      base.areaStyle = {
        opacity: 0.18,
        color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
          { offset: 0, color },
          { offset: 1, color: 'rgba(255,255,255,0)' },
        ]),
      }
    }
    if (props.type === 'bar') {
      base.barMaxWidth = 16
      base.barGap = '12%'
    }
    if (props.type === 'scatter') {
      base.symbolSize = 6
    }
    return base
  })

  const yAxes = (props.yAxes && props.yAxes.length ? props.yAxes : [{}]).map((y) => ({
    type: 'value' as const,
    name: y.name,
    min: y.min,
    max: y.max,
    scale: true,
    nameTextStyle: { color: c.text, fontSize: 10.5, padding: [0, 0, 0, -4] },
    axisLabel: { color: c.text, fontSize: 11 },
    splitLine: { lineStyle: { color: c.grid } },
  }))

  const hasData = all.some((s) => s.data.length > 0)

  return {
    color: all.map((s) => (dark ? (s.colorDark || s.color) : s.color)),
    animationDuration: 420,
    grid: {
      left: 14,
      right: 18,
      top: all.length > 1 ? 46 : 26,
      bottom: spanMs > 0 && maxLen(all) > 120 ? 64 : 30,
      containLabel: true,
    },
    legend: all.length > 1
      ? {
          top: 2,
          right: 4,
          icon: 'circle',
          itemWidth: 8,
          itemHeight: 8,
          itemGap: 16,
          textStyle: { color: c.label, fontSize: 11.5 },
        }
      : undefined,
    tooltip: {
      trigger: 'axis',
      backgroundColor: c.tooltipBg,
      borderColor: c.grid,
      borderWidth: 1,
      padding: [10, 12],
      textStyle: { color: c.label, fontSize: 12 },
      axisPointer: {
        type: props.type === 'bar' ? 'shadow' : 'line',
        lineStyle: { color: c.text, opacity: 0.35 },
      },
      formatter: (params: any) => {
        const list = Array.isArray(params) ? params : [params]
        if (!list.length) return ''
        const ts = Number(list[0].value?.[0] ?? 0)
        const head = `${fmtDay(ts)} ${fmtClock(ts)}`
        const rows = list
          .map((p: any) => {
            const meta = all.find((s) => s.name === p.seriesName)
            const digits = meta?.digits ?? 1
            const unit = meta?.unit || ''
            const val = p.value?.[1]
            return `<div style="display:flex;align-items:center;gap:8px;margin-top:6px">
              <span style="width:8px;height:8px;border-radius:50%;background:${p.color}"></span>
              <span style="opacity:.72">${p.seriesName}</span>
              <b style="margin-left:auto">${fmtNum(val, digits)}${unit ? ' ' + unit : ''}</b>
            </div>`
          })
          .join('')
        return `<div style="font-size:11.5px;opacity:.6">${head}</div>${rows}`
      },
    },
    xAxis: {
      type: 'time',
      boundaryGap: props.type === 'bar',
      axisLine: { show: false },
      axisTick: { show: false },
      axisLabel: {
        color: c.text,
        fontSize: 11,
        hideOverlap: true,
        formatter: (v: number) => (multiDay ? `${fmtDay(v).slice(5)} ${fmtClock(v).slice(0, 5)}` : fmtClock(v).slice(0, 5)),
      },
      splitLine: { show: false },
    },
    yAxis: yAxes,
    dataZoom: hasData && maxLen(all) > 120
      ? [
          { type: 'inside', throttle: 60 },
          {
            type: 'slider',
            height: 18,
            bottom: 12,
            borderColor: 'transparent',
            backgroundColor: dark ? 'rgba(255,255,255,.06)' : 'rgba(24,38,58,.04)',
            fillerColor: dark ? 'rgba(120,160,255,.18)' : 'rgba(47,111,237,.16)',
            handleStyle: { color: dark ? '#8db7ff' : '#2f6fed' },
            textStyle: { color: c.text, fontSize: 10 },
          },
        ]
      : [],
    series,
    graphic: hasData
      ? []
      : [
          {
            type: 'text',
            left: 'center',
            top: 'middle',
            style: { text: props.emptyText, fill: c.text, fontSize: 13 },
          },
        ],
  }
}

function maxLen(list: ChartSeries[]) {
  return list.reduce((n, s) => Math.max(n, s.data?.length || 0), 0)
}

function render() {
  if (!chart) return
  chart.setOption(buildOption(), true)
  chart.resize()
}

function onResize() {
  chart?.resize()
}

function getDataURL() {
  return chart?.getDataURL({ type: 'png', pixelRatio: 2, backgroundColor: dark ? '#1b2028' : '#ffffff' }) || ''
}

defineExpose({ getDataURL, resize: onResize })

onMounted(async () => {
  detectTheme()
  await nextTick()
  if (!el.value) return
  chart = echarts.init(el.value)
  render()
  ro = new ResizeObserver(() => chart?.resize())
  ro.observe(el.value)
  mo = new MutationObserver(() => {
    detectTheme()
    render()
  })
  mo.observe(document.documentElement, { attributes: true, attributeFilter: ['class'] })
})

onBeforeUnmount(() => {
  ro?.disconnect()
  mo?.disconnect()
  chart?.dispose()
  chart = null
})

watch(() => [props.series, props.type, props.height, props.yAxes], render, { deep: true })
</script>
