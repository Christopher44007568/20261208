// Minimal DOM/history fakes, just enough to drive the fallback controller in
// Node without pulling in a browser dependency.

export class FakeElement {
	constructor(tagName) {
		this.tagName = tagName.toUpperCase()
		this.children = []
		this.parentNode = null
		this.attributes = {}
		this.dataset = {}
		this.style = {}
		this.hidden = false
		this.value = ''
		this.textContent = ''
		this.className = ''
		this.type = ''
		this.listeners = new Map()
	}

	setAttribute(name, value) {
		this.attributes[name] = String(value)
	}

	getAttribute(name) {
		return name in this.attributes ? this.attributes[name] : null
	}

	removeAttribute(name) {
		delete this.attributes[name]
	}

	append(...nodes) {
		for (const node of nodes) {
			node.parentNode = this
			this.children.push(node)
		}
	}

	appendChild(node) {
		this.append(node)
		return node
	}

	removeChild(node) {
		this.children = this.children.filter((child) => child !== node)
		node.parentNode = null
		return node
	}

	addEventListener(type, handler) {
		if (!this.listeners.has(type)) {
			this.listeners.set(type, new Set())
		}
		this.listeners.get(type).add(handler)
	}

	removeEventListener(type, handler) {
		this.listeners.get(type)?.delete(handler)
	}

	dispatch(type, event = {}) {
		for (const handler of this.listeners.get(type) || []) {
			handler(event)
		}
	}

	focus() {
		this.ownerDocument.activeElement = this
	}

	select() {
		this.selected = true
	}
}

export class FakeHistory {
	constructor(windowRef) {
		this.windowRef = windowRef
		this.stack = [null]
		this.index = 0
	}

	pushState(state) {
		this.stack = this.stack.slice(0, this.index + 1)
		this.stack.push(state)
		this.index = this.stack.length - 1
	}

	back() {
		if (this.index === 0) {
			return
		}
		this.index -= 1
		const state = this.stack[this.index]
		this.windowRef.dispatch('popstate', { state })
	}
}

export function createFakeEnv(overrides = {}) {
	const windowListeners = new Map()
	const windowRef = {
		dispatch(type, event) {
			for (const handler of windowListeners.get(type) || []) {
				handler(event)
			}
		},
		addEventListener(type, handler) {
			if (!windowListeners.has(type)) {
				windowListeners.set(type, new Set())
			}
			windowListeners.get(type).add(handler)
		},
		removeEventListener(type, handler) {
			windowListeners.get(type)?.delete(handler)
		},
	}

	const body = new FakeElement('body')
	const documentRef = {
		hidden: false,
		body,
		activeElement: null,
		createElement: (tag) => {
			const element = new FakeElement(tag)
			element.ownerDocument = documentRef
			return element
		},
		execCommand: overrides.execCommand === undefined ? () => true : overrides.execCommand,
		querySelector: overrides.querySelector || (() => new FakeElement('button')),
	}

	windowRef.document = documentRef
	windowRef.history = new FakeHistory(windowRef)
	windowRef.navigator = overrides.navigator || {}

	return { windowRef, documentRef, body, windowListeners }
}
