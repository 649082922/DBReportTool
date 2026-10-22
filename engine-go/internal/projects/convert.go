// Info -> docx.ProjectInfo 转换（GUI 与 CLI 共用）。
package projects

import (
	"dbreporttool/internal/brands"
	"dbreporttool/internal/docx"
)

// ToDocx 转引擎注入参数：内置品牌补 Logo 与默认服务公司。
func (p Info) ToDocx() docx.ProjectInfo {
	info := docx.ProjectInfo{
		Name:   p.Name, // 项目名称 → 封面大标题/项目名称格首选
		Client: p.Client, Vendor: p.Vendor, Inspector: p.Inspector, Auditor: p.Auditor,
		CoverLogoPath: p.CoverLogo, HeaderLogoPath: p.HeaderLogo, LogoPath: p.Logo,
	}
	if preset, ok := brands.Get(p.Brand); ok {
		info.CoverLogo = preset.Cover
		info.HeaderLogo = preset.Header
		if info.Vendor == "" {
			info.Vendor = preset.Vendor
		}
	}
	return info
}
