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
import { cn } from '@/lib/utils'
import { getSuccessRateDotClass } from '../lib/format'

function getBarHeightClass(rate: number): string {
  if (rate >= 99) return 'h-3.5'
  if (rate >= 95) return 'h-3'
  if (rate >= 85) return 'h-2.5'
  return 'h-2'
}

export function MiniUptimeBars(props: {
  rates: number[]
  className?: string
}) {
  if (props.rates.length === 0) {
    return <span className='text-muted-foreground text-xs'>—</span>
  }

  const bars = props.rates.map((rate, offset) => ({
    key: `bucket-${props.rates.length - offset}-${rate}`,
    rate,
  }))

  return (
    <span
      className={cn(
        'inline-flex h-3.5 items-end gap-[2px] align-middle',
        props.className
      )}
      aria-hidden='true'
    >
      {bars.map((bar) => (
        <span
          key={bar.key}
          title={`${bar.rate.toFixed(1)}%`}
          className={cn(
            'w-[3px] rounded-full opacity-85',
            getBarHeightClass(bar.rate),
            getSuccessRateDotClass(bar.rate)
          )}
        />
      ))}
    </span>
  )
}
