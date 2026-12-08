// Orchestrates one clipboard fallback surface: async writes, permission and
// read-only handling, legacy fallback, manual copy, history checkpoints,
// focus restoration and full teardown of per-surface state.

import { detectCapabilities } from './capabilities.js'
import { createClipboardClient, ClipboardError } from './clipboard-client.js'
import { createWriteLog } from './write-log.js'
import { createFallbackUi, STATUS_TYPES } from './fallback-ui.js'

export const FALLBACK_STATES = Object.freeze({
	IDLE: 'idle',
	PENDING: 'pending',
	MANUAL: 'manual',
	CLOSED: 'closed',
})

export function createController(options = {}) {
	const env = options.env || globalThis
	const mount = options.mount
	const documentRef = env.document
	const windowRef = env.window || env

	const capabilities = options.capabilities || detectCapabilities(env)
	const client = options.client || createClipboardClient(env, { capabilities })
	const writeLog = options.writeLog || createWriteLog()
	const ui = options.ui || createFallbackUi(documentRef, mount)

	let state = FALLBACK_STATES.IDLE
	let lastContent = ''
	let lastTrigger = null
	let historyEntry = null
	let popHandler = null
	let destroyed = false

	function assertAlive() {
		if (destroyed) {
			throw new Error('clipboard fallback controller has been destroyed')
		}
	}

	function rememberTrigger(trigger) {
		lastTrigger = trigger || documentRef.activeElement || null
	}

	function restoreFocus() {
		if (lastTrigger && typeof lastTrigger.focus === 'function') {
			lastTrigger.focus()
		}
	}

	// Each time the manual surface opens we push a dedicated history entry.
	// Returning to the checkpoint closes the surface, and the per-round state is
	// discarded immediately so nothing leaks into the next round.
	function pushCheckpoint() {
		if (!windowRef.history || typeof windowRef.history.pushState !== 'function') {
			return
		}
		historyEntry = { clipboardFallback: true, round: Date.now() }
		windowRef.history.pushState(historyEntry, '')
		popHandler = () => closeManual({ fromHistory: true })
		windowRef.addEventListener('popstate', popHandler)
	}

	function dropCheckpoint() {
		if (popHandler && windowRef.removeEventListener) {
			windowRef.removeEventListener('popstate', popHandler)
		}
		popHandler = null
		historyEntry = null
	}

	function openManual(content, message) {
		state = FALLBACK_STATES.MANUAL
		ui.show(content)
		ui.setStatus(message, STATUS_TYPES.ERROR)
		pushCheckpoint()
		ui.focusText()
	}

	function closeManual({ fromHistory = false } = {}) {
		if (state !== FALLBACK_STATES.MANUAL) {
			return
		}
		state = FALLBACK_STATES.CLOSED
		ui.clearStatus()
		ui.hide()
		if (!fromHistory && historyEntry && windowRef.history) {
			// Moving back ourselves fires popstate for any other listeners, then
			// the handler below runs the same teardown path.
			windowRef.history.back()
		}
		dropCheckpoint()
		restoreFocus()
		// Per-round dedicated state must not survive the checkpoint return.
		lastContent = ''
	}

	ui.onClose(() => closeManual({ fromHistory: false }))

	const controller = {
		get state() {
			return state
		},
		get isDestroyed() {
			return destroyed
		},
		get writeLog() {
			return writeLog
		},
		get historyEntry() {
			return historyEntry
		},

		async copy(content, trigger) {
			assertAlive()
			rememberTrigger(trigger)
			lastContent = content
			state = FALLBACK_STATES.PENDING
			ui.clearStatus()

			// Read-only and ancient-browser environments cannot attempt a write
			// at all: surface the manual area without claiming any success.
			if (client.manualOnly()) {
				const reason = capabilities.isReadOnlyPage ? 'read-only' : 'unsupported'
				openManual(content, reason === 'read-only' ? '页面为只读，无法自动复制' : '当前浏览器不支持自动复制')
				return { ok: false, manual: true, reason }
			}

			try {
				const result = await client.write(content)
				const hiddenFormats = writeLog.mergeHiddenFormats(content, [
					{ format: result.format, value: content },
				])
				writeLog.add({
					content,
					format: result.format,
					source: result.source,
					formats: hiddenFormats,
				})
				state = FALLBACK_STATES.IDLE
				ui.setStatus('已复制', STATUS_TYPES.SUCCESS)
				return { ok: true, manual: false, source: result.source }
			} catch (error) {
				const type = error instanceof ClipboardError ? error.type : 'unknown'
				// Cancellation is not success and gets no manual surface either;
				// permission denial and other failures offer manual copy.
				if (type === 'canceled') {
					state = FALLBACK_STATES.IDLE
					ui.setStatus('已取消复制', STATUS_TYPES.INFO)
					restoreFocus()
					return { ok: false, manual: false, reason: 'canceled' }
				}
				const message =
					type === 'permission-denied'
						? '剪贴板权限被拒绝，请手动复制'
						: '复制失败，请手动复制'
				writeLog.add({
					content,
					format: 'text/plain',
					source: `failed:${type}`,
					formats: [],
				})
				openManual(content, message)
				return { ok: false, manual: true, reason: type }
			}
		},

		close() {
			assertAlive()
			closeManual({ fromHistory: false })
		},

		// Full teardown: every round's dedicated state, listeners and DOM nodes
		// are destroyed so a re-created surface starts from a clean slate.
		destroy() {
			if (destroyed) {
				return
			}
			dropCheckpoint()
			ui.destroy()
			writeLog.clear()
			state = FALLBACK_STATES.CLOSED
			lastContent = ''
			lastTrigger = null
			destroyed = true
		},
	}

	return controller
}
