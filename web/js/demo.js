// Demo wiring: renders the write log and surfaces the synced/draft distinction
// alongside the reusable fallback controller.

import { createController } from './controller.js'
import { createServerClient, createSyncState } from './sync.js'

const documentRef = globalThis.document
const mount = documentRef.querySelector('#clipboard-fallback')
const trigger = documentRef.querySelector('#copy-button')
const contentInput = documentRef.querySelector('#content')
const logList = documentRef.querySelector('#write-log')

const controller = createController({ mount })
const apiBase = documentRef.documentElement.dataset.apiBase || ''
const server = createServerClient(apiBase)
const sync = createSyncState(server, 'demo-surface')

function renderLog() {
	logList.replaceChildren()
	for (const record of controller.writeLog.all()) {
		const item = documentRef.createElement('li')
		const suffix = record.deduped ? '（重复，已去重）' : ''
		item.textContent = `${record.format} · ${record.source}${suffix}`
		logList.appendChild(item)
	}
}

trigger.addEventListener('click', async () => {
	const content = contentInput.value
	const result = await controller.copy(content, trigger)
	renderLog()

	// Local draft is saved first; it must never be presented as synced.
	sync.setContent(content)
	await sync.saveDraft().catch(() => undefined)

	if (!result.ok) {
		return
	}
	const response = await sync.syncContent(content).catch(() => null)
	if (response) {
		// The version makes each server response a repeatable test checkpoint.
		globalThis.console.info('sync version', response.version, 'synced', response.synced)
	}
})
