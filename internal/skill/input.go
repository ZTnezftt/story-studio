package skill

import "fmt"

// Stop nested validation at the first invalid field. Only malformed input
// uses this path. Unexpected panics must remain visible to the caller.
type invalid struct{ message, path string }

func (e invalid) Error() string { return e.message }
func check(ok bool, message string) {
	if !ok {
		panic(invalid{message, ""})
	}
}
func checkAt(ok bool, path, message string) {
	if !ok {
		panic(invalid{message, path})
	}
}
func required(m M, k string) string {
	v := str(m, k)
	check(nonempty(v), "缺少文本 "+k)
	return v
}
func rows(m M, k string) []M {
	if list, ok := m[k].([]M); ok {
		return list
	}
	list, ok := m[k].([]any)
	check(ok, k+" 应为数组")
	out := make([]M, len(list))
	for i, v := range list {
		out[i], ok = v.(M)
		if !ok {
			check(false, fmt.Sprintf("%s/%d 应为对象", k, i))
		}
	}
	return out
}
func stringsOf(m M, k string) []string {
	if s, ok := m[k].([]string); ok {
		return s
	}
	list, ok := m[k].([]any)
	check(ok, k+" 需要文本数组")
	out := make([]string, len(list))
	for i, v := range list {
		out[i], ok = v.(string)
		check(ok && nonempty(out[i]), k+" 需要非空文本数组（取材使用段落短名）")
	}
	return out
}
func optionalRows(m M, k string) []M {
	if _, ok := m[k]; !ok {
		return nil
	}
	return rows(m, k)
}
func optionalStrings(m M, k string) []string {
	if _, ok := m[k]; !ok {
		return nil
	}
	return stringsOf(m, k)
}
func object(m M, k string) M { v, ok := m[k].(M); check(ok, k+" 应为对象"); return v }
