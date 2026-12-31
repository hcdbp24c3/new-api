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
import { AlertTriangle, Check, ChevronsUpDown, Plus } from 'lucide-react'
import { useId, useMemo, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandSeparator,
} from '@/components/ui/command'
import { Input } from '@/components/ui/input'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { cn } from '@/lib/utils'

import {
  getChannelEndpointOptions,
  looksLikeEndpointUrl,
  matchChannelEndpoint,
  type ChannelEndpointOption,
} from '../../lib/endpoint-options'

type ChannelEndpointFieldProps = {
  type: number
  value: string
  onChange: (value: string) => void
  disabled?: boolean
  required?: boolean
  invalid?: boolean
  id?: string
}

const CUSTOM_VALUE = '__custom__'

function EndpointChip(props: { children: ReactNode; tone?: 'plan' }) {
  return (
    <span
      className={cn(
        'shrink-0 rounded-sm px-1.5 py-0.5 text-[11px] font-medium whitespace-nowrap',
        props.tone === 'plan'
          ? 'bg-violet-100 text-violet-700 dark:bg-violet-500/15 dark:text-violet-300'
          : 'bg-muted text-muted-foreground'
      )}
    >
      {props.children}
    </span>
  )
}

function EndpointOptionRow(props: {
  option: ChannelEndpointOption
  selected: boolean
  onSelect: () => void
}) {
  const { t } = useTranslation()
  return (
    <CommandItem
      value={`${props.option.label} ${props.option.host ?? ''} ${props.option.value}`}
      onSelect={props.onSelect}
      className='items-start gap-2 py-1.5'
    >
      <span className='mt-0.5 flex size-4 shrink-0 items-center justify-center'>
        {props.selected && <Check className='size-3.5' />}
      </span>
      <span className='min-w-0 flex-1'>
        <span className='flex items-center gap-1.5'>
          <span className='text-sm font-medium'>{t(props.option.label)}</span>
          <EndpointChip tone={props.option.kind === 'plan' ? 'plan' : undefined}>
            {props.option.kind === 'plan'
              ? t('Subscription plan')
              : t('Pay as you go')}
          </EndpointChip>
        </span>
        {props.option.host && (
          <span className='text-muted-foreground block font-mono text-xs'>
            {props.option.host}
          </span>
        )}
        {props.option.note && (
          <span className='text-muted-foreground/80 block text-[11px]'>
            {t(props.option.note)}
          </span>
        )}
      </span>
    </CommandItem>
  )
}

/**
 * One endpoint field for channel types that offer presets.
 *
 * The stored value stays the plain `base_url` string: a preset URL, a
 * subscription-plan token (`kimi-coding-plan` and friends, which the backend
 * resolves per protocol), or a URL the administrator typed.
 */
export function ChannelEndpointField(props: ChannelEndpointFieldProps) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [customIntent, setCustomIntent] = useState(false)
  const inputId = useId()
  const listId = useId()

  const options = useMemo(
    () => getChannelEndpointOptions(props.type),
    [props.type]
  )
  const payAsYouGo = options.filter((option) => option.kind === 'payg')
  const plans = options.filter((option) => option.kind === 'plan')
  const matchedPreset = matchChannelEndpoint(props.type, props.value)
  // A custom endpoint wins over a preset: choosing it while a preset is
  // selected must open the URL input, not keep showing the preset.
  const custom =
    customIntent || (!matchedPreset && looksLikeEndpointUrl(props.value))
  const matched = custom ? undefined : matchedPreset
  const unknown = !custom && !matched && Boolean(props.value.trim())

  const selectPreset = (option: ChannelEndpointOption) => {
    props.onChange(option.value)
    setCustomIntent(false)
    setOpen(false)
  }

  const startCustom = () => {
    setCustomIntent(true)
    setOpen(false)
  }

  const fieldId = props.id ?? inputId

  const menu = (
    <PopoverContent align='start' className='w-[min(22rem,90vw)] p-0'>
      <Command id={listId} className='bg-transparent'>
        <CommandInput placeholder={t('Search endpoints...')} />
        <CommandList>
          <CommandEmpty>{t('No endpoints match')}</CommandEmpty>
          {payAsYouGo.length > 0 && (
            <CommandGroup heading={t('Pay as you go')}>
              {payAsYouGo.map((option) => (
                <EndpointOptionRow
                  key={option.value}
                  option={option}
                  selected={matched?.value === option.value}
                  onSelect={() => selectPreset(option)}
                />
              ))}
            </CommandGroup>
          )}
          {plans.length > 0 && (
            <CommandGroup heading={t('Subscription plan')}>
              {plans.map((option) => (
                <EndpointOptionRow
                  key={option.value}
                  option={option}
                  selected={matched?.value === option.value}
                  onSelect={() => selectPreset(option)}
                />
              ))}
            </CommandGroup>
          )}
          <CommandSeparator />
          <CommandGroup>
            <CommandItem
              value={CUSTOM_VALUE}
              onSelect={startCustom}
              onClick={startCustom}
            >
              <Plus className='size-3.5' />
              <span className='text-sm'>{t('Custom endpoint')}</span>
            </CommandItem>
          </CommandGroup>
        </CommandList>
      </Command>
    </PopoverContent>
  )

  return (
    <div className='space-y-2'>
      <label
        htmlFor={fieldId}
        className='flex items-center gap-1 text-sm leading-none font-medium'
      >
        {t('Endpoint')}
        {props.required && <span className='text-destructive'>*</span>}
      </label>

      {custom ? (
        <div className='space-y-2'>
          <Input
            id={fieldId}
            value={props.value}
            disabled={props.disabled}
            aria-invalid={props.invalid || undefined}
            placeholder='https://your-proxy.example.com'
            className='font-mono text-xs'
            onChange={(event) => props.onChange(event.target.value)}
          />
          <div className='flex flex-wrap items-center gap-2'>
            <button
              type='button'
              disabled={props.disabled}
              className='text-primary text-xs underline-offset-2 hover:underline disabled:opacity-50'
              onClick={() => setCustomIntent(false)}
            >
              {t('Choose preset')}
            </button>
          </div>
        </div>
      ) : (
        <Popover open={open} onOpenChange={setOpen}>
          <PopoverTrigger
            render={
              <button
                type='button'
                id={fieldId}
                disabled={props.disabled}
                aria-invalid={props.invalid || undefined}
                aria-controls={listId}
                className={cn(
                  'border-input dark:bg-input/30 flex h-8 w-full min-w-0 items-center justify-between gap-2 rounded-lg border bg-transparent px-2.5 text-left text-sm transition-colors',
                  'focus-visible:border-ring focus-visible:ring-ring/50 focus-visible:ring-3 focus-visible:outline-none',
                  'disabled:cursor-not-allowed disabled:opacity-50',
                  'aria-invalid:border-destructive aria-invalid:ring-destructive/20 aria-invalid:ring-3',
                  unknown && 'border-amber-500/70 ring-amber-500/20 ring-3'
                )}
              >
                <span className='flex min-w-0 items-center gap-1.5'>
                  {matched ? (
                    <>
                      <span className='truncate'>{t(matched.label)}</span>
                      <EndpointChip
                        tone={matched.kind === 'plan' ? 'plan' : undefined}
                      >
                        {matched.kind === 'plan'
                          ? t('Subscription plan')
                          : t('Pay as you go')}
                      </EndpointChip>
                    </>
                  ) : props.value.trim() ? (
                    <>
                      <span className='truncate font-mono text-xs'>
                        {props.value}
                      </span>
                      <EndpointChip>{t('Unrecognized endpoint')}</EndpointChip>
                    </>
                  ) : (
                    <span className='text-muted-foreground truncate'>
                      {t('Choose an endpoint')}
                    </span>
                  )}
                </span>
                <ChevronsUpDown className='text-muted-foreground size-4 shrink-0' />
              </button>
            }
          />
          {menu}
        </Popover>
      )}

      {matched?.host && (
        <p className='text-muted-foreground font-mono text-[11px]'>
          {matched.host}
        </p>
      )}
      {matched?.note && (
        <p className='text-muted-foreground text-[11px]'>{t(matched.note)}</p>
      )}

      {unknown && (
        <div className='flex flex-wrap items-center gap-2 text-[11px] text-amber-600 dark:text-amber-400'>
          <AlertTriangle className='size-3.5 shrink-0' />
          <span>{t('This endpoint is not in the list for this provider.')}</span>
          <button
            type='button'
            className='underline underline-offset-2'
            onClick={() => setOpen(true)}
          >
            {t('Choose preset')}
          </button>
          <button
            type='button'
            className='underline underline-offset-2'
            onClick={startCustom}
          >
            {t('Edit as custom')}
          </button>
        </div>
      )}

      {props.disabled && (
        <p className='text-muted-foreground text-[11px]'>{t('Read only')}</p>
      )}
    </div>
  )
}
