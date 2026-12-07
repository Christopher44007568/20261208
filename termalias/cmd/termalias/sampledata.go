package main

import "termalias/term"

func sampleConcepts() []term.Concept {
	return []term.Concept{
		{ID: "c_account", DisplayName: "账号", Definition: "用户在系统中的身份账户"},
		{ID: "c_ledger", DisplayName: "账目", Definition: "财务记账条目（与账号同形异义）"},
		{ID: "c_service", DisplayName: "服务", Definition: "对外提供的业务能力"},
	}
}

func sampleAliases() []term.Alias {
	return []term.Alias{
		// c_account: abbreviation + case + translation variants across modules.
		{ConceptID: "c_account", Module: "billing", Language: "en", Surface: "Account", Kind: term.KindFull,
			TextRefs: []term.TextRef{{Location: "billing/account.go:12", Excerpt: "type Account struct{}"}}},
		{ConceptID: "c_account", Module: "billing", Language: "en", Surface: "acct", Kind: term.KindAbbrev,
			TextRefs: []term.TextRef{{Location: "billing/invoice.go:40", Excerpt: "acctID := invoice.Owner"}}},
		{ConceptID: "c_account", Module: "billing", Language: "en", Surface: "ACCT", Kind: term.KindCase,
			TextRefs: []term.TextRef{{Location: "billing/report.go:8", Excerpt: "const ACCT = \"account\""}}},
		{ConceptID: "c_account", Module: "billing", Language: "zh", Surface: "账户", Kind: term.KindFull,
			TextRefs: []term.TextRef{{Location: "billing/zh.md:1", Excerpt: "账户余额查询"}}},
		{ConceptID: "c_account", Module: "billing", Language: "zh", Surface: "账号", Kind: term.KindTranslation,
			TextRefs: []term.TextRef{{Location: "billing/zh.md:9", Excerpt: "账号已冻结"}}},

		// c_account in a different module -> separate conflict group.
		{ConceptID: "c_account", Module: "auth", Language: "en", Surface: "Account", Kind: term.KindFull,
			TextRefs: []term.TextRef{{Location: "auth/login.go:22", Excerpt: "func LoadAccount(id string)"}}},
		{ConceptID: "c_account", Module: "auth", Language: "en", Surface: "acct", Kind: term.KindAbbrev,
			TextRefs: []term.TextRef{{Location: "auth/session.go:5", Excerpt: "acct := session.User"}}},

		// c_ledger shares the surface "账号" in zh -> homonym, never mergeable.
		{ConceptID: "c_ledger", Module: "billing", Language: "zh", Surface: "账号", Kind: term.KindFull,
			TextRefs: []term.TextRef{{Location: "billing/ledger.go:3", Excerpt: "// 账号：记账条目"}}},
		{ConceptID: "c_ledger", Module: "billing", Language: "zh", Surface: "账目", Kind: term.KindTranslation,
			TextRefs: []term.TextRef{{Location: "billing/ledger.go:17", Excerpt: "账目已结转"}}},

		// c_service abbreviation conflict.
		{ConceptID: "c_service", Module: "gateway", Language: "en", Surface: "Service", Kind: term.KindFull,
			TextRefs: []term.TextRef{{Location: "gateway/route.go:11", Excerpt: "route.Register(&Service{})"}}},
		{ConceptID: "c_service", Module: "gateway", Language: "en", Surface: "svc", Kind: term.KindAbbrev,
			TextRefs: []term.TextRef{{Location: "gateway/proxy.go:30", Excerpt: "svc.Forward(req)"}}},
	}
}

// newAliasBatch simulates a later incoming sync batch that adds a fresh
// surface to an existing group, forcing it back to pending.
func newAliasBatch() []term.Alias {
	return []term.Alias{
		{ConceptID: "c_service", Module: "gateway", Language: "en", Surface: "SVC", Kind: term.KindCase,
			TextRefs: []term.TextRef{{Location: "gateway/legacy.go:2", Excerpt: "SVC_TIMEOUT = 30"}}},
	}
}
