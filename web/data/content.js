// Long-form sample paragraphs used to preview each typographic scale.

export const SAMPLE_PARAGRAPHS = {
	latin: [
		'The multilingual typography adapter measures every paragraph again whenever the reader switches languages. Latin text relies on a moderate font size and a measure of roughly sixty-five characters per line, because lines that run longer make it hard for the eye to travel back to the next line without losing its place.',
		'When the service is temporarily unavailable, the local client retries the request with exponential backoff instead of discarding the draft. Each writing system keeps its own font size, line height and readable width, so a preference tuned for Latin prose never overwrites the settings reserved for Arabic or East Asian text.',
		'Printed pages consume the same CSS custom properties as the screen preview. As a result, the overflow report shown during editing remains accurate on paper, and any field that exceeds the readable measure is identified by name rather than by a vague warning.',
	],
	arabic: [
		'يعيد محوّل الطباعة متعدد اللغات قياس كل فقرة من جديد عندما يبدّل القارئ اللغة. تعتمد النصوص العربية على حجم خط أكبر وتباعد أسطر أكثر راحة، لأن الحروف العربية تمتد بصريًا وتحتاج إلى مساحة إضافية حتى تبقى المقاطع واضحة وسهلة القراءة في السطور الطويلة.',
		'عندما تكون الخدمة المحلية غير متاحة مؤقتًا، يحاول العميل إعادة الطلب بفترات انتظار متزايدة بدلًا من إلغاء العمل. يحتفظ كل نظام كتابة بحجم الخط وارتفاع السطر وعرض القراءة الخاص به، لذلك لا تمتد إعدادات النص اللاتيني إلى العربية أو نصوص شرق آسيا.',
		'تستخدم صفحات الطباعة نفس خصائص CSS المستخدمة في المعاينة على الشاشة، وبذلك يظل تقرير التجاوز دقيقًا عند الطباعة، ويُشار إلى كل حقل يتجاوز عرض القراءة باسم الحقل بدلًا من رسالة تحذير غامضة.',
	],
	east_asian: [
		'多语言字号行高适配器会在读者切换语言之后重新测量每一个段落。东亚文字通常采用更大的字号与更宽松的行高，因为汉字本身接近正方形，字间距较小，过密的排版会让长段落显得拥挤，读者也更难快速找到下一行的起点。',
		'当本地联调服务暂时不可用时，客户端会按照指数退避策略在本地重试，而不是直接丢弃当前修改。每一种文字系统都保存独立的字号、行高与可读行宽，因此为中文段落调整的比例不会覆盖拉丁文或阿拉伯文的配置。',
		'打印样式与屏幕预览共用同一组 CSS 自定义属性，所以编辑阶段看到的溢出报告在纸质页面上同样成立。任何超出可读行宽的设置都会定位到具体字段，而不是给出含义模糊的统一警告。',
	],
};

// Legacy payload exercising the restore-from-old-version flow.
export const LEGACY_SAMPLE = {
	version: '1.3',
	values: {
		'latin.font_size': 19,
		'latin.line_height': 1.6,
		'latin.measure_ch': 60,
		'arabic.fontSize': 18,
		'arabic.lineHeight': 1.75,
		'arabic.measure': 52,
		'cjk.font-size': 20,
		'cjk.line-height': 1.85,
		'cjk.readable-width': 38,
		'legacy.kerning': 0.4,
		'legacy.spacing-unit': 'rem',
	},
};
