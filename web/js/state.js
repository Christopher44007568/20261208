// Shared UI state. Per-script configs are stored independently so editing
// or resetting one writing system never mutates the others.

import { SCRIPTS } from './typography.js';

export function createState() {
	return {
		activeScript: SCRIPTS[0],
		configs: {},
		metrics: {},
		health: 'unknown',
	};
}

export function setScriptConfig(state, script, config) {
	state.configs[script] = { ...config };
}

export function getScriptConfig(state, script) {
	return state.configs[script] ? { ...state.configs[script] } : null;
}

export function activeConfig(state) {
	return getScriptConfig(state, state.activeScript);
}

// Merge a full server payload (keyed by script) into the independent map.
export function mergeAllConfigs(state, all) {
	for (const script of SCRIPTS) {
		if (all[script]) {
			setScriptConfig(state, script, all[script]);
		}
	}
}
