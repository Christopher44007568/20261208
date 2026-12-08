import test from 'node:test'
import assert from 'node:assert/strict'

import { createController, FALLBACK_STATES } from '../js/controller.js'
import { createClipboardClient, ClipboardError } from '../js/clipboard-client.js'
import { createWriteLog } from '../js/write-log.js'
import { createFallbackUi, STATUS_TYPES } from '../js/fallback-ui.js'
import { createFakeEnv, FakeElement } from './fake-dom.js'

function mountController(env, extra = {}) {
	const mount = new FakeElement('div')
	env.body.appendChild(mount)
	const ui = createFallbackUi(env.documentRef, mount)
	const controller = createController({ env: env.windowRef, mount, ui, ...extra })
	return { controller, mount, ui }
}

function navigatorWithClipboard(writeText) {
	return { clipboard: { writeText } }
}

test('async clipboard success records source and shows success status', async () => {
	const env = createFakeEnv({ navigator: navigatorWithClipboard(async () => undefined) })
	const { controller } = mountController(env)

	const result = await controller.copy('hello')

	assert.equal(result.ok, true)
	assert.equal(result.source, 'clipboard-api')
	assert.equal(controller.state, FALLBACK_STATES.IDLE)
	const record = controller.writeLog.all()[0]
	assert.equal(record.source, 'clipboard-api')
	assert.equal(record.format, 'text/plain')
})

test('permission denial opens manual area and never reports success', async () => {
	const denied = Object.assign(new Error('denied'), { name: 'NotAllowedError' })
	const env = createFakeEnv({ navigator: navigatorWithClipboard(async () => { throw denied }) })
	const { controller, ui } = mountController(env)

	const result = await controller.copy('secret')

	assert.equal(result.ok, false)
	assert.equal(result.manual, true)
	assert.equal(result.reason, 'permission-denied')
	assert.equal(controller.state, FALLBACK_STATES.MANUAL)
	const status = ui.status
	assert.equal(status.dataset.status, STATUS_TYPES.ERROR)
})

test('user cancellation is not success and shows no manual area', async () => {
	const aborted = Object.assign(new Error('aborted'), { name: 'AbortError' })
	const env = createFakeEnv({ navigator: navigatorWithClipboard(async () => { throw aborted }) })
	const { controller } = mountController(env)

	const result = await controller.copy('secret')

	assert.equal(result.ok, false)
	assert.equal(result.manual, false)
	assert.equal(result.reason, 'canceled')
	assert.notEqual(controller.state, FALLBACK_STATES.MANUAL)
})

test('read-only pages go straight to manual copy without attempting a write', async () => {
	const env = createFakeEnv()
	env.documentRef.hidden = true
	env.windowRef.navigator = {}
	const { controller } = mountController(env)

	const result = await controller.copy('locked')

	assert.equal(result.ok, false)
	assert.equal(result.manual, true)
	assert.equal(result.reason, 'read-only')
	assert.equal(controller.state, FALLBACK_STATES.MANUAL)
})

test('legacy browsers use execCommand, then manual area when it fails', async () => {
	const env = createFakeEnv({ execCommand: () => false })
	env.windowRef.navigator = {}
	const { controller } = mountController(env)

	const result = await controller.copy('legacy')

	assert.equal(result.ok, false)
	assert.equal(result.manual, true)
	assert.equal(controller.writeLog.all()[0].source, 'failed:unknown')

	const passingEnv = createFakeEnv({ execCommand: () => true })
	passingEnv.windowRef.navigator = {}
	const passing = mountController(passingEnv).controller
	const legacyResult = await passing.copy('legacy')
	assert.equal(legacyResult.ok, true)
	assert.equal(legacyResult.source, 'exec-command')
})

test('async failure falls back to execCommand instead of manual area', async () => {
	const failure = Object.assign(new Error('boom'), { name: 'DataError' })
	const env = createFakeEnv({
		navigator: navigatorWithClipboard(async () => { throw failure }),
		execCommand: () => true,
	})
	const { controller } = mountController(env)

	const result = await controller.copy('fallback')

	assert.equal(result.ok, true)
	assert.equal(result.source, 'exec-command')
})

test('repeated copies do not stack hidden formats', async () => {
	const log = createWriteLog()
	log.add({ content: 'a', source: 'clipboard-api', formats: [{ format: 'text/html', value: 'a' }] })
	log.add({ content: 'a', source: 'clipboard-api', formats: [{ format: 'text/html', value: 'a' }] })

	const records = log.all()
	assert.equal(records.length, 2)
	assert.equal(records[1].deduped, true)

	const merged = log.mergeHiddenFormats('a', [{ format: 'text/html', value: 'a' }])
	assert.equal(merged.length, 1)
})

test('controller-level repeated copies keep a single hidden format', async () => {
	const env = createFakeEnv({ navigator: navigatorWithClipboard(async () => undefined) })
	const { controller } = mountController(env)

	await controller.copy('same')
	await controller.copy('same')

	const records = controller.writeLog.all()
	assert.equal(records.length, 2)
	assert.equal(records[1].deduped, true)
	assert.equal(records[0].formats.length, 1)
	assert.equal(records[1].formats.length, 1)
})

test('history checkpoint return closes the surface and destroys per-round state', async () => {
	const denied = Object.assign(new Error('denied'), { name: 'NotAllowedError' })
	const env = createFakeEnv({ navigator: navigatorWithClipboard(async () => { throw denied }) })
	const { controller } = mountController(env)

	await controller.copy('round-1')
	assert.equal(controller.state, FALLBACK_STATES.MANUAL)
	assert.ok(controller.historyEntry)

	env.windowRef.history.back()

	assert.equal(controller.state, FALLBACK_STATES.CLOSED)
	assert.equal(controller.historyEntry, null)
	assert.equal(env.windowRef.history.index, 0)

	// A second round starts clean: no leftover checkpoint/listeners.
	await controller.copy('round-2')
	assert.equal(controller.state, FALLBACK_STATES.MANUAL)
	assert.equal(env.windowRef.history.index, 1)
})

test('closing restores focus to the original trigger', async () => {
	const denied = Object.assign(new Error('denied'), { name: 'NotAllowedError' })
	const env = createFakeEnv({ navigator: navigatorWithClipboard(async () => { throw denied }) })
	const { controller, ui } = mountController(env)
	const trigger = env.documentRef.createElement('button')
	env.body.appendChild(trigger)

	await controller.copy('focus', trigger)
	env.documentRef.activeElement = ui.textarea

	ui.closeButton.dispatch('click')

	assert.equal(env.documentRef.activeElement, trigger)
	assert.equal(controller.state, FALLBACK_STATES.CLOSED)
})

test('close button navigates the checkpoint and drops its listener once', async () => {
	const denied = Object.assign(new Error('denied'), { name: 'NotAllowedError' })
	const env = createFakeEnv({ navigator: navigatorWithClipboard(async () => { throw denied }) })
	const { controller, ui } = mountController(env)

	await controller.copy('checkpoint')
	assert.equal(env.windowRef.history.index, 1)

	ui.closeButton.dispatch('click')

	assert.equal(env.windowRef.history.index, 0)
	assert.equal(controller.historyEntry, null)

	// A stray popstate after teardown must not resurrect per-round state.
	env.windowRef.dispatch('popstate', { state: null })
	assert.equal(controller.state, FALLBACK_STATES.CLOSED)
})

test('destroy removes DOM, listeners and dedicated state', async () => {
	const env = createFakeEnv({ navigator: navigatorWithClipboard(async () => undefined) })
	const { controller, mount } = mountController(env)
	await controller.copy('temp')

	controller.destroy()

	assert.equal(controller.isDestroyed, true)
	assert.equal(mount.children.length, 0)
	assert.equal(controller.writeLog.all().length, 0)
	await assert.rejects(() => controller.copy('again'), /destroyed/)
})

test('clipboard client classifies unsupported environments', () => {
	const env = createFakeEnv()
	env.windowRef.navigator = {}
	const client = createClipboardClient(env.windowRef, {
		capabilities: { hasAsyncClipboard: false, hasExecCommand: false, isReadOnlyPage: false },
	})

	assert.rejects(() => client.write('x'), (error) => {
		return error instanceof ClipboardError && error.type === 'unsupported'
	})
})

test('fallback UI never renders an error prompt as success', () => {
	const env = createFakeEnv()
	const mount = new FakeElement('div')
	const ui = createFallbackUi(env.documentRef, mount)

	ui.setStatus('复制失败', STATUS_TYPES.ERROR)
	assert.equal(ui.status.dataset.status, 'error')
	assert.throws(() => ui.setStatus('x', 'nope'))
})
