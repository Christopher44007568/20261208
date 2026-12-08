// Low-level clipboard write strategies with explicit error classification.
// A rejected promise or thrown error is never converted into success here;
// callers receive a structured ClipboardError and decide what to show.

export class ClipboardError extends Error {
	constructor(type, message, cause) {
		super(message)
		this.name = 'ClipboardError'
		this.type = type
		this.cause = cause
	}
}

export function classifyError(error) {
	if (error instanceof ClipboardError) {
		return error.type
	}
	const name = error && error.name ? error.name : ''
	if (name === 'NotAllowedError' || name === 'SecurityError') {
		return 'permission-denied'
	}
	if (name === 'AbortError') {
		return 'canceled'
	}
	if (name === 'NotReadableError') {
		return 'read-only'
	}
	return 'unknown'
}

function isDenied(error) {
	const type = classifyError(error)
	return type === 'permission-denied' || type === 'canceled'
}

export function createClipboardClient(env = globalThis, options = {}) {
	const capabilitiesRef = options.capabilities
	const navigatorRef = env.navigator
	const documentRef = env.document

	async function writeViaAsyncApi(content) {
		if (!navigatorRef || !navigatorRef.clipboard) {
			throw new ClipboardError('unsupported', 'async clipboard API is unavailable')
		}
		try {
			await navigatorRef.clipboard.writeText(content)
			return { source: 'clipboard-api', format: 'text/plain' }
		} catch (error) {
			throw new ClipboardError(classifyError(error), error.message || 'clipboard write failed', error)
		}
	}

	function writeViaExecCommand(content) {
		if (!documentRef || typeof documentRef.execCommand !== 'function') {
			throw new ClipboardError('unsupported', 'document.execCommand is unavailable')
		}
		let textarea
		try {
			textarea = documentRef.createElement('textarea')
			textarea.value = content
			textarea.setAttribute('readonly', '')
			textarea.style.position = 'fixed'
			textarea.style.opacity = '0'
			documentRef.body.appendChild(textarea)
			textarea.select()
			const ok = documentRef.execCommand('copy')
			if (!ok) {
				throw new ClipboardError('unknown', 'execCommand("copy") returned false')
			}
			return { source: 'exec-command', format: 'text/plain' }
		} catch (error) {
			if (error instanceof ClipboardError) {
				throw error
			}
			throw new ClipboardError(classifyError(error), error.message || 'legacy copy failed', error)
		} finally {
			if (textarea && textarea.parentNode) {
				textarea.parentNode.removeChild(textarea)
			}
		}
	}

	return {
		get capabilities() {
			return capabilitiesRef
		},

		// Runs every strategy in order. Permission denial and user cancellation
		// abort immediately (retrying would be misleading); other failures fall
		// through to the legacy path before giving up.
		async write(content) {
			const caps = capabilitiesRef
			if (caps.hasAsyncClipboard) {
				try {
					return await writeViaAsyncApi(content)
				} catch (error) {
					if (isDenied(error)) {
						throw error
					}
				}
			}

			if (caps.hasExecCommand && !caps.isReadOnlyPage) {
				return writeViaExecCommand(content)
			}

			if (caps.isReadOnlyPage) {
				throw new ClipboardError('read-only', 'page is read-only and cannot write the clipboard')
			}
			throw new ClipboardError('unsupported', 'no supported clipboard write strategy')
		},

		manualOnly() {
			const caps = capabilitiesRef
			return (!caps.hasAsyncClipboard && !caps.hasExecCommand) || caps.isReadOnlyPage
		},
	}
}
