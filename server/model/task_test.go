package model

import (
	"encoding/json"
	"testing"
)

// 0 是有效值非空：序列化必须携带 current/total（环形图 NaN 的根因）。
func TestCacheTaskMarshalKeepsZero(t *testing.T) {
	cases := []struct {
		name string
		in   CacheTask
		want string
	}{
		{"zero current", CacheTask{Current: 0, Total: 5000}, `{"current":0,"total":5000}`},
		{"all zero", CacheTask{}, `{"current":0,"total":0}`},
		{"non-zero", CacheTask{Current: 1234, Total: 5000}, `{"current":1234,"total":5000}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			data, err := json.Marshal(c.in)
			if err != nil {
				t.Fatal(err)
			}
			if string(data) != c.want {
				t.Fatalf("got %s, want %s", data, c.want)
			}
			// Redis 写入路径（MarshalBinary）与直接 marshal 一致
			bin, err := c.in.MarshalBinary()
			if err != nil {
				t.Fatal(err)
			}
			if string(bin) != c.want {
				t.Fatalf("MarshalBinary got %s, want %s", bin, c.want)
			}
		})
	}
}
