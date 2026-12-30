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
import { CHANNEL_BASE_URL_OPTIONS } from '../constants'

/**
 * Endpoint presets, enriched with what the picker needs to show.
 *
 * `value` is the exact string written to `base_url`, so nothing downstream
 * changes: presets stay plain URLs, and subscription plans stay the tokens
 * `constant.ChannelSpecialBases` resolves per protocol on the backend.
 */
export type ChannelEndpointKind = 'payg' | 'plan'

export interface ChannelEndpointOption {
  value: string
  label: string
  kind: ChannelEndpointKind
  /** Host (and path prefix) shown under the label. Display only. */
  host?: string
  /** i18n key for a one-line note shown under the host. */
  note?: string
}

interface EndpointMeta {
  kind: ChannelEndpointKind
  host?: string
  note?: string
}

const PAYG = { kind: 'payg' } as const
const PLAN = { kind: 'plan' } as const

const ENDPOINT_META: Record<string, EndpointMeta> = {
  // Moonshot / Kimi
  'https://api.moonshot.cn': { ...PAYG, host: 'api.moonshot.cn' },
  'https://api.kimi.com': { ...PAYG, host: 'api.kimi.com' },
  'kimi-coding-plan': {
    ...PLAN,
    host: 'api.kimi.com/coding',
    note: 'One key, Anthropic and OpenAI',
  },
  // Zhipu GLM
  'https://open.bigmodel.cn': { ...PAYG, host: 'open.bigmodel.cn' },
  'https://api.z.ai': { ...PAYG, host: 'api.z.ai' },
  'glm-coding-plan': {
    ...PLAN,
    host: 'open.bigmodel.cn/api/anthropic',
    note: 'One key, Anthropic and OpenAI',
  },
  'glm-coding-plan-international': {
    ...PLAN,
    host: 'api.z.ai/api/anthropic',
    note: 'One key, Anthropic and OpenAI',
  },
  // VolcEngine / Doubao
  'https://ark.cn-beijing.volces.com': {
    ...PAYG,
    host: 'ark.cn-beijing.volces.com',
  },
  'https://ark.ap-southeast.bytepluses.com': {
    ...PAYG,
    host: 'ark.ap-southeast.bytepluses.com',
  },
  'doubao-coding-plan': {
    ...PLAN,
    host: 'ark.cn-beijing.volces.com/api/coding',
    note: 'One key, Anthropic and OpenAI',
  },
  // Xiaomi MiMo
  'https://api.xiaomimimo.com': { ...PAYG, host: 'api.xiaomimimo.com' },
  'https://token-plan-cn.xiaomimimo.com': {
    ...PLAN,
    host: 'token-plan-cn.xiaomimimo.com',
  },
  'https://token-plan-sgp.xiaomimimo.com': {
    ...PLAN,
    host: 'token-plan-sgp.xiaomimimo.com',
  },
  'https://token-plan-ams.xiaomimimo.com': {
    ...PLAN,
    host: 'token-plan-ams.xiaomimimo.com',
  },
  // SenseNova
  'https://token.sensenova.cn': { ...PAYG, host: 'token.sensenova.cn' },
  'https://token.sensenova.ai': { ...PAYG, host: 'token.sensenova.ai' },
  // StepFun
  'https://api.stepfun.com': { ...PAYG, host: 'api.stepfun.com' },
  'https://api.stepfun.ai': { ...PAYG, host: 'api.stepfun.ai' },
  // OpenCode
  'https://opencode.ai/zen': { ...PAYG, host: 'opencode.ai/zen' },
  'https://opencode.ai/zen/go': { ...PLAN, host: 'opencode.ai/zen/go' },
  // VolcEngine API
  'https://ark.cn-beijing.volces.com/api/v3': {
    ...PAYG,
    host: 'ark.cn-beijing.volces.com/api/v3',
  },
  'https://ark.ap-southeast.bytepluses.com/api/v3': {
    ...PAYG,
    host: 'ark.ap-southeast.bytepluses.com/api/v3',
  },
  // FreeModel
  'https://api.freemodel.dev': { ...PAYG, host: 'api.freemodel.dev' },
  'https://cc.freemodel.dev': { ...PAYG, host: 'cc.freemodel.dev' },
}

function hostFromValue(value: string): string {
  return value.replace(/^https?:\/\//i, '').replace(/\/+$/, '')
}

function toEndpointOption(option: {
  value: string
  label: string
}): ChannelEndpointOption {
  const meta = ENDPOINT_META[option.value]
  return {
    value: option.value,
    label: option.label,
    kind: meta?.kind ?? 'payg',
    host: meta?.host ?? hostFromValue(option.value),
    note: meta?.note,
  }
}

export const CHANNEL_ENDPOINT_OPTIONS: Record<number, ChannelEndpointOption[]> =
  Object.fromEntries(
    Object.entries(CHANNEL_BASE_URL_OPTIONS).map(([type, options]) => [
      Number(type),
      options.map(toEndpointOption),
    ])
  )

export function getChannelEndpointOptions(
  type: number
): ChannelEndpointOption[] {
  return CHANNEL_ENDPOINT_OPTIONS[type] ?? []
}

export function hasChannelEndpointOptions(type: number): boolean {
  return getChannelEndpointOptions(type).length > 0
}

/**
 * Comparison form of an endpoint: no trailing slashes, no trailing `/v1`,
 * lower case. It exists only so a hand-typed URL still lines up with the
 * preset it duplicates; the stored value is never rewritten.
 */
export function normalizeEndpoint(value: string | null | undefined): string {
  return String(value ?? '')
    .trim()
    .toLowerCase()
    .replace(/\/+$/, '')
    .replace(/\/v1$/, '')
    .replace(/\/+$/, '')
}

/** Exact match first, then a normalized match against value or host. */
export function matchChannelEndpoint(
  type: number,
  value: string | null | undefined
): ChannelEndpointOption | undefined {
  const raw = String(value ?? '').trim()
  if (!raw) return undefined
  const options = getChannelEndpointOptions(type)
  const exact = options.find((option) => option.value === raw)
  if (exact) return exact
  const normalized = normalizeEndpoint(raw)
  if (!normalized) return undefined
  return options.find(
    (option) =>
      normalizeEndpoint(option.value) === normalized ||
      normalizeEndpoint(option.host) === normalized
  )
}

/** A plan token carries no scheme; a URL does. */
export function looksLikeEndpointUrl(value: string | null | undefined): boolean {
  return /^https?:\/\//i.test(String(value ?? '').trim())
}
