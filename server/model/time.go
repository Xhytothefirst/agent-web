package model

import (
	"database/sql/driver"
	"fmt"
	"strings"
	"time"
)

const timeFormat = "2006-01-02 15:04:05"

type LocalTime time.Time

// MarshalJSON 序列化为自定义格式字符串
func (t LocalTime) MarshalJSON() ([]byte, error) {
	tt := time.Time(t)
	if tt.IsZero() {
		return []byte("null"), nil
	}
	return []byte(fmt.Sprintf("\"%s\"", tt.Format(timeFormat))), nil
}

// UnmarshalJSON 反序列化自定义格式字符串
func (t *LocalTime) UnmarshalJSON(data []byte) error {
	str := strings.Trim(string(data), "\"")
	if str == "" || str == "null" {
		return nil
	}
	parsed, err := time.ParseInLocation(timeFormat, str, time.Local)
	if err != nil {
		return err
	}
	*t = LocalTime(parsed)
	return nil
}

// Value 实现 driver.Valuer 接口，写入数据库时调用
func (t LocalTime) Value() (driver.Value, error) {
	tt := time.Time(t)
	if tt.IsZero() {
		return nil, nil
	}
	return tt, nil
}

// Scan 实现 sql.Scanner 接口，从数据库读取时调用
func (t *LocalTime) Scan(v any) error {
	if v == nil {
		*t = LocalTime{}
		return nil
	}

	switch value := v.(type) {
	case time.Time:
		*t = LocalTime(value)
		return nil
	case []byte:
		return t.parseString(string(value))
	case string:
		return t.parseString(value)
	default:
		return fmt.Errorf("cannot scan type %T into LocalTime", v)
	}
}

func (t *LocalTime) parseString(str string) error {
	if str == "" {
		*t = LocalTime{}
		return nil
	}
	// 常见数据库时间格式兜底
	layouts := []string{
		timeFormat,
		time.RFC3339,
		"2006-01-02T15:04:05.999999999Z07:00",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if parsed, err := time.ParseInLocation(layout, str, time.Local); err == nil {
			*t = LocalTime(parsed)
			return nil
		}
	}
	return fmt.Errorf("failed to parse time string: %s", str)
}
