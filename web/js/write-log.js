// Records the format and source of every clipboard write. Repeated copies of
// the same content with the same hidden formats are collapsed so duplicate
// writes never stack extra hidden format entries.

export function fingerprint(record) {
	const formats = [...(record.formats || [])].map((item) => `${item.format}=${item.value}`)
	return [record.content || '', record.source || '', ...formats].join('|')
}

export function createWriteLog() {
	const records = []
	const seen = new Set()

	return {
		add(record) {
			const entry = {
				content: record.content ?? '',
				format: record.format || 'text/plain',
				source: record.source || 'unknown',
				formats: [...(record.formats || [])],
				at: record.at || new Date().toISOString(),
				deduped: false,
			}
			const key = fingerprint(entry)
			if (seen.has(key)) {
				entry.deduped = true
				records.push(entry)
				return { entry, added: false }
			}
			seen.add(key)
			records.push(entry)
			return { entry, added: true }
		},

			// Hidden formats are unique per content: a second copy of the same
			// content reuses the existing hidden format set instead of appending.
		mergeHiddenFormats(content, hiddenFormats) {
			const existing = records.find(
				(record) => record.content === content && record.formats.length > 0
			)
			if (!existing) {
				return [...hiddenFormats]
			}
			const known = new Set(existing.formats.map((item) => item.format))
			const merged = [...existing.formats]
			for (const item of hiddenFormats) {
				if (!known.has(item.format)) {
					merged.push(item)
					known.add(item.format)
				}
			}
			return merged
		},

		all() {
			return records.map((record) => ({ ...record, formats: [...record.formats] }))
		},

		clear() {
			records.length = 0
			seen.clear()
		},
	}
}
