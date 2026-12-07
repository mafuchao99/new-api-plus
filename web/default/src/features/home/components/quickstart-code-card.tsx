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
import { Check, Copy, Terminal } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { cn } from '@/lib/utils'

type SnippetTab = 'claude_code' | 'openai' | 'anthropic' | 'curl'

interface QuickstartCodeCardProps {
  baseUrl: string
  sampleModel: string
  claudeModel: string
}

export function QuickstartCodeCard(props: QuickstartCodeCardProps) {
  const { t } = useTranslation()
  const [activeTab, setActiveTab] = useState<SnippetTab>('claude_code')
  const [copied, setCopied] = useState(false)

  const cleanOrigin = props.baseUrl.replace(/\/+$/, '')

  const snippets = useMemo<Record<SnippetTab, string>>(() => {
    return {
      claude_code: `# ${t('Configure Claude Code in one command')}
export ANTHROPIC_BASE_URL="${cleanOrigin}"
export ANTHROPIC_AUTH_TOKEN="sk-your-api-key"
export ANTHROPIC_MODEL="${props.claudeModel}"

claude`,
      openai: `import OpenAI from 'openai'

const client = new OpenAI({
  baseURL: '${cleanOrigin}/v1',
  apiKey: process.env.API_KEY,
})

const res = await client.chat.completions.create({
  model: '${props.sampleModel}',
  messages: [{ role: 'user', content: 'Hello!' }],
})`,
      anthropic: `import Anthropic from '@anthropic-ai/sdk'

const client = new Anthropic({
  baseURL: '${cleanOrigin}',
  apiKey: process.env.API_KEY,
})

const msg = await client.messages.create({
  model: '${props.claudeModel}',
  max_tokens: 1024,
  messages: [{ role: 'user', content: 'Hello!' }],
})`,
      curl: `curl ${cleanOrigin}/v1/chat/completions \\
  -H "Content-Type: application/json" \\
  -H "Authorization: Bearer sk-your-api-key" \\
  -d '{
    "model": "${props.sampleModel}",
    "messages": [{"role": "user", "content": "Hello!"}]
  }'`,
    }
  }, [cleanOrigin, props.claudeModel, props.sampleModel, t])

  const tabs: { id: SnippetTab; label: string }[] = [
    { id: 'claude_code', label: 'Claude Code' },
    { id: 'openai', label: 'OpenAI SDK' },
    { id: 'anthropic', label: 'Anthropic SDK' },
    { id: 'curl', label: 'cURL' },
  ]

  const currentCode = snippets[activeTab]

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(currentCode)
      setCopied(true)
      toast.success(t('Copied to clipboard'))
      window.setTimeout(() => setCopied(false), 1800)
    } catch {
      toast.error(t('Failed to copy'))
    }
  }

  return (
    <div className='bg-card/95 border-border/80 w-full overflow-hidden rounded-2xl border shadow-lg shadow-black/[0.04] backdrop-blur-sm dark:shadow-black/30'>
      {/* Header bar */}
      <div className='border-border/70 bg-muted/40 flex items-center justify-between gap-2 border-b px-4 py-2.5'>
        <div className='flex items-center gap-2'>
          <span className='flex items-center gap-1.5' aria-hidden='true'>
            <span className='size-2.5 rounded-full bg-rose-400/75' />
            <span className='size-2.5 rounded-full bg-amber-400/75' />
            <span className='size-2.5 rounded-full bg-emerald-400/75' />
          </span>
          <span className='text-muted-foreground ml-1 inline-flex items-center gap-1.5 font-mono text-[11px]'>
            <Terminal className='size-3' aria-hidden='true' />
            {t('1-Minute Quickstart')}
          </span>
        </div>

        <button
          type='button'
          onClick={handleCopy}
          className='text-muted-foreground hover:text-foreground hover:bg-background/80 inline-flex items-center gap-1 rounded-md px-2 py-1 text-[11px] font-medium transition-colors'
        >
          {copied ? (
            <>
              <Check className='size-3 text-emerald-500' aria-hidden='true' />
              <span className='text-emerald-600 dark:text-emerald-400'>
                {t('Copied')}
              </span>
            </>
          ) : (
            <>
              <Copy className='size-3' aria-hidden='true' />
              <span>{t('Copy')}</span>
            </>
          )}
        </button>
      </div>

      {/* Tab selector */}
      <div className='border-border/60 bg-muted/20 flex items-center gap-1 overflow-x-auto border-b px-3 py-1.5'>
        {tabs.map((tab) => (
          <button
            key={tab.id}
            type='button'
            onClick={() => setActiveTab(tab.id)}
            className={cn(
              'shrink-0 rounded-md px-2.5 py-1 text-xs font-medium transition-colors',
              activeTab === tab.id
                ? 'bg-background text-foreground shadow-xs'
                : 'text-muted-foreground hover:text-foreground'
            )}
          >
            {tab.label}
          </button>
        ))}
      </div>

      {/* Code viewport */}
      <div className='bg-zinc-950/[0.03] px-4 py-4 dark:bg-zinc-950/60'>
        <pre className='text-foreground/90 overflow-x-auto font-mono text-xs leading-relaxed'>
          <code>{currentCode}</code>
        </pre>
      </div>

      {/* Protocol compatibility footer */}
      <div className='border-border/60 bg-muted/25 text-muted-foreground flex flex-wrap items-center justify-between gap-2 border-t px-4 py-2 text-[11px]'>
        <span className='inline-flex items-center gap-1.5'>
          <span className='size-1.5 rounded-full bg-emerald-500' />
          {t('OpenAI · Anthropic · Gemini Native Protocols')}
        </span>
        <span className='font-mono opacity-80'>Prompt Cache · SSE</span>
      </div>
    </div>
  )
}
