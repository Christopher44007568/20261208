// Undo/redo stack. Each snapshot stores the full document plus the focused
// block id so a restore returns both position and focus.

const MAX_STACK = 100;

export function cloneState(state) {
	return {
		blocks: state.blocks.map((b) => ({ ...b, children: [...b.children] })),
		order: [...state.order],
		refs: state.refs.map((r) => ({ ...r })),
		pending: state.pending.map((b) => ({ ...b, children: [...b.children] })),
	};
}

export class History {
	constructor(initialState) {
		this.undoStack = [];
		this.redoStack = [];
		this.base = cloneState(initialState);
	}

	// Record the state *before* a mutation, plus where focus currently is.
	push(state, focusId = null, selection = null) {
		this.undoStack.push({
			state: cloneState(state),
			focusId,
			selection,
		});
		if (this.undoStack.length > MAX_STACK) {
			this.undoStack.shift();
		}
		this.redoStack = [];
	}

	canUndo() {
		return this.undoStack.length > 0;
	}

	canRedo() {
		return this.redoStack.length > 0;
	}

	undo(currentState, currentFocusId = null, currentSelection = null) {
		const entry = this.undoStack.pop();
		if (!entry) {
			return null;
		}
		this.redoStack.push({
			state: cloneState(currentState),
			focusId: currentFocusId,
			selection: currentSelection,
		});
		return entry;
	}

	redo(currentState, currentFocusId = null, currentSelection = null) {
		const entry = this.redoStack.pop();
		if (!entry) {
			return null;
		}
		this.undoStack.push({
			state: cloneState(currentState),
			focusId: currentFocusId,
			selection: currentSelection,
		});
		return entry;
	}
}
