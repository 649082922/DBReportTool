// Package brands 提供随程序发布的服务商品牌素材。
package brands

import _ "embed"

// Preset 是一套封面与页头 Logo。
type Preset struct {
	ID     string
	Name   string
	Vendor string
	Cover  []byte
	Header []byte
}

var (
	//go:embed assets/advancedata_cover.png
	advancedataCover []byte
	//go:embed assets/advancedata_header.png
	advancedataHeader []byte
	//go:embed assets/sandata_cover.png
	sandataCover []byte
	//go:embed assets/sandata_header.png
	sandataHeader []byte
)

var presets = map[string]Preset{
	"advancedata": {
		ID: "advancedata", Name: "谨捷数据", Vendor: "谨捷数据",
		Cover: advancedataCover, Header: advancedataHeader,
	},
	"sandata": {
		ID: "sandata", Name: "晟数科技", Vendor: "晟数科技",
		Cover: sandataCover, Header: sandataHeader,
	},
}

// Get 返回内置品牌；返回的数据只读使用。
func Get(id string) (Preset, bool) {
	p, ok := presets[id]
	return p, ok
}
