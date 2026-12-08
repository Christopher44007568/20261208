// Renders the manual-copy fallback surface and transient status prompts.
// Error prompts carry aria-live="assertive" but are never exposed as success;
// callers decide which status type to emit.

export const STATUS_TYPES = Object.freeze({
	SUCCESS: 'success',
	ERROR: 'error',
	INFO: 'info',
})

export function createFallbackUi(documentRef, mount) {
	const root = documentRef.createElement('section')
	root.hidden = true
	root.className = 'clipboard-fallback'
	root.setAttribute('role', 'dialog')
	root.setAttribute('aria-label', '手动复制')

	const title = documentRef.createElement('h3')
	title.textContent = '无法自动复制，请手动复制'

	const textarea = documentRef.createElement('textarea')
	textarea.setAttribute('readonly', '')
	textarea.className = 'clipboard-fallback__text'

	const hint = documentRef.createElement('p')
	hint.className = 'clipboard-fallback__hint'
	hint.textContent = '选中下方内容并按 Ctrl/Cmd + C 完成复制。'

	const closeButton = documentRef.createElement('button')
	closeButton.type = 'button'
	closeButton.className = 'clipboard-fallback__close'
	closeButton.textContent = '关闭'

	const status = documentRef.createElement('p')
	status.className = 'clipboard-fallback__status'
	status.setAttribute('role', 'status')

	root.append(title, hint, textarea, closeButton, status)
	mount.appendChild(root)

	let closeHandler = null
	closeButton.addEventListener('click', () => {
		if (closeHandler) {
			closeHandler()
		}
	})

	return {
		root,
		textarea,
		closeButton,
		status,

		show(content) {
			textarea.value = content
			root.hidden = false
		},

		hide() {
			root.hidden = true
		},

	get visible() {
		return root.hidden === false
		},

		onClose(handler) {
			closeHandler = handler
		},

		setStatus(message, type = STATUS_TYPES.INFO) {
			if (!Object.values(STATUS_TYPES).includes(type)) {
				throw new Error(`unknown status type: ${type}`)
			}
			status.textContent = message
			status.dataset.status = type
			status.setAttribute('aria-live', type === STATUS_TYPES.ERROR ? 'assertive' : 'polite')
		},

		clearStatus() {
			status.textContent = ''
			delete status.dataset.status
		},

		focusText() {
			textarea.focus()
			textarea.select && textarea.select()
		},

		destroy() {
			closeHandler = null
			if (root.parentNode) {
				root.parentNode.removeChild(root)
			}
		},
	}
}
