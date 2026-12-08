// 客户卡片元素模块：升级后就地渲染，保留静态 DOM 与用户输入。
export default function render(host, record) {
  const existingNote = host.querySelector('textarea[name="note"]');
  const noteValue = existingNote?.value ?? '';

  host.classList.add('upgraded');
  host.innerHTML = `
    <div class="card-head">
      <span class="badge">${record.kind}</span>
      <strong class="card-title"></strong>
    </div>
    <p class="card-summary"></p>
    <dl class="card-meta">
      <div><dt>业务键</dt><dd class="meta-key"></dd></div>
      <div><dt>负载</dt><dd class="meta-payload"></dd></div>
      <div><dt>更新时间</dt><dd class="meta-updated"></dd></div>
    </dl>
    <label class="note-label">跟进备注
      <textarea name="note" rows="2" placeholder="升级后输入内容应被保留"></textarea>
    </label>
    <footer class="card-foot">
      <span class="state-tag">已升级</span>
      <button type="button" class="focus-probe">聚焦测试按钮</button>
    </footer>
  `;

  host.querySelector('.card-title').textContent = record.name;
  host.querySelector('.card-summary').textContent = record.summary;
  host.querySelector('.meta-key').textContent = record.bizKey;
  host.querySelector('.meta-payload').textContent = record.payload;
  host.querySelector('.meta-updated').textContent = new Date(record.updatedAt).toLocaleString();

  const note = host.querySelector('textarea[name="note"]');
  note.value = noteValue;
}
