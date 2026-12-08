import test from 'node:test'
import assert from 'node:assert/strict'

import { detectCapabilities } from '../js/capabilities.js'
import { createFakeEnv } from './fake-dom.js'

test('detects async clipboard and execCommand availability', () => {
	const env = createFakeEnv({
		navigator: { clipboard: { writeText: async () => undefined } },
	})

	const caps = detectCapabilities(env.windowRef)
	assert.equal(caps.hasAsyncClipboard, true)
	assert.equal(caps.hasExecCommand, true)
	assert.equal(caps.isReadOnlyPage, false)
})

test('flags legacy browsers and read-only pages separately', () => {
	const legacy = createFakeEnv()
	legacy.windowRef.navigator = {}
	assert.deepEqual(detectCapabilities(legacy.windowRef), {
		hasAsyncClipboard: false,
		hasExecCommand: true,
		isReadOnlyPage: false,
	})

	const readOnly = createFakeEnv()
	readOnly.documentRef.hidden = true
	readOnly.windowRef.navigator = {}
	assert.equal(detectCapabilities(readOnly.windowRef).isReadOnlyPage, true)
})
