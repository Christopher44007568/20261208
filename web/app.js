import { formatEdit } from './engine.js';
import { knownRegions, lookupRule } from './rules.js';
import { Mode, RemoteFormatter, FormatterError } from './formatter-client.js';

// PhoneWidget owns the input state. The canonical state is the region plus
// national-significant digits; everything visible is derived from them.
export class PhoneWidget {
  constructor({ input, regionSelect, confirmBar, statusEl, jobsEl, formatter }) {
    this.input = input;
    this.regionSelect = regionSelect;
    this.confirmBar = confirmBar;
    this.statusEl = statusEl;
    this.jobsEl = jobsEl;
    this.formatter = formatter;
    this.region = regionSelect.value;
    this.lastSource = 'init';
    this.pendingConfirm = null;
    this.currentJob = null;
    this.#bindEvents();
    this.#rerender(undefined, 'init');
  }

  #bindEvents() {
    this.input.addEventListener('keydown', (event) => this.#onKeydown(event));
    this.input.addEventListener('paste', () => {
      this.lastSource = 'paste';
    });
    this.input.addEventListener('input', () => {
      const source = this.lastSource === 'paste' ? 'paste' : 'type';
      this.lastSource = 'type';
      this.#applyEdit(source);
    });
    this.regionSelect.addEventListener('change', () => this.#onRegionChange());
  }

  // Explicit backspace: when the caret sits just after a separator or
  // inside the fixed prefix, delete the preceding/first national digit
  // instead of only swallowing a space.
  #onKeydown(event) {
    if (event.key === 'Backspace') {
      this.lastSource = 'backspace';
      const caret = this.input.selectionStart;
      if (this.input.selectionStart !== this.input.selectionEnd) return; // native range delete
      const { rule } = lookupRule(this.region);
      if (!rule.known) return; // fallback text has no fixed prefix/separators
      const prefixEnd = rule.countryCode.length + 1; // "+CC"
      if (caret < prefixEnd) {
        event.preventDefault();
        this.#removeNationalDigit(0);
        return;
      }
      // Skip a grouping space so the digit before it is deleted instead.
      const adjustedCaret = this.input.value[caret - 1] === ' ' ? caret - 1 : caret;
      const before = this.input.value.slice(0, adjustedCaret);
      const nationalCaret = this.#nationalCaretFromText(before);
      event.preventDefault();
      this.#removeNationalDigit(nationalCaret - 1);
    }
    if (event.key === 'Delete') {
      this.lastSource = 'delete';
    }
  }

  #nationalCaretFromText(textSlice) {
    let digits = 0;
    for (const ch of textSlice) {
      if (ch >= '0' && ch <= '9') digits += 1;
    }
    const { rule } = lookupRule(this.region);
    return Math.max(0, digits - rule.countryCode.length);
  }

  #removeNationalDigit(index) {
    const current = formatEdit({
      region: this.region,
      rawText: this.input.value,
      caret: this.input.selectionStart,
      source: 'backspace',
    });
    const digits = current.national;
    if (index < 0 || index >= digits.length) return;
    const next = digits.slice(0, index) + digits.slice(index + 1);
    this.#commitNational(next, 'backspace', index);
  }

  #applyEdit(source) {
    const raw = this.input.value;
    const caret = this.input.selectionStart ?? undefined;
    const local = formatEdit({ region: this.region, rawText: raw, caret, source });
    // Local engine updates the field instantly so typing never blocks.
    this.input.value = local.formatted;
    if (local.caret !== undefined) this.input.setSelectionRange(local.caret, local.caret);
    this.#setStatus(local);
    this.#dispatchRemote(local, raw, caret, source);
  }

  // Reformat an explicit national digit string (used by backspace handling
  // and region switches) and restore a sensible caret.
  #commitNational(national, source, nationalCaret) {
    const raw = national;
    const local = formatEdit({ region: this.region, rawText: raw, caret: nationalCaret, source });
    this.input.value = local.formatted;
    if (local.caret !== undefined) this.input.setSelectionRange(local.caret, local.caret);
    this.#setStatus(local);
    this.#dispatchRemote(local, raw, nationalCaret, source);
  }

  #rerender(caret, source) {
    const local = formatEdit({
      region: this.region,
      rawText: this.input.value,
      caret,
      source,
    });
    this.input.value = local.formatted;
    if (local.caret !== undefined) this.input.setSelectionRange(local.caret, local.caret);
    this.#setStatus(local);
  }

  #onRegionChange() {
    const nextRegion = this.regionSelect.value;
    if (nextRegion === this.region) return;
    const current = formatEdit({
      region: this.region,
      rawText: this.input.value,
      caret: this.input.selectionStart,
      source: 'region',
    });
    const { rule: nextRule } = lookupRule(nextRegion);
    const prefixNote = current.prefixStripped
      ? `当前前缀 ${current.prefixStripped} 将被 ${nextRule.known ? `+${nextRule.countryCode}` : '（未知地区无前缀）'} 替换`
      : '';

    // Never silently drop entered digits: require confirmation when a
    // country prefix is about to be replaced.
    if (current.national.length > 0 && current.prefixStripped) {
      this.regionSelect.value = this.region; // revert until the user decides
      this.#askConfirm(nextRegion, current.national, prefixNote);
      return;
    }
    this.#switchRegion(nextRegion, current.national);
  }

  #askConfirm(nextRegion, national, note) {
    this.confirmBar.hidden = false;
    this.confirmBar.querySelector('[data-confirm-text]').textContent =
      `切换到 ${nextRegion}：${note}，保留 ${national.length} 位可转换数字。是否继续？`;
    const yes = this.confirmBar.querySelector('[data-confirm-yes]');
    const no = this.confirmBar.querySelector('[data-confirm-no]');
    this.pendingConfirm = { nextRegion, national, yes, no };

    const cleanup = () => {
      this.confirmBar.hidden = true;
      yes.removeEventListener('click', onYes);
      no.removeEventListener('click', onNo);
      this.pendingConfirm = null;
    };
    const onYes = () => {
      const pending = this.pendingConfirm;
      cleanup();
      if (pending) this.#switchRegion(pending.nextRegion, pending.national);
    };
    const onNo = () => {
      cleanup();
      this.regionSelect.value = this.region;
    };
    yes.addEventListener('click', onYes);
    no.addEventListener('click', onNo);
  }

  #switchRegion(nextRegion, national) {
    this.region = nextRegion;
    this.regionSelect.value = nextRegion;
    // Convertible digits survive; the new rule re-derives the prefix,
    // grouping and any length truncation.
    const local = formatEdit({ region: nextRegion, rawText: national, caret: 0, source: 'region' });
    this.input.value = local.formatted;
    if (local.caret !== undefined) this.input.setSelectionRange(local.caret, local.caret);
    this.#setStatus(local);
    this.#dispatchRemote(local, national, 0, 'region');
  }

  #setStatus(local) {
    const parts = [];
    parts.push(local.known ? `规则：${local.region}` : `未知地区 ${local.region}（保守回退）`);
    parts.push(`国内有效数字：${local.national.length} 位`);
    if (local.truncated) parts.push('已截断超长数字');
    if (local.prefixStripped) parts.push(`已处理前缀：${local.prefixStripped}`);
    if (local.unprocessed.length) {
      parts.push(`未处理位置：[${local.unprocessed.join(', ')}]`);
    }
    this.statusEl.textContent = parts.join(' · ');
  }

  #dispatchRemote(local, rawText, caret, source) {
    const job = this.formatter.buildJob(this.region, rawText, caret, source);
    this.currentJob = job;
    this.formatter
      .submit(job)
      .then((result) => {
        if (result.formatted === local.formatted) {
          job.note = 'server matched local engine';
        } else {
          job.note = 'server differed';
        }
        this.#renderJobs();
      })
      .catch((err) => {
        if (!(err instanceof FormatterError)) throw err;
        this.#handleFormatterFailure(err, local);
        this.#renderJobs();
      });
    this.#renderJobs();
  }

  #handleFormatterFailure(error, local) {
    const { kind, job } = error;
    if (kind === 'offline') {
      this.statusEl.textContent += ' · 接口离线：使用本地保守格式化';
    } else if (kind === 'timeout') {
      this.statusEl.textContent += ` · 接口超时：任务 #${job.id} 已终止，保留来源 ${job.source}`;
    } else if (kind === 'aborted') {
      this.statusEl.textContent +=
        ` · 任务已取消：来源 ${job.source}，未处理位置 [${local.unprocessed.join(', ')}]`;
    } else {
      this.statusEl.textContent += ' · 本地格式化生效（未连接格式化 API）';
    }
  }

  #renderJobs() {
    const recent = this.formatter.jobs.slice(-6).reverse();
    this.jobsEl.innerHTML = '';
    for (const job of recent) {
      const row = document.createElement('li');
      const positions = job.result?.unprocessed;
      const positionNote = positions && positions.length ? `未处理 [${positions.join(',')}]` : '全部处理';
      row.textContent =
        `#${job.id} ${job.status} · 来源 ${job.source} · ${positionNote}` +
        (job.error ? ` · ${job.error.kind}` : '') +
        (job.note ? ` · ${job.note}` : '');
      if (job.status === 'running' || job.status === 'queued') {
        const cancel = document.createElement('button');
        cancel.type = 'button';
        cancel.textContent = '取消';
        cancel.addEventListener('click', () => this.formatter.cancel(job.id));
        row.append(' ', cancel);
      }
      this.jobsEl.append(row);
    }
  }
}

export function bootstrap() {
  const formatter = new RemoteFormatter('');
  const widget = new PhoneWidget({
    input: document.querySelector('[data-phone-input]'),
    regionSelect: document.querySelector('[data-region]'),
    confirmBar: document.querySelector('[data-confirm]'),
    statusEl: document.querySelector('[data-status]'),
    jobsEl: document.querySelector('[data-jobs]'),
    formatter,
  });

  const regionSelect = document.querySelector('[data-region]');
  for (const region of knownRegions()) {
    const option = document.createElement('option');
    option.value = region;
    option.textContent = region;
    regionSelect.append(option);
  }

  const modeSelect = document.querySelector('[data-mode]');
  modeSelect.addEventListener('change', async () => {
    formatter.setMode(modeSelect.value);
    try {
      await formatter.setServerMode(modeSelect.value);
    } catch {
      // Per-request header still drives behavior even if global set fails.
    }
  });

  const cancelAll = document.querySelector('[data-cancel-all]');
  cancelAll.addEventListener('click', () => {
    for (const job of formatter.jobs) {
      formatter.cancel(job.id);
    }
  });

  return { widget, formatter };
}
