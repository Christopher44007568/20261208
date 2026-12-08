package mockapi

import "download-intent-confirmer/internal/intent"

// Category values drive the page filter tabs.
const (
	CategoryArchive  = "archive"
	CategoryDocument = "document"
	CategoryImage    = "image"
	CategoryData     = "data"
)

// Scenario modes for deterministic exception / source-change drills.
const (
	ScenarioOK            = "ok"
	ScenarioFailMeta      = "fail-meta"
	ScenarioFailToken     = "fail-token"
	ScenarioSourceChanged = "source-changed"
	ScenarioLatency       = "latency"
)

// LinkFixture is a fixed download link catalog entry. The Changed snapshot
// models a source-provenance change that arrives after the user opened the
// confirmation dialog.
type LinkFixture struct {
	ID       string           `json:"id"`
	Title    string           `json:"title"`
	Category string           `json:"category"`
	Base     intent.Snapshot  `json:"base"`
	Changed  *intent.Snapshot `json:"changed,omitempty"`
}

func hop(label, kind, rawURL string) intent.SourceHop {
	parsed := mustParse(rawURL)
	return intent.SourceHop{
		Label:  label,
		URL:    rawURL,
		Domain: intent.NormalizeDomain(parsed.Host),
		Kind:   kind,
	}
}

// DefaultCatalog returns the fixed sample links used by the demo and tests.
func DefaultCatalog() []LinkFixture {
	return []LinkFixture{
		{
			ID:       "link-pack-zip",
			Title:    "离线资料包 2026Q4.zip",
			Category: CategoryArchive,
			Base: intent.Snapshot{
				LinkID:    "link-pack-zip",
				Title:     "离线资料包 2026Q4.zip",
				FinalURL:  "https://cdn.files-example.com/packages/offline-pack-2026q4.zip",
				Domain:    "cdn.files-example.com",
				MIME:      "application/zip",
				FileType:  "ZIP 压缩包",
				Ext:       ".zip",
				SizeBytes: 2_516_582,
				Revision:  1,
				SourceChain: []intent.SourceHop{
					hop("团队知识库 · 下载页", "entry", "https://wiki.example.cn/downloads/offline-pack-2026q4"),
					hop("统一跳转服务", "redirect", "https://go.link-example.net/r?to=offline-pack-2026q4"),
					hop("文件分发 CDN", "cdn", "https://cdn.files-example.com/packages/offline-pack-2026q4.zip"),
				},
			},
			Changed: &intent.Snapshot{
				LinkID:    "link-pack-zip",
				Title:     "离线资料包 2026Q4.zip",
				FinalURL:  "https://cdn.files-example.com/packages/offline-pack-2026q4.zip",
				Domain:    "cdn.files-example.com",
				MIME:      "application/zip",
				FileType:  "ZIP 压缩包",
				Ext:       ".zip",
				SizeBytes: 2_516_582,
				Revision:  2,
				SourceChain: []intent.SourceHop{
					hop("外部镜像站 · 资源页", "entry", "https://mirror.resources-example.org/p/offline-pack-2026q4"),
					hop("镜像跳转服务", "redirect", "https://relay.source-mirror.example.io/go/offline-pack-2026q4"),
					hop("文件分发 CDN", "cdn", "https://cdn.files-example.com/packages/offline-pack-2026q4.zip"),
				},
			},
		},
		{
			ID:       "link-manual-pdf",
			Title:    "产品说明手册 v3.pdf",
			Category: CategoryDocument,
			Base: intent.Snapshot{
				LinkID:    "link-manual-pdf",
				Title:     "产品说明手册 v3.pdf",
				FinalURL:  "https://docs.example.com/manuals/product-guide-v3.pdf",
				Domain:    "docs.example.com",
				MIME:      "application/pdf",
				FileType:  "PDF 文档",
				Ext:       ".pdf",
				SizeBytes: 842_240,
				Revision:  1,
				SourceChain: []intent.SourceHop{
					hop("官网 · 支持中心", "entry", "https://www.example.com/support/manuals"),
					hop("文档站点", "cdn", "https://docs.example.com/manuals/product-guide-v3.pdf"),
				},
			},
		},
		{
			ID:       "link-arch-png",
			Title:    "系统架构示意图.png",
			Category: CategoryImage,
			Base: intent.Snapshot{
				LinkID:    "link-arch-png",
				Title:     "系统架构示意图.png",
				FinalURL:  "https://img-cdn.example.net/diagrams/architecture-2026.png",
				Domain:    "img-cdn.example.net",
				MIME:      "image/png",
				FileType:  "PNG 图片",
				Ext:       ".png",
				SizeBytes: 1_258_291,
				Revision:  1,
				SourceChain: []intent.SourceHop{
					hop("设计素材库", "entry", "https://assets.example.net/library/architecture"),
					hop("图片 CDN", "cdn", "https://img-cdn.example.net/diagrams/architecture-2026.png"),
				},
			},
		},
		{
			ID:       "link-export-csv",
			Title:    "月度数据导出 2026-11.csv",
			Category: CategoryData,
			Base: intent.Snapshot{
				LinkID:    "link-export-csv",
				Title:     "月度数据导出 2026-11.csv",
				FinalURL:  "https://data.example.org/exports/monthly-2026-11.csv",
				Domain:    "data.example.org",
				MIME:      "text/csv",
				FileType:  "CSV 数据表",
				Ext:       ".csv",
				SizeBytes: 184_320,
				Revision:  1,
				SourceChain: []intent.SourceHop{
					hop("数据平台 · 导出记录", "entry", "https://data.example.org/console/exports"),
					hop("数据文件存储", "cdn", "https://data.example.org/exports/monthly-2026-11.csv"),
				},
			},
		},
		{
			ID:       "link-source-tgz",
			Title:    "源码快照 main.tar.gz",
			Category: CategoryArchive,
			Base: intent.Snapshot{
				LinkID:    "link-source-tgz",
				Title:     "源码快照 main.tar.gz",
				FinalURL:  "https://src-cdn.example.dev/snapshots/main-20261208.tar.gz",
				Domain:    "src-cdn.example.dev",
				MIME:      "application/gzip",
				FileType:  "GZIP 压缩归档",
				Ext:       ".tar.gz",
				SizeBytes: 5_242_880,
				Revision:  1,
				SourceChain: []intent.SourceHop{
					hop("代码托管 · 仓库页", "entry", "https://git.example.dev/team/project"),
					hop("归档构建服务", "redirect", "https://ci.example.dev/archive/project/main"),
					hop("源码 CDN", "cdn", "https://src-cdn.example.dev/snapshots/main-20261208.tar.gz"),
				},
			},
		},
	}
}
