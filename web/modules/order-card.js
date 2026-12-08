// 订单卡片元素模块。
export default function render(host, record) {
  const existingNote = host.querySelector('textarea[name="note"]');
  const noteValue = existingNote?.value ?? '';

  host.classList.add('upgraded');
  host.innerHTML = `
    <div class="card-head">
      <span class="badge order">${record.kind}</span>
      <strong class="card-title"></strong>
    </div>
    <p class="card-summary"></p>
    <dl class="card-meta">
      <div><dt>业务键</dt><dd class="meta-key"></dd></div>
      <div><dt>履约信息</dt><dd class="meta-payload"></dd></div>
    </dl>
    <label class="note-label">处理备注
      <textarea name="note" rows="2"></textarea>
    </label>
    <footer class="card-foot"><span class="state-tag">已升级</span></footer>
  `;

  host.querySelector('.card-title').textContent = record.name;
  host.querySelector('.card-summary').textContent = record.summary;
  host.querySelector('.meta-key').textContent = record.bizKey;
  host.querySelector('.meta-payload').textContent = record.payload;
  host.querySelector('textarea[name="note"]').value = noteValue;
}
