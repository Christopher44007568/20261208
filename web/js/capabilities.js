// Capability detection for the clipboard fallback. All checks are isolated in
// one module so tests can inject legacy, read-only and restricted environments.

export function detectCapabilities(env = globalThis) {
	const navigatorRef = env.navigator
	const documentRef = env.document

	const hasAsyncClipboard = Boolean(
		navigatorRef &&
			navigatorRef.clipboard &&
			typeof navigatorRef.clipboard.writeText === 'function'
	)

	const hasExecCommand = Boolean(
		documentRef && typeof documentRef.execCommand === 'function'
	)

	// A read-only page (cross-origin sandbox, file viewer, ...) cannot mutate
	// the DOM, so the execCommand path cannot build its hidden textarea.
	const isReadOnlyPage = Boolean(
		documentRef &&
			(documentRef.hidden === true || documentRef.querySelector === undefined)
	)

	return {
		hasAsyncClipboard,
		hasExecCommand,
		isReadOnlyPage,
	}
}

export const capabilities = detectCapabilities()
