// BenchApp wires the pure storage/draft/experiment modules to the DOM.
// All requirement-critical state transitions live in the imported modules;
// this file only renders state and forwards user intent.

import {
	createBrowserRig,
	detectCapabilities,
	FAULT_HEALTHY,
	FAULT_QUOTA,
	FAULT_PRIVACY,
} from './storage/adapters.js'
import { DraftStore, UNIT_DEFS } from './draft-store.js'
import { SimClient } from './experiment/client.js'
import { ExperimentRunner, STEP_FAILED } from './experiment/runner.js'
import { buildDiff, summarizeDiff } from './experiment/diff.js'

const STATE_LABEL = {
	durable: ['已持久化', 'badge-durable'],
	volatile: ['仅内存·回退', 'badge-volatile'],
	unconfirmed: ['仅内存·未保存', 'badge-unconfirmed'],
	failed: ['写入失败', 'badge-failed'],
	pending: ['待执行', 'badge-pending'],
	running: ['执行中', 'badge-running'],
	succeeded: ['成功', 'badge-succeeded'],
}

const SCENARIO_LABEL = {
	healthy: '正常',
	quota: '容量不足',
	privacy: '隐私模式禁用',
}

export function escapeHtml(value) {
	return String(value ?? '')
		.replaceAll('&', '&amp;')
		.replaceAll('<', '&lt;')
		.replaceAll('>', '&gt;')
		.replaceAll('"', '&quot;')
		.replaceAll("'", '&#39;')
}

function defaultApiBase() {
	if (typeof location !== 'undefined' && location.protocol.startsWith('http')) return ''
	return 'http://127.0.0.1:8080'
}

function downloadText(filename, text, mime = 'application/json') {
	const blob = new Blob([text], { type: `${mime};charset=utf-8` })
	const url = URL.createObjectURL(blob)
	const anchor = document.createElement('a')
	anchor.href = url
	anchor.download = filename
	document.body.appendChild(anchor)
	anchor.click()
	anchor.remove()
	setTimeout(() => URL.revokeObjectURL(url), 2000)
}

export class BenchApp {
	constructor() {
		this.$ = (id) => document.getElementById(id)
		this.rig = null
		this.store = null
		this.client = null
		this.runner = null
		this.refreshPlan = null
		this.serverState = null
		this.switchTarget = null
		this.busy = false
		this.logLines = []
		this.attemptLines = []
		this.bindStatic()
		this.init()
	}

	bindStatic() {
		document.querySelectorAll('.tab[data-tab]').forEach((button) => {
			button.addEventListener('click', () => this.switchTab(button.dataset.tab))
		})
		this.$('btn-save').addEventListener('click', () => this.onSave())
		this.$('btn-export').addEventListener('click', () => this.onExport())
		this.$('btn-import').addEventListener('click', () => this.$('import-file').click())
		this.$('import-file').addEventListener('change', (event) => this.onImport(event))
		this.$('scenario-control').addEventListener('click', (event) => {
			const button = event.target.closest('[data-scenario]')
			if (button) this.onScenario(button.dataset.scenario)
		})
		this.$('btn-plan-refresh').addEventListener('click', () => this.refreshCheck())
		this.$('btn-sim-refresh').addEventListener('click', () => this.simulateRefresh())
		this.$('btn-real-refresh').addEventListener('click', () => window.location.reload())
		this.$('btn-migrate').addEventListener('click', () => this.onMigrate())
		this.$('btn-connect').addEventListener('click', () => this.connectClient(true))
		this.$('btn-fault-apply').addEventListener('click', () => this.onFaultApply())
		this.$('btn-fault-clear').addEventListener('click', () => this.onFaultClear())
		this.$('btn-server-reset').addEventListener('click', () => this.onServerReset())
		this.$('btn-preset-script').addEventListener('click', () => this.runPreset())
		this.$('btn-run').addEventListener('click', () => this.onRunAll())
		this.$('btn-retry-failed').addEventListener('click', () => this.onRetryFailed(false))
		this.$('btn-retry-recovered').addEventListener('click', () => this.onRetryFailed(true))
		this.$('btn-reset-run').addEventListener('click', () => this.onResetRun())
		this.$('btn-refresh-diff').addEventListener('click', () => this.refreshServerStateAndDiff(true))
		this.$('failed-list').addEventListener('click', (event) => {
			const button = event.target.closest('button[data-retry-step]')
			if (button) this.onRetryStep(button.dataset.retryStep)
		})
		this.$('modal-export').addEventListener('click', () => this.onExport())
		this.$('modal-cancel').addEventListener('click', () => this.closeSwitchModal())
		this.$('modal-confirm').addEventListener('click', () => this.confirmSwitch())
		this.$('switch-modal').addEventListener('click', (event) => {
			if (event.target === this.$('switch-modal')) this.closeSwitchModal()
		})
		window.addEventListener('beforeunload', (event) => this.onBeforeUnload(event))
	}

	switchTab(name) {
		document.querySelectorAll('.tab[data-tab]').forEach((button) => {
			const active = button.dataset.tab === name
			button.classList.toggle('active', active)
			button.setAttribute('aria-selected', String(active))
		})
		this.$('tab-draft').hidden = name !== 'draft'
		this.$('tab-experiment').hidden = name !== 'experiment'
	}

	log(message, kind = 'info') {
		const time = new Date().toLocaleTimeString('zh-CN', { hour12: false })
		this.logLines.push({ time, message, kind })
		if (this.logLines.length > 200) this.logLines.shift()
		const box = this.$('event-log')
		if (!box) return
		box.innerHTML = this.logLines.map((line) =>
			`<span class="log-${line.kind}">[${escapeHtml(line.time)}] ${escapeHtml(line.message)}</span>`).join('\n')
		box.scrollTop = box.scrollHeight
	}

	toast(message, kind = 'info') {
		const region = this.$('toast-region')
		const node = document.createElement('div')
		node.className = `toast ${kind}`
		node.textContent = message
		region.appendChild(node)
		while (region.children.length > 3) {
			region.firstElementChild?.remove()
		}
		setTimeout(() => { node.style.opacity = '0'; node.style.transition = 'opacity .3s' }, 3600)
		setTimeout(() => node.remove(), 4000)
	}

	async init() {
		this.$('api-base').value = defaultApiBase()
		const caps = detectCapabilities()
		const lsState = caps.localStorage
			? '✓'
			: `✗${caps.localStorageError ? `（${caps.localStorageError}）` : ''}`
		this.$('pill-caps').textContent =
			`能力：IndexedDB ${caps.indexedDB ? '✓' : '✗'} ｜ localStorage ${lsState}`
		this.$('caps-line').textContent =
			`实测：IndexedDB ${caps.indexedDB ? '可用' : '不可用'}；localStorage ${caps.localStorage ? '可读写' : `被拦截（${caps.localStorageError || 'SecurityError'}）`}。故障注入在其上模拟配额/隐私失败。`

		this.rig = await createBrowserRig({})
		this.store = new DraftStore({ rig: this.rig })
		this.store.subscribe((snapshot) => this.renderDraft(snapshot))

		for (const key of UNIT_DEFS.map((unit) => unit.key)) {
			const input = this.$(`draft-${key}`)
			input.addEventListener('input', () => this.store.editUnit(key, input.value))
		}

		if (!UNIT_DEFS.some((unit) => this.store.working[unit.key])) {
			this.store.editUnit('title', '示例草稿：存储降级实验台')
			this.store.editUnit('body', '当 IndexedDB 配额不足或隐私模式禁用存储时，当前草稿仍保留在内存工作副本中并可导出；刷新前必须明确哪些内容尚未被持久化确认。')
			this.store.editUnit('note', '操作建议：切换“容量不足/隐私模式”后保存，观察状态徽标与刷新检查。')
		}

		this.renderEngineList()
		this.renderMigrateOptions()
		this.renderDraft(this.store.snapshot())
		await this.refreshCheck(false)
		this.log('实验台已就绪：草稿模块与本地三引擎装配完成。', 'ok')
		this.connectClient(false)
	}

	renderDraft(snapshot) {
		if (!snapshot) snapshot = this.store.snapshot()
		for (const unit of UNIT_DEFS) {
			const input = this.$(`draft-${unit.key}`)
			if (document.activeElement !== input && input.value !== snapshot.draft[unit.key]) {
				input.value = snapshot.draft[unit.key] ?? ''
			}
		}
		this.$('pill-engine').textContent = `引擎：${this.engineLabel(snapshot.activeEngine)}`
		this.$('pill-scenario').textContent = `故障场景：${SCENARIO_LABEL[snapshot.scenario] || snapshot.scenario}`
		this.$('pill-scenario').className =
			'pill ' + (snapshot.scenario === FAULT_HEALTHY ? 'pill-ok' : snapshot.scenario === FAULT_QUOTA ? 'pill-warn' : 'pill-bad')
		document.querySelectorAll('#scenario-control .seg').forEach((button) => {
			button.classList.toggle('active', button.dataset.scenario === snapshot.scenario)
		})
		this.renderEngineActive(snapshot.activeEngine)
		this.renderUnitList(snapshot.records)
	}

	engineLabel(name) {
		return this.rig?.get(name)?.label || name
	}

	renderEngineList() {
		const box = this.$('engine-list')
		box.innerHTML = this.rig.names().map((name) => {
			const adapter = this.rig.get(name)
			const tag = adapter.durable
				? '<span class="engine-tag tag-durable">持久化</span>'
				: '<span class="engine-tag tag-volatile">易失回退</span>'
			const desc = name === 'indexeddb'
				? '大容量异步 KV，刷新后保留'
				: name === 'localstorage'
					? '同步 KV，约 5MB 配额，刷新后保留'
					: '页面内存 Map，刷新即失，仅作降级兜底'
			return `<button type="button" class="engine-card" role="radio" aria-checked="false" data-engine="${escapeHtml(name)}">
				<span class="engine-name">${escapeHtml(adapter.label)} ${tag}</span>
				<span class="engine-desc">${desc}</span>
			</button>`
		}).join('')
		box.addEventListener('click', (event) => {
			const card = event.target.closest('.engine-card')
			if (card) this.openSwitchModal(card.dataset.engine)
		})
	}

	renderEngineActive(active) {
		document.querySelectorAll('.engine-card').forEach((card) => {
			const isActive = card.dataset.engine === active
			card.classList.toggle('active', isActive)
			card.setAttribute('aria-checked', String(isActive))
		})
	}

	renderMigrateOptions(active) {
		const select = this.$('migrate-target')
		const durableNames = this.rig.names().filter((name) => this.rig.get(name).durable)
		const current = select.value || durableNames.find((name) => name !== active) || durableNames[0]
		select.innerHTML = durableNames.map((name) =>
			`<option value="${escapeHtml(name)}">${escapeHtml(this.rig.get(name).label)}</option>`).join('')
		if (current && durableNames.includes(current)) select.value = current
	}

	renderUnitList(records) {
		const box = this.$('unit-list')
		box.innerHTML = records.map((record) => {
			const [label, badgeClass] = STATE_LABEL[record.state] || STATE_LABEL.pending
			const engine = record.engine ? this.engineLabel(record.engine) : '—'
			let detail = `最近引擎：${engine} ｜ 尝试 ${record.attempts} 次 ｜ 修订 v${record.revision}`
			if (record.errorCode) detail += ` ｜ 错误：${escapeHtml(record.errorCode)}`
			if (record.errorMessage) detail += `（${escapeHtml(record.errorMessage)}）`
			return `<li class="unit-item state-${record.state}">
				<span class="unit-label">${escapeHtml(record.label)}</span>
				<span class="badge ${badgeClass}">${label}</span>
				<span class="unit-detail">${detail}</span>
			</li>`
		}).join('')
	}

	async onSave() {
		if (this.busy) return
		this.busy = true
		const button = this.$('btn-save')
		button.disabled = true
		const resultLine = this.$('save-result')
		resultLine.textContent = '保存中…'
		resultLine.className = 'save-result'
		try {
			const result = await this.store.saveAll()
			this.renderDraft()
			await this.refreshCheck(false)
			if (result.failed.length === 0) {
				const durableCount = result.saved.filter((item) => item.state === 'durable').length
				const volatileCount = result.saved.length - durableCount
				resultLine.textContent =
					`已通过「${this.engineLabel(result.engine)}」确认 ${result.saved.length} 项` +
					(durableCount ? `（${durableCount} 项持久化）` : '') +
					(volatileCount ? `（${volatileCount} 项仅内存回退，刷新会丢）` : '')
				resultLine.className = 'save-result ok'
				this.toast(resultLine.textContent, volatileCount && !durableCount ? 'warn' : 'ok')
				this.log(`保存到 ${result.engine}：成功 ${result.saved.length}，失败 0。`, 'ok')
			} else {
				resultLine.textContent = `成功 ${result.saved.length} 项，失败 ${result.failed.length} 项：${result.failed.map((item) => item.code).join(', ')}（失败项未记为持久成功）`
				resultLine.className = 'save-result bad'
				this.toast('部分写入失败：失败项保持失败状态，草稿仍可导出。', 'bad')
				this.log(`保存到 ${result.engine}：成功 ${result.saved.length}，失败 ${result.failed.length}（${result.failed.map((item) => `${item.key}:${item.code}`).join('; ')}）。`, 'bad')
			}
		} catch (error) {
			resultLine.textContent = `保存异常：${error.message}`
			resultLine.className = 'save-result bad'
			this.log(`保存异常：${error.message}`, 'bad')
		} finally {
			button.disabled = false
			this.busy = false
		}
	}

	onExport() {
		try {
			const json = this.store.exportJSON()
			const stamp = new Date().toISOString().replaceAll(':', '-').slice(0, 19)
			downloadText(`storage-bench-draft-${stamp}.json`, json)
			this.log('已导出当前草稿 JSON（含每项持久化状态台账）。', 'ok')
			this.toast('草稿已导出：导出文件包含真实持久化状态。', 'ok')
		} catch (error) {
			this.toast(`导出失败：${error.message}`, 'bad')
			this.log(`导出失败：${error.message}`, 'bad')
		}
	}

	async onImport(event) {
		const file = event.target.files?.[0]
		event.target.value = ''
		if (!file) return
		try {
			const text = await file.text()
			this.store.importDraft(text)
			this.renderDraft()
			await this.refreshCheck(false)
			this.log(`已导入草稿文件 ${file.name}；导入内容按未确认处理，需显式保存。`, 'warn')
			this.toast('导入完成：内容在内存中，保存确认后才会持久化。', 'warn')
		} catch (error) {
			this.toast(`导入失败：${error.message}`, 'bad')
			this.log(`导入失败：${error.message}`, 'bad')
		}
	}

	onScenario(mode) {
		this.rig.setScenario(mode)
		this.renderDraft()
		this.log(`故障场景切换为：${SCENARIO_LABEL[mode]}（仅作用于 IndexedDB / localStorage 等持久引擎，内存回退不受阻）。`, mode === 'healthy' ? 'info' : 'warn')
		this.toast(`故障注入：${SCENARIO_LABEL[mode]}`, mode === 'healthy' ? 'info' : 'warn')
	}

	openSwitchModal(engineName) {
		if (!this.rig.names().includes(engineName)) {
			this.toast('该引擎在当前环境不可用。', 'bad')
			return
		}
		this.switchTarget = engineName
		const snapshot = this.store.snapshot()
		const atRisk = snapshot.records.filter((record) => record.state !== 'durable')
		this.$('switch-body').innerHTML =
			`将从 <strong>${escapeHtml(this.engineLabel(snapshot.activeEngine))}</strong> 切换到 <strong>${escapeHtml(this.engineLabel(engineName))}</strong>。当前草稿内容保留在内存工作副本中，不会因切换丢失。`
		this.$('switch-risk').innerHTML = atRisk.length
			? atRisk.map((record) =>
				`<li>${escapeHtml(record.label)}：${STATE_LABEL[record.state]?.[0] || record.state}${record.errorCode ? `（${escapeHtml(record.errorCode)}）` : ''} —— 切换后请在新引擎显式保存</li>`).join('')
			: '<li style="border-left-color:#15803d;background:#dcfce7">全部单元均有一致的持久副本，切换不影响已确认内容。</li>'
		this.$('switch-modal').hidden = false
		this.$('modal-confirm').focus()
	}

	closeSwitchModal() {
		this.$('switch-modal').hidden = true
		this.switchTarget = null
	}

	confirmSwitch() {
		const target = this.switchTarget
		if (!target) return
		const previous = this.store.activeEngine
		this.store.setActiveEngine(target)
		this.renderDraft()
		this.closeSwitchModal()
		this.log(`存储引擎切换：${this.engineLabel(previous)} → ${this.engineLabel(target)}；草稿工作副本保留。`, 'info')
		this.toast(`已切换到 ${this.engineLabel(target)}，请点击“保存到当前引擎”确认写入。`, 'warn')
		this.refreshCheck(false)
	}

	async refreshCheck(announce = true) {
		try {
			this.refreshPlan = await this.store.planRefresh()
			const plan = this.refreshPlan
			const summary = this.$('refresh-summary')
			summary.textContent = plan.warning
			summary.className = 'refresh-summary ' + (plan.willLoseCount > 0 ? 'risk' : 'safe')
			if (announce) {
				this.log(`刷新检查：可恢复 ${plan.safe.length} 项；过期 ${plan.stale.length} 项；仅内存/失败 ${plan.lost.length} 项。`,
					plan.willLoseCount > 0 ? 'warn' : 'ok')
				this.toast(plan.warning, plan.willLoseCount > 0 ? 'warn' : 'ok')
			}
			return plan
		} catch (error) {
			this.$('refresh-summary').textContent = `刷新检查失败：${error.message}`
			this.$('refresh-summary').className = 'refresh-summary risk'
			return null
		}
	}

	async simulateRefresh() {
		const engine = this.store.activeEngine
		const dry = await this.store.simulateRefresh(engine)
		const report = this.$('refresh-report')
		report.hidden = false
		const lines = [
			`模拟刷新（从 ${this.engineLabel(engine)} 重新水合，不离开当前页面）`,
			`恢复单元：${dry.recovered.map((item) => `${item.key}@v${item.revision}`).join(', ') || '无'}`,
			`缺失单元：${dry.missing.join(', ') || '无'}`,
			'',
			'按当前后端逐单元比对当前工作内容：',
			...dry.plan.safe.map((item) => `  [可恢复] ${item.label} ← ${item.engine}（内容一致）`),
			...dry.plan.stale.map((item) => `  [会回退] ${item.label} ← ${item.engine} 保存于 ${item.savedAt}，刷新将丢弃未保存修改`),
			...dry.plan.lost.map((item) => `  [会丢失] ${item.label}：${item.reason}`),
			'',
			dry.plan.warning,
		]
		report.textContent = lines.join('\n')
		this.log(`模拟刷新完成：恢复 ${dry.recovered.length} 项，缺失 ${dry.missing.length} 项。`, dry.plan.willLoseCount ? 'warn' : 'ok')
		this.toast(dry.plan.warning, dry.plan.willLoseCount ? 'warn' : 'ok')
	}

	onBeforeUnload(event) {
		if (!this.store) return
		const atRisk = this.store.snapshot().records.filter((record) => record.state !== 'durable')
		if (atRisk.length > 0) {
			const names = atRisk.map((record) => record.label).join('、')
			const message = `以下内容尚未被持久存储确认（仅存在内存或写入失败）：${names}。刷新可能丢失，请先导出草稿。`
			event.preventDefault()
			event.returnValue = message
			return message
		}
		return undefined
	}

	async onMigrate() {
		const target = this.$('migrate-target').value
		if (!target) return
		try {
			const result = await this.store.migrateConfirmed(target)
			const report = this.$('migrate-report')
			report.hidden = false
			report.textContent = [
				`迁移目标：${this.engineLabel(target)}`,
				`已迁移 ${result.migrated.length} 项：${result.migrated.map((item) => `${item.label}（${item.from}→${item.to}）`).join('；') || '无'}`,
				`已存在跳过 ${result.already.length} 项：${result.already.map((item) => item.label).join('、') || '无'}`,
				`未确认跳过 ${result.skipped.length} 项：${result.skipped.map((item) => `${item.label}（${item.reason}）`).join('；') || '无'}`,
				'',
				'规则：只有 state=durable 的已确认单元参与迁移；内存未保存、volatile 回退与 failed 项一律不迁移。',
			].join('\n')
			this.log(`迁移到 ${target}：迁移 ${result.migrated.length}，已存在 ${result.already.length}，跳过未确认 ${result.skipped.length}。`, 'ok')
			this.toast(`迁移完成：${result.migrated.length} 项已确认内容迁入 ${this.engineLabel(target)}。`, 'ok')
			await this.refreshCheck(false)
		} catch (error) {
			this.toast(`迁移失败：${error.message}`, 'bad')
			this.log(`迁移失败：${error.message}`, 'bad')
		}
	}

	async connectClient(announce = false) {
		const base = this.$('api-base').value.trim()
		this.client = new SimClient(base, {
			timeoutMs: 500,
			maxAttempts: 2,
			backoffMs: 80,
			onAttempt: (record) => this.appendAttempt(record),
		})
		if (!this.runner) {
			this.runner = new ExperimentRunner({
				client: this.client,
				onUpdate: (snapshot) => this.renderExperiment(snapshot),
			})
			this.renderExperiment(this.runner.snapshot())
		} else {
			this.runner.client = this.client
		}
		const status = this.$('api-status')
		status.textContent = '连接中…'
		status.className = 'api-status muted'
		this.$('pill-server').className = 'pill pill-muted'
		this.$('pill-server').textContent = 'Go 模拟接口：连接中…'
		try {
			const health = await this.client.health()
			const stats = health.stats || {}
			status.textContent = `已连接 ${health.service || 'storage-bench-sim'}（items ${stats.items ?? 0} / requests ${stats.requests ?? 0}）`
			status.className = 'api-status ok'
			this.$('pill-server').className = 'pill pill-ok'
			this.$('pill-server').textContent = 'Go 模拟接口：已连接'
			this.log(`Go 模拟接口健康检查通过：${base || '同源（Go 托管页面）'} /api/health`, 'ok')
			await this.refreshServerStateAndDiff(false)
			if (announce) this.toast('Go 模拟接口连接成功。', 'ok')
		} catch (error) {
			status.textContent = `连接失败：${error.message}（可运行 npm run serve 或 go run ./cmd/server）`
			status.className = 'api-status bad'
			this.$('pill-server').className = 'pill pill-bad'
			this.$('pill-server').textContent = 'Go 模拟接口：未连接'
			this.log(`Go 接口连接失败：${error.message}`, 'bad')
			if (announce) this.toast(`无法连接 Go 模拟接口：${error.message}`, 'bad')
		}
	}

	async ensureClient() {
		if (!this.client || !this.runner) await this.connectClient(false)
		return this.client
	}

	appendAttempt(record) {
		const time = new Date().toLocaleTimeString('zh-CN', { hour12: false })
		const extra = record.code ? ` ${record.code}` : record.replay ? ' replay' : ''
		this.attemptLines.push({
			time,
			text: `${record.key} · 第${record.attempt}次 → ${record.outcome}${extra} (${record.elapsedMs}ms)`,
			kind: record.outcome === 'ok' ? 'ok' : record.outcome === 'timeout' ? 'warn' : 'bad',
		})
		if (this.attemptLines.length > 120) this.attemptLines.shift()
		const box = this.$('attempt-log')
		if (box) {
			box.innerHTML = this.attemptLines.map((line) =>
				`<span class="log-${line.kind}">[${escapeHtml(line.time)}] ${escapeHtml(line.text)}</span>`).join('\n')
			box.scrollTop = box.scrollHeight
		}
	}

	renderExperiment(snapshot) {
		if (!snapshot && this.runner) snapshot = this.runner.snapshot()
		if (!snapshot) return
		const summary = snapshot.summary
		this.$('exp-summary').innerHTML = [
			`<span class="chip">共 ${summary.total} 步</span>`,
			`<span class="chip chip-ok">成功 ${summary.succeeded}</span>`,
			`<span class="chip chip-bad">失败 ${summary.failed}</span>`,
			`<span class="chip chip-run">待执行/运行 ${summary.pending}</span>`,
			`<span class="chip">调度执行 ${summary.executions} 次</span>`,
		].join('')
		this.$('success-count').textContent = String(summary.succeeded)
		this.$('failed-count').textContent = String(summary.failed)
		const succeeded = snapshot.steps.filter((step) => step.status === 'succeeded')
		const failed = snapshot.steps.filter((step) => step.status === 'failed')
		this.$('success-list').innerHTML = succeeded.length
			? succeeded.map((step) => this.renderStepItem(step)).join('')
			: '<li class="empty">暂无成功项</li>'
		this.$('failed-list').innerHTML = failed.length
			? failed.map((step) => this.renderStepItem(step)).join('')
			: '<li class="empty">暂无失败项</li>'
	}

	renderStepItem(step) {
		const [badgeLabel, badgeClass] = STATE_LABEL[step.status] || STATE_LABEL.pending
		const trail = (step.attemptsLog || []).map((attempt) =>
			`#${attempt.attempt}:${attempt.outcome}${attempt.code ? `(${attempt.code})` : ''}${attempt.replay ? '/replay' : ''}`).join(' → ')
		return `<li class="step-item is-${step.status}">
			<div class="step-top">
				<span class="step-title">${escapeHtml(step.title)}</span>
				<span class="badge ${badgeClass}">${badgeLabel}</span>
			</div>
			<div class="step-meta">${escapeHtml(step.key)} ｜ 步骤调度 ${step.executions} 次 ｜ HTTP 尝试 ${step.httpAttempts} 次</div>
			<div class="step-meta">幂等键 ${escapeHtml(step.idempotencyKey || '—')}</div>
			${trail ? `<div class="step-meta">尝试轨迹：${escapeHtml(trail)}</div>` : ''}
			${step.errorCode ? `<div class="step-error">${escapeHtml(step.errorCode)}：${escapeHtml(step.errorMessage || '')}</div>` : ''}
			${step.status === STEP_FAILED ? `<div class="step-actions"><button type="button" class="btn btn-sm" data-retry-step="${escapeHtml(step.id)}">仅重试此项</button></div>` : ''}
		</li>`
	}

	async onFaultApply() {
		try {
			const client = await this.ensureClient()
			const key = this.$('fault-key').value.trim()
			const fault = {
				mode: this.$('fault-mode').value,
				delayMs: Number(this.$('fault-delay').value) || 0,
				failAttempts: Number(this.$('fault-attempts').value) || 0,
				scope: key ? 'key' : 'global',
				...(key ? { key } : {}),
			}
			await client.configureFault(fault)
			this.log(`故障规则已注入：${fault.mode}${key ? ` @ ${key}` : '（全局）'} delay=${fault.delayMs}ms failAttempts=${fault.failAttempts}。`, 'warn')
			this.toast('故障规则已注入 Go 模拟器。', 'warn')
			await this.refreshServerStateAndDiff(false)
		} catch (error) {
			this.toast(`注入故障失败：${error.message}`, 'bad')
			this.log(`注入故障失败：${error.message}`, 'bad')
		}
	}

	async onFaultClear() {
		try {
			const client = await this.ensureClient()
			const key = this.$('fault-key').value.trim()
			await client.clearFaults(key || undefined)
			this.log(`故障已清除${key ? `（key=${key}）` : '（全部规则）'}：模拟存储恢复。`, 'ok')
			this.toast('故障已清除，存储能力恢复。', 'ok')
			await this.refreshServerStateAndDiff(false)
		} catch (error) {
			this.toast(`清除故障失败：${error.message}`, 'bad')
		}
	}

	async onServerReset() {
		try {
			const client = await this.ensureClient()
			await client.resetExperiment()
			this.runner?.reset()
			this.attemptLines = []
			this.$('attempt-log').innerHTML = ''
			this.renderExperiment()
			this.log('Go 服务端数据与故障规则已重置，实验运行态已清空。', 'info')
			this.toast('服务端实验数据已重置。', 'info')
			await this.refreshServerStateAndDiff(false)
		} catch (error) {
			this.toast(`重置失败：${error.message}`, 'bad')
		}
	}

	async runPreset() {
		if (this.busy) return
		this.busy = true
		try {
			const client = await this.ensureClient()
			await client.resetExperiment()
			this.runner.reset()
			this.attemptLines = []
			this.$('attempt-log').innerHTML = ''

			const script = [
				{ scope: 'key', key: 'exp:timeout-resend', mode: 'timeout-once', delayMs: 900 },
				{ scope: 'key', key: 'exp:flaky', mode: 'flaky-503', failAttempts: 1 },
				{ scope: 'key', key: 'exp:quota', mode: 'quota' },
				{ scope: 'key', key: 'exp:privacy', mode: 'privacy' },
				{ scope: 'key', key: 'exp:timeout-lost', mode: 'timeout-always', delayMs: 900 },
			]
			for (const fault of script) await client.configureFault(fault)
			this.log('超时重发剧本已加载：timeout-once / flaky-503 / quota / privacy / timeout-always。', 'info')
			this.toast('剧本运行中：超时项约需 1–2 秒…', 'info')

			await this.runner.runAll()
			await this.refreshServerStateAndDiff(true)
			const summary = this.runner.summary()
			this.log(`剧本运行结束：成功 ${summary.succeeded}，失败 ${summary.failed}，步骤调度 ${summary.executions} 次。`,
				summary.failed > 0 ? 'warn' : 'ok')
			this.toast(`实验完成：成功 ${summary.succeeded} 项 / 失败 ${summary.failed} 项；成功项已单独保留。`,
				summary.failed > 0 ? 'warn' : 'ok')
		} catch (error) {
			this.toast(`剧本运行失败：${error.message}`, 'bad')
			this.log(`剧本运行失败：${error.message}`, 'bad')
		} finally {
			this.busy = false
		}
	}

	async onRunAll() {
		if (this.busy) return
		this.busy = true
		try {
			await this.ensureClient()
			await this.runner.runAll()
			await this.refreshServerStateAndDiff(true)
		} catch (error) {
			this.toast(`运行失败：${error.message}`, 'bad')
		} finally {
			this.busy = false
		}
	}

	async onRetryFailed(recoverStorage) {
		if (this.busy) return
		this.busy = true
		try {
			await this.ensureClient()
			if (recoverStorage) {
				await this.client.clearFaults()
				this.log('已清除全部 Go 故障规则（模拟存储恢复），随后只重试失败项。', 'ok')
			}
			const result = await this.runner.retryFailed()
			await this.refreshServerStateAndDiff(true)
			this.log(`重试失败项：${result.retriedIds.join(', ') || '无'}；成功项未重新调度。`, 'info')
			this.toast(`已重试 ${result.retriedIds.length} 个失败项；成功项保持不变、未重复执行。`, 'ok')
		} catch (error) {
			this.toast(`重试失败：${error.message}`, 'bad')
		} finally {
			this.busy = false
		}
	}

	async onRetryStep(stepId) {
		try {
			await this.ensureClient()
			const result = await this.runner.retryStep(stepId)
			if (result?.skipped) {
				this.toast(`该步骤状态为 ${result.reason}，无需重试。`, 'info')
				return
			}
			await this.refreshServerStateAndDiff(true)
		} catch (error) {
			this.toast(`单项重试失败：${error.message}`, 'bad')
		}
	}

	onResetRun() {
		this.runner?.reset()
		this.renderExperiment()
		this.log('实验运行态已重置为全部待执行（不影响 Go 服务端数据，可用“重置服务端数据”清空）。', 'info')
		this.toast('实验已重置。', 'info')
	}

	async refreshServerStateAndDiff(announce = false) {
		if (!this.client) return
		try {
			this.serverState = await this.client.serverState()
			this.renderServerState(this.serverState)
			if (this.runner) {
				this.renderDiff(buildDiff(this.runner.snapshot(), this.serverState))
			}
			if (announce) this.log('已拉取 /api/sim/state 并完成差异对照。', 'info')
		} catch (error) {
			this.log(`拉取服务端状态失败：${error.message}`, 'bad')
		}
	}

	renderServerState(state) {
		const stats = state.stats || {}
		this.$('server-state').innerHTML = [
			`<div class="state-line">items=${stats.items ?? state.items?.length ?? 0} ｜ requests=${stats.requests ?? state.requests?.length ?? 0} ｜ applied=${stats.appliedWrites ?? 0} ｜ deduped=${stats.dedupedResends ?? 0} ｜ rejected=${stats.rejectedWrites ?? 0}</div>`,
			...(state.items || []).map((item) =>
				`<div class="state-line">● ${escapeHtml(item.key)} · rev=${item.revision} · idem=${escapeHtml(item.idempotencyKey)} · ${escapeHtml(item.appliedAt)}</div>`),
		].join('')
		const logBox = this.$('server-log')
		logBox.innerHTML = (state.requests || []).slice(-80).map((entry) => {
			const kind = entry.applied ? 'ok' : entry.outcome.includes('rejected') ? 'bad' : entry.outcome === 'transient-503' ? 'warn' : 'info'
			return `<span class="log-${kind}">#${entry.seq} ${escapeHtml(entry.key)} attempt=${entry.attempt} ${escapeHtml(entry.faultMode)} → ${escapeHtml(entry.outcome)}${entry.applied ? ' [applied]' : ''}${entry.delayMs ? ` delay=${entry.delayMs}ms` : ''}</span>`
		}).join('\n')
		logBox.scrollTop = logBox.scrollHeight
	}

	renderDiff(rows) {
		const verdictMeta = {
			consistent: ['一致', 'verdict-consistent'],
			'consistent-failure': ['一致失败', 'verdict-consistent-failure'],
			'diverged-timeout-applied': ['差异·超时已落库', 'verdict-diverged-timeout-applied'],
			'diverged-client-only': ['差异·仅客户端', 'verdict-diverged-client-only'],
			pending: ['未执行', 'verdict-pending'],
		}
		this.$('diff-body').innerHTML = rows.map((row) => {
			const [verdictLabel, verdictClass] = verdictMeta[row.verdict] || verdictMeta.pending
			const clientBadge = STATE_LABEL[row.clientStatus]?.[0] || row.clientStatus
			return `<tr>
				<td><strong>${escapeHtml(row.title)}</strong><div class="step-meta">${escapeHtml(row.key)}</div></td>
				<td><span class="badge ${STATE_LABEL[row.clientStatus]?.[1] || 'badge-pending'}">${clientBadge}</span>${row.errorCode ? `<div class="step-error">${escapeHtml(row.errorCode)}</div>` : ''}</td>
				<td class="mono-cell">${row.httpAttempts} 次<br /><span class="step-meta">调度 ${row.executions}</span></td>
				<td>${row.serverApplied ? `<span class="badge badge-succeeded">已落库 rev=${row.serverRevision}</span>` : '<span class="badge badge-pending">无 item</span>'}<div class="step-meta">请求 ${row.serverRequests} ｜ apply ${row.appliedRequests}</div></td>
				<td><span class="verdict ${verdictClass}">${verdictLabel}</span><div class="diff-explain">${escapeHtml(row.explanation)}</div></td>
			</tr>`
		}).join('')
		const counts = summarizeDiff(rows)
		this.$('diff-summary').textContent = Object.entries(counts)
			.map(([key, value]) => `${key}=${value}`).join(' ｜ ')
	}
}

// Bootstrap when loaded by the browser page. Node tests import the pure
// modules directly and never import app.js.
if (typeof document !== 'undefined') {
	window.__benchApp = new BenchApp()
}
