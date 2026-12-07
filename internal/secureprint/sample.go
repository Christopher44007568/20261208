package secureprint

// SampleDocuments returns the demo dataset.
// doc-empty exists specifically so the API can demonstrate an explicit
// empty-result status rather than an ambiguous zero-length payload.
func SampleDocuments() []*Document {
	return []*Document{
		{
			ID: "doc-1001", Title: "员工综合档案", Revision: 3,
			Pages: []Page{
				{
					ID: "p1", Type: PageCover, Title: "封面", Revision: 3,
					Fields: []Field{
						{Key: "docName", Label: "文档名称", Value: "员工综合档案"},
						{Key: "owner", Label: "归属部门", Value: "人力资源部"},
						{Key: "notice", Label: "说明", Value: `打印前请确认 <b>安全策略</b>，<script>alert('xss')</script>脚本不会执行。`},
					},
				},
				{
					ID: "p2", Type: PageProfile, Title: "个人信息", Revision: 3,
					Fields: []Field{
						{Key: "name", Label: "姓名", Value: "张伟"},
						{Key: "idNumber", Label: "身份证号", Value: "310101199001011234", Sensitive: true},
						{Key: "phone", Label: "手机号", Value: "13800001111"},
						{Key: "homeAddress", Label: "家庭住址", Value: "上海市浦东新区示例路 88 号"},
						{Key: "hobby", Label: "兴趣", Value: `<img src=x onerror="alert(1)"> 摄影`},
					},
				},
				{
					ID: "p3", Type: PageFinance, Title: "薪酬信息", Revision: 3,
					Fields: []Field{
						{Key: "department", Label: "部门", Value: "平台研发"},
						{Key: "salary", Label: "月薪", Value: "32,000 CNY", Sensitive: true},
						{Key: "bankAccount", Label: "银行账号", Value: "6222 0202 0000 1234 567"},
						{Key: "transactionDetail", Label: "最近交易", Value: `<a href="javascript:steal()">奖金发放</a>`},
					},
				},
				{
					ID: "p4", Type: PageMedical, Title: "体检摘要", Revision: 3,
					Fields: []Field{
						{Key: "hospital", Label: "体检机构", Value: "市中心医院"},
						{Key: "diagnosis", Label: "诊断结论", Value: "轻度近视", Sensitive: true},
						{Key: "prescription", Label: "处方", Value: "维生素 A"},
					},
				},
			},
		},
		{
			ID: "doc-empty", Title: "空归档文档", Revision: 1, Pages: []Page{},
		},
	}
}
