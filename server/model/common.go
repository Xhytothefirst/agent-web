package model

type PageParam struct {
	Page     int `json:"page" query:"page"`
	PageSize int `json:"pageSize" query:"pageSize"`
}

const (
	defaultPageSize = 10
	maxPageSize     = 100
	// 限制页码，避免 (page-1)*pageSize 溢出 int。
	maxPage = 1_000_000
)

func (p *PageParam) Normalize() {
	if p.Page <= 0 {
		p.Page = 1
	}
	if p.Page > maxPage {
		p.Page = maxPage
	}
	if p.PageSize <= 0 || p.PageSize > maxPageSize {
		p.PageSize = defaultPageSize
	}
}

func (p PageParam) Offset() int {

	return (p.Page - 1) * p.PageSize
}
