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

import { useTranslation } from 'react-i18next'

import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
} from '@/components/ui/select'

import type { RouteSwitchLineOption } from '../types'

type SourceLineSelectProps = {
  id: string
  lines: RouteSwitchLineOption[]
  sourceLineId: number
  sourceLineName?: string
  legacyChannel?: { id: number; name: string }
  legacySelected: boolean
  invalid?: boolean
  onChange: (lineId: number, channelId: number) => void
}

export function SourceLineSelect({
  id,
  lines,
  sourceLineId,
  sourceLineName,
  legacyChannel,
  legacySelected,
  invalid,
  onChange,
}: SourceLineSelectProps) {
  const { t } = useTranslation()
  const legacyLabel = legacyChannel
    ? t('Legacy channel: {{name}}', { name: legacyChannel.name })
    : ''
  const selectedName = legacySelected
    ? legacyLabel
    : lines.find((line) => line.id === sourceLineId)?.name || sourceLineName

  return (
    <Select
      value={legacySelected ? 'legacy' : String(sourceLineId || '')}
      disabled={!legacyChannel && lines.length === 0}
      onValueChange={(value) => {
        if (!value) return
        if (value === 'legacy' && legacyChannel) {
          onChange(0, legacyChannel.id)
        } else {
          onChange(Number(value), 0)
        }
      }}
    >
      <SelectTrigger id={id} className='w-full' aria-invalid={invalid}>
        <span
          data-slot='select-value'
          className='flex flex-1 truncate text-left'
        >
          {selectedName || t('Select source route line')}
        </span>
      </SelectTrigger>
      <SelectContent alignItemWithTrigger={false}>
        <SelectGroup>
          {legacyChannel && (
            <SelectItem value='legacy'>{legacyLabel}</SelectItem>
          )}
          {lines.map((line) => (
            <SelectItem key={line.id} value={String(line.id)}>
              {line.name}
            </SelectItem>
          ))}
        </SelectGroup>
      </SelectContent>
    </Select>
  )
}
