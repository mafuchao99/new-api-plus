/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import type { LogOtherData, LogTimingBreakdown } from '../types'

export type TimingStageKey =
  | 'ingress'
  | 'gateway'
  | 'retry'
  | 'upstream_ttfb'
  | 'wait'
  | 'thinking'
  | 'output'

export interface TimingStage {
  key: TimingStageKey
  labelKey: string
  hintKey: string
  ms: number
  startMs: number
  pct: number
  startPct: number
  barClass: string
  dotClass: string
  alert?: 'warn' | 'danger'
}

export interface TimingDiagnosis {
  tone: 'ok' | 'info' | 'warn' | 'danger'
  messageKey: string
  params?: Record<string, string | number>
}

export function formatDurationMs(ms: number): string {
  if (!Number.isFinite(ms) || ms < 0) return '-'
  if (ms < 1000) return `${Math.round(ms)}ms`
  const sec = ms / 1000
  if (sec < 60) return `${sec.toFixed(2)}s`
  const minutes = Math.floor(sec / 60)
  const rem = sec % 60
  return `${minutes}m ${rem.toFixed(1)}s`
}

function clampNonNeg(v: number | undefined): number {
  if (v == null || !Number.isFinite(v) || v <= 0) return 0
  return Math.round(v)
}

/**
 * Returns real backend `other.timing` when recorded on the log entry.
 * Historical logs collected prior to timing instrumentation return null.
 */
export function resolveTimingBreakdown(
  other: LogOtherData | null | undefined
): LogTimingBreakdown | null {
  const real = other?.timing
  if (real && (real.total_ms ?? 0) > 0) {
    return real
  }
  return null
}

export function hasRenderableTimingStages(
  other: LogOtherData | null | undefined,
  isStream = true
): boolean {
  const breakdown = resolveTimingBreakdown(other)
  if (!breakdown) return false
  return buildTimingStages(breakdown, isStream).stages.length > 0
}

export function buildTimingStages(
  breakdown: LogTimingBreakdown,
  isStream = true
): { stages: TimingStage[]; totalMs: number } {
  const ingressMs = clampNonNeg(breakdown.ingress_ms)
  const gatewayMs = clampNonNeg(breakdown.gateway_ms)
  const retryMs = clampNonNeg(breakdown.retry_ms)
  const upstreamTtfbMs = clampNonNeg(breakdown.upstream_ttfb_ms)
  const waitMs = clampNonNeg(breakdown.wait_ms)
  const thinkingMs = clampNonNeg(breakdown.thinking_ms)
  const outputMs = clampNonNeg(breakdown.output_ms)
  const hasThinking = Boolean(breakdown.has_thinking) && thinkingMs > 0

  const sumMs =
    ingressMs +
    gatewayMs +
    retryMs +
    upstreamTtfbMs +
    waitMs +
    (hasThinking ? thinkingMs : 0) +
    outputMs
  const totalMs = Math.max(clampNonNeg(breakdown.total_ms), sumMs, 1)

  const rawStages: Array<{
    key: TimingStageKey
    labelKey: string
    hintKey: string
    ms: number
    barClass: string
    dotClass: string
    alert?: 'warn' | 'danger'
  }> = []

  if (ingressMs > 0) {
    rawStages.push({
      key: 'ingress',
      labelKey: 'Client Upload',
      hintKey: 'Request body upload & channel routing',
      ms: ingressMs,
      barClass: 'bg-slate-400 dark:bg-slate-500',
      dotClass: 'bg-slate-400 dark:bg-slate-500',
      alert: ingressMs >= 2000 ? 'warn' : undefined,
    })
  }

  if (gatewayMs > 0) {
    let gwAlert: 'warn' | 'danger' | undefined
    if (gatewayMs >= 500) {
      gwAlert = 'danger'
    } else if (gatewayMs >= 200) {
      gwAlert = 'warn'
    }
    rawStages.push({
      key: 'gateway',
      labelKey: 'Gateway Processing',
      hintKey: 'Parsing, token estimate, conversion & overrides',
      ms: gatewayMs,
      barClass: 'bg-indigo-500',
      dotClass: 'bg-indigo-500',
      alert: gwAlert,
    })
  }

  if (retryMs > 0) {
    rawStages.push({
      key: 'retry',
      labelKey: 'Channel Retry',
      hintKey: 'Time spent on prior failed upstream channel attempts',
      ms: retryMs,
      barClass: 'bg-rose-500',
      dotClass: 'bg-rose-500',
      alert: 'danger',
    })
  }

  if (upstreamTtfbMs > 0) {
    rawStages.push({
      key: 'upstream_ttfb',
      labelKey: 'Upstream Headers',
      hintKey: 'Upstream connection, queue & HTTP response headers',
      ms: upstreamTtfbMs,
      barClass: 'bg-cyan-500',
      dotClass: 'bg-cyan-500',
      alert: upstreamTtfbMs >= 2000 ? 'warn' : undefined,
    })
  }

  if (waitMs > 0) {
    rawStages.push({
      key: 'wait',
      labelKey: hasThinking ? 'Prefill & Implicit Thinking' : 'Upstream Wait / Reasoning',
      hintKey: hasThinking
        ? 'Prompt prefill and hidden reasoning before first thought token'
        : 'Prompt prefill and model reasoning before visible output',
      ms: waitMs,
      barClass: 'bg-amber-500',
      dotClass: 'bg-amber-500',
    })
  }

  if (hasThinking) {
    rawStages.push({
      key: 'thinking',
      labelKey: 'Visible Thinking',
      hintKey: 'Streaming reasoning summary / chain-of-thought phase',
      ms: thinkingMs,
      barClass: 'bg-violet-500',
      dotClass: 'bg-violet-500',
    })
  }

  if (outputMs > 0) {
    rawStages.push({
      key: 'output',
      labelKey: isStream ? 'Output Generation' : 'Response Transfer & Processing',
      hintKey: isStream
        ? 'Streaming final text or tool call output until completion'
        : 'Reading response body and forwarding to client',
      ms: outputMs,
      barClass: 'bg-emerald-500',
      dotClass: 'bg-emerald-500',
    })
  }

  let cursor = 0
  const stages: TimingStage[] = rawStages.map((item) => {
    const startMs = cursor
    cursor += item.ms
    const pct = Math.min(100, (item.ms / totalMs) * 100)
    const startPct = Math.min(100, (startMs / totalMs) * 100)
    return {
      ...item,
      startMs,
      pct,
      startPct,
    }
  })

  return { stages, totalMs }
}

export function diagnoseTimingBottleneck(
  breakdown: LogTimingBreakdown,
  totalMs: number,
  isStream = true
): TimingDiagnosis {
  const retryMs = clampNonNeg(breakdown.retry_ms)
  const hasGatewayField = breakdown.gateway_ms != null
  const gatewayMs = clampNonNeg(breakdown.gateway_ms)
  const ingressMs = clampNonNeg(breakdown.ingress_ms)
  const waitMs = clampNonNeg(breakdown.wait_ms)
  const thinkingMs = clampNonNeg(breakdown.thinking_ms)
  const outputMs = clampNonNeg(breakdown.output_ms)
  const upstreamTtfbMs = clampNonNeg(breakdown.upstream_ttfb_ms)

  if (retryMs > 0) {
    return {
      tone: 'danger',
      messageKey:
        'Upstream retry occurred, adding {{duration}} in retry overhead.',
      params: { duration: formatDurationMs(retryMs) },
    }
  }
  if (gatewayMs >= 500) {
    return {
      tone: 'danger',
      messageKey:
        'Local gateway processing took {{duration}}. Check large payload conversion or overrides.',
      params: { duration: formatDurationMs(gatewayMs) },
    }
  }
  if (ingressMs >= 2000) {
    return {
      tone: 'warn',
      messageKey:
        'Request ingress & routing took {{duration}} (possible large request body or slow uplink).',
      params: { duration: formatDurationMs(ingressMs) },
    }
  }
  if (upstreamTtfbMs >= 2500) {
    return {
      tone: 'warn',
      messageKey:
        'Upstream response header wait took {{duration}} (possible upstream queue or failover).',
      params: { duration: formatDurationMs(upstreamTtfbMs) },
    }
  }

  const reasoningShare = Math.round(((waitMs + thinkingMs) / Math.max(totalMs, 1)) * 100)
  if (reasoningShare >= 55) {
    return {
      tone: 'info',
      messageKey:
        'Prefill & model reasoning account for {{pct}}% of total time — normal for reasoning models.',
      params: { pct: reasoningShare },
    }
  }

  const outputShare = Math.round((outputMs / Math.max(totalMs, 1)) * 100)
  if (isStream && outputShare >= 55) {
    return {
      tone: 'ok',
      messageKey: hasGatewayField
        ? 'Streaming output generation accounts for {{pct}}% of total time; gateway overhead is minimal.'
        : 'Streaming output generation accounts for {{pct}}% of total time.',
      params: { pct: outputShare },
    }
  }

  if (hasGatewayField) {
    return {
      tone: 'ok',
      messageKey:
        'Timing is balanced across stages with low gateway overhead ({{duration}}).',
      params: { duration: formatDurationMs(gatewayMs) },
    }
  }

  return {
    tone: 'ok',
    messageKey: 'Timing is balanced across stages.',
  }
}
