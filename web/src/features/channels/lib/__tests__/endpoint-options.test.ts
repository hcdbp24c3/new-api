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
import { describe, expect, test } from 'vitest'

import {
  getChannelEndpointOptions,
  hasChannelEndpointOptions,
  looksLikeEndpointUrl,
  matchChannelEndpoint,
  normalizeEndpoint,
} from '../endpoint-options'

const KIMI = 25

describe('normalizeEndpoint', () => {
  test('strips trailing slashes, /v1 and case', () => {
    expect(normalizeEndpoint(' HTTPS://API.Kimi.com/v1/ ')).toBe(
      'https://api.kimi.com'
    )
  })

  test('keeps a path prefix', () => {
    expect(normalizeEndpoint('https://api.kimi.com/coding')).toBe(
      'https://api.kimi.com/coding'
    )
  })
})

describe('matchChannelEndpoint', () => {
  test('matches a preset exactly', () => {
    expect(matchChannelEndpoint(KIMI, 'https://api.kimi.com')?.label).toBe(
      'Kimi'
    )
  })

  test('matches a hand-typed variant of a preset', () => {
    expect(
      matchChannelEndpoint(KIMI, 'https://api.moonshot.cn/')?.label
    ).toBe('Moonshot CN')
  })

  test('does not invent a match', () => {
    expect(
      matchChannelEndpoint(KIMI, 'https://proxy.example.com')
    ).toBeUndefined()
  })

  test('leaves an unknown plan token unmatched', () => {
    expect(matchChannelEndpoint(45, 'doubao-coding-plan')?.label).toBe(
      'Doubao Coding'
    )
    expect(matchChannelEndpoint(26, 'doubao-coding-plan')).toBeUndefined()
  })
})

describe('endpoint options', () => {
  test('classifies subscription plans apart from pay as you go', () => {
    const options = getChannelEndpointOptions(KIMI)
    const plan = options.find((option) => option.value === 'kimi-coding-plan')
    expect(plan?.kind).toBe('plan')
    expect(plan?.host).toBe('api.kimi.com/coding')
    expect(options.filter((option) => option.kind === 'payg')).toHaveLength(2)
  })

  test('a plan token is not mistaken for a URL', () => {
    expect(looksLikeEndpointUrl('kimi-coding-plan')).toBe(false)
    expect(looksLikeEndpointUrl('https://api.kimi.com')).toBe(true)
  })

  test('types without presets report none', () => {
    expect(hasChannelEndpointOptions(1)).toBe(false)
    expect(hasChannelEndpointOptions(KIMI)).toBe(true)
  })
})

describe('channel schema endpoint requirement', () => {
  const base = {
    name: 'Kimi',
    type: KIMI,
    key: 'sk-test',
    models: 'kimi-k2',
    group: ['default'],
    status: 1,
  }

  test('a type with presets cannot be saved without an endpoint', async () => {
    const { channelFormSchema } = await import('../channel-form')
    const result = channelFormSchema.safeParse({ ...base, base_url: '' })
    expect(result.success).toBe(false)
    if (!result.success) {
      expect(result.error.issues.some((i) => i.path[0] === 'base_url')).toBe(
        true
      )
    }
  })

  test('a saved channel with a preset still validates', async () => {
    const { channelFormSchema } = await import('../channel-form')
    const result = channelFormSchema.safeParse({
      ...base,
      base_url: 'https://api.kimi.com',
    })
    expect(result.error?.issues.some((i) => i.path[0] === 'base_url')).not.toBe(
      true
    )
  })
})
