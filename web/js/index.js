// Browser entry point: wires copy buttons, the fallback surface and the Go
// sample API. The sync flag is driven only by server responses.

import { createController } from './controller.js'
import { createServerClient, createSyncState } from './sync.js'

export function bootstrap(env = globalThis, config = {}) {
	const documentRef = env.document
	const mount = documentRef.querySelector(config.mountSelector || '#clipboard-fallback')
	const trigger = documentRef.querySelector(config.triggerSelector || '[data-copy]')

	const controller = createController({ env, mount })
	const server = createServerClient(config.apiBase || '')
	const sync = createSyncState(server, config.surfaceId || 'surface-1')

	async function onCopy() {
		const content = (config.getContent && config.getContent()) || trigger.dataset.copy || ''
		const result = await controller.copy(content, trigger)

		// A draft being locally complete never means the server has synced.
		sync.setContent(content)
		await sync.saveDraft().catch(() => undefined)

		if (result.ok) {
			const response = await sync.syncContent(content).catch(() => null)
			return { result, synced: Boolean(response && response.synced), version: response && response.version }
		}
		return { result, synced: false }
	}

	if (trigger) {
		trigger.addEventListener('click', onCopy)
	}

	return { controller, sync, onCopy }
}

if (typeof globalThis.document !== 'undefined') {
	globalThis.addEventListener('DOMContentLoaded', () => bootstrap())
}
