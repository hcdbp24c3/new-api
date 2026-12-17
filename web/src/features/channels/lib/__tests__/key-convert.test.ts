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
import { expect, test } from 'vitest'

import { CHANNEL_FORM_DEFAULT_VALUES, channelFormSchema } from '../channel-form'

function formWith(
  keyConvertMode: 'keep' | 'to_multi' | 'to_single',
  key: string
) {
  return {
    ...CHANNEL_FORM_DEFAULT_VALUES,
    name: 'convert',
    type: 1,
    key,
    models: 'test-model',
    key_convert_mode: keyConvertMode,
  }
}

test('converting to single-key requires exactly one key line', () => {
  expect(
    channelFormSchema.safeParse(formWith('to_single', 'key-a')).success
  ).toBe(true)
  expect(
    channelFormSchema.safeParse(formWith('to_single', 'key-a\nkey-b')).success
  ).toBe(false)
  expect(channelFormSchema.safeParse(formWith('to_single', '')).success).toBe(
    false
  )
})

test('converting to multi-key accepts several key lines or an empty key', () => {
  expect(
    channelFormSchema.safeParse(formWith('to_multi', 'key-a\nkey-b')).success
  ).toBe(true)
  expect(channelFormSchema.safeParse(formWith('to_multi', '')).success).toBe(
    true
  )
})
