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
import type {
  RoutePricingLine,
  RoutePricingModel,
  RoutePricingPriceItem,
} from '../types'

export function getLowestLineRatio(model: RoutePricingModel) {
  const ratios = model.lines
    .map((line) => line.ratio)
    .filter((ratio): ratio is number => typeof ratio === 'number' && ratio > 0)
  if (ratios.length === 0) return null
  return Math.min(...ratios)
}

export function getLowestPerRequestPrice(model: RoutePricingModel) {
  const prices = model.lines
    .filter((line) => line.billing_mode === 'per_request')
    .map((line) => line.per_request_price)
    .filter((price): price is number => typeof price === 'number' && price > 0)
  if (prices.length === 0) return null
  return Math.min(...prices)
}

export function hasExpressionLine(model: RoutePricingModel) {
  return model.lines.some(
    (line) => line.billing_mode === 'expression' || Boolean(line.billing_expr)
  )
}

export function getOfficialPriceItem(
  model: RoutePricingModel,
  type: string
): RoutePricingPriceItem | undefined {
  return model.official_price_items.find((item) => item.type === type)
}

export function getEffectivePriceItem(
  line: RoutePricingLine | null,
  type: string
): RoutePricingPriceItem | undefined {
  return line?.price_items.find((item) => item.type === type)
}

export function pickFeaturedLine(
  model: RoutePricingModel,
  activeRouteId: string
): RoutePricingLine | null {
  if (model.lines.length === 0) return null
  if (activeRouteId !== 'all') {
    const exact = model.lines.find((line) => line.id === activeRouteId)
    if (exact) return exact
  }
  const scored = [...model.lines].sort((a, b) => {
    const aScore =
      a.ratio ??
      a.per_request_price ??
      a.expression_multiplier ??
      Number.MAX_VALUE
    const bScore =
      b.ratio ??
      b.per_request_price ??
      b.expression_multiplier ??
      Number.MAX_VALUE
    if (aScore !== bScore) return aScore - bScore
    if (a.is_default !== b.is_default) return a.is_default ? -1 : 1
    return a.sort - b.sort
  })
  return scored[0] ?? model.lines[0]
}

export function formatRatioCompact(value?: number | null): string {
  if (value == null) return '-'
  return `${value.toFixed(3).replace(/0+$/, '').replace(/\.$/, '')}x`
}
