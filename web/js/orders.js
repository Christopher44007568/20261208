// 演示业务页的订单数据、筛选与表格行模板。

const CUSTOMERS = ["星河科技", "云杉零售", "蓝鲸物流", "青木教育", "北辰医疗", "麦田餐饮", "峰瑞制造", "白鹭文旅"];
const PRODUCTS = ["企业版席位", "数据看板模块", "自动化流程包", "私有部署年费", "培训与实施"];
const STATUSES = ["pending", "shipped", "done", "cancelled"];
const CHANNELS = ["web", "miniprogram", "store"];
const STATUS_TEXT = { pending: "待处理", shipped: "已发货", done: "已完成", cancelled: "已取消" };
const CHANNEL_TEXT = { web: "官网", miniprogram: "小程序", store: "门店" };

function buildOrders() {
  const orders = [];
  for (let i = 0; i < 24; i++) {
    const id = `ORD-${1001 + i}`;
    const status = STATUSES[i % STATUSES.length];
    const channel = CHANNELS[i % CHANNELS.length];
    orders.push({
      id,
      customer: CUSTOMERS[i % CUSTOMERS.length],
      product: PRODUCTS[i % PRODUCTS.length],
      quantity: 1 + (i % 7),
      amount: (1280 + i * 360) % 9800 + 680,
      status,
      channel,
      date: `2026-12-${String(1 + (i % 8)).padStart(2, "0")}`,
      items: [`${PRODUCTS[i % PRODUCTS.length]} ×${1 + (i % 7)}`, "标准实施服务 ×1"],
      timeline: [
        { label: "下单", time: `2026-12-${String(1 + (i % 8)).padStart(2, "0")} 09:${String(10 + i % 50).padStart(2, "0")}` },
        { label: "支付确认", time: `2026-12-${String(1 + (i % 8)).padStart(2, "0")} 10:${String(5 + i % 50).padStart(2, "0")}` },
        ...(status === "pending" ? [] : [{ label: "发货", time: `2026-12-${String(2 + (i % 7)).padStart(2, "0")} 14:20` }]),
      ],
    });
  }
  return orders;
}

export const ORDERS = buildOrders();

export function filterOrders(filters, routeQuery) {
  const keyword = (filters.keyword ?? "").trim().toLowerCase();
  return ORDERS.filter((o) => {
    if (filters.status && o.status !== filters.status) return false;
    if (filters.channel && o.channel !== filters.channel) return false;
    if (keyword) {
      const hay = `${o.id} ${o.customer} ${o.product}`.toLowerCase();
      if (!hay.includes(keyword)) return false;
    }
    // 路由 tab=archive 只看已取消/已完成；shipping 看已发货；all 不过滤。
    const tab = routeQuery?.tab ?? "all";
    if (tab === "shipping" && o.status !== "shipped") return false;
    if (tab === "archive" && !(o.status === "done" || o.status === "cancelled")) return false;
    return true;
  });
}

function esc(s) {
  return String(s ?? "").replace(/[&<>"']/g, (ch) => (
    { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[ch]
  ));
}

// orderRowsHTML 渲染订单表体：每个订单一行主行 + 一行可展开详情。
export function orderRowsHTML(orders, expandedIds) {
  const expanded = new Set(expandedIds);
  return orders.map((o) => {
    const isOpen = expanded.has(o.id);
    return `
      <tr class="order-row" data-order-id="${o.id}">
        <td class="col-expand">
          <button type="button" class="expand-btn" data-expand="${o.id}"
                  aria-expanded="${isOpen}" aria-label="展开 ${o.id} 详情">
            <span class="expand-icon" aria-hidden="true">${isOpen ? "▼" : "▶"}</span>
          </button>
        </td>
        <td class="mono">${o.id}</td>
        <td>${esc(o.customer)}</td>
        <td>${esc(o.product)}</td>
        <td class="num">${o.quantity}</td>
        <td class="num">¥${o.amount.toLocaleString("zh-CN")}</td>
        <td><span class="badge badge-${o.status}">${STATUS_TEXT[o.status]}</span></td>
        <td>${CHANNEL_TEXT[o.channel]}</td>
        <td class="mono muted">${o.date}</td>
      </tr>
      <tr class="order-detail-row" data-detail-for="${o.id}" ${isOpen ? "" : "hidden"}>
        <td colspan="9">
          <div class="order-detail">
            <div class="detail-block">
              <h4>订单明细</h4>
              <ul>${o.items.map((it) => `<li>${esc(it)}</li>`).join("")}</ul>
            </div>
            <div class="detail-block">
              <h4>流转记录</h4>
              <ol class="timeline">
                ${o.timeline.map((t) => `<li><span class="timeline-label">${esc(t.label)}</span><span class="mono muted">${esc(t.time)}</span></li>`).join("")}
              </ol>
            </div>
          </div>
        </td>
      </tr>`;
  }).join("");
}

export function customerCardsHTML() {
  return CUSTOMERS.map((name, i) => `
    <div class="customer-card">
      <div class="customer-avatar" aria-hidden="true">${name.slice(0, 1)}</div>
      <div>
        <strong>${name}</strong>
        <p class="muted">累计订单 ${12 + i * 3} 笔 · 最近联系 2026-12-0${(i % 8) + 1}</p>
      </div>
    </div>`).join("");
}

export { STATUS_TEXT, CHANNEL_TEXT, esc };
