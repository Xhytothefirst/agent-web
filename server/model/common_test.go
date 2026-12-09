package model

import "testing"

// 前端分页假设：默认第 1 页、每页 10 条；非法值回退默认而非报错。
func TestPageParamNormalize(t *testing.T) {
	cases := []struct {
		name         string
		in           PageParam
		wantPage     int
		wantPageSize int
	}{
		{"zero values", PageParam{}, 1, defaultPageSize},
		{"negative page", PageParam{Page: -5, PageSize: 20}, 1, 20},
		{"page too large", PageParam{Page: maxPage + 1, PageSize: 20}, maxPage, 20},
		{"page size zero", PageParam{Page: 2, PageSize: 0}, 2, defaultPageSize},
		{"page size negative", PageParam{Page: 2, PageSize: -1}, 2, defaultPageSize},
		{"page size above max", PageParam{Page: 2, PageSize: maxPageSize + 1}, 2, defaultPageSize},
		{"valid", PageParam{Page: 3, PageSize: 50}, 3, 50},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := c.in
			p.Normalize()
			if p.Page != c.wantPage || p.PageSize != c.wantPageSize {
				t.Fatalf("got page=%d pageSize=%d, want page=%d pageSize=%d",
					p.Page, p.PageSize, c.wantPage, c.wantPageSize)
			}
		})
	}
}

func TestPageParamOffset(t *testing.T) {
	if got := (PageParam{Page: 1, PageSize: 10}).Offset(); got != 0 {
		t.Fatalf("page 1 offset = %d, want 0", got)
	}
	if got := (PageParam{Page: 3, PageSize: 10}).Offset(); got != 20 {
		t.Fatalf("page 3 offset = %d, want 20", got)
	}
}
