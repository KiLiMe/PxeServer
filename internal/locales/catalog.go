// Package locales 是界面文案：一份 JSON 一种语言（zh-Hans.json 为源语言），
// 编译进程序；catalog.go 负责加载与格式化，catalog_gen.go 是 tools/localegen
// 按 JSON 生成的访问器。
package locales

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
)

// sourceLocale 是源语言：其它语言的键集合与占位符都要与它对齐。
const sourceLocale = "zh-Hans"

//go:embed *.json
var files embed.FS

// Store 是一份加载好的文案表：语言标签 → 键 → 文案。
type Store struct {
	messages map[string]map[string]string
	langs    []string
}

// Catalog 是编进程序里的全部文案，来自本目录的 *.json。
var Catalog = load()

func load() *Store {
	c := &Store{messages: map[string]map[string]string{}}
	entries, err := files.ReadDir(".")
	if err != nil {
		panic(err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		tag := strings.TrimSuffix(e.Name(), ".json")
		data, err := files.ReadFile(e.Name())
		if err != nil {
			panic(err)
		}
		raw := map[string]any{}
		if err := json.Unmarshal(data, &raw); err != nil {
			panic(fmt.Sprintf("locales: %s: %v", e.Name(), err))
		}
		msgs := map[string]string{}
		for k, v := range raw {
			// "@@locale" 是文件自述，"@key" 是占位符声明，都不是文案。
			if strings.HasPrefix(k, "@") {
				continue
			}
			if text, ok := v.(string); ok {
				msgs[k] = text
			}
		}
		c.messages[tag] = msgs
		c.langs = append(c.langs, tag)
	}
	slicesSort(c.langs)
	return c
}

// Source 返回源语言的标签。
func (c *Store) Source() string { return sourceLocale }

// Languages 返回所有语言，源语言排在最前。
func (c *Store) Languages() []string {
	out := make([]string, 0, len(c.langs))
	out = append(out, sourceLocale)
	for _, tag := range c.langs {
		if tag != sourceLocale {
			out = append(out, tag)
		}
	}
	return out
}

// Format 按 locale 取 key 的文案，并用 args 填占位符与复数。
// 找不到的键原样返回键名：界面上的键比空白更容易看清缺了哪条。
func (c *Store) Format(locale, key string, args map[string]any) string {
	text, ok := c.messages[c.match(locale)][key]
	if !ok {
		text, ok = c.messages[sourceLocale][key]
		if !ok {
			return key
		}
	}
	if len(args) == 0 || !strings.ContainsRune(text, '{') {
		return text
	}
	return format(text, args, c.match(locale))
}

// match 把语言标签归到文案表里有的一门语言：先精确，再按基语言（zh-* → zh-Hans），
// 都不认得就回落到源语言。
func (c *Store) match(locale string) string {
	tag := normalize(locale)
	if tag == "" {
		return sourceLocale
	}
	if _, ok := c.messages[tag]; ok {
		return tag
	}
	base := tag
	if i := strings.IndexByte(base, '-'); i >= 0 {
		base = base[:i]
	}
	if strings.EqualFold(base, "zh") {
		for _, lang := range c.langs {
			if strings.HasPrefix(strings.ToLower(lang), "zh") {
				return lang
			}
		}
	}
	for _, lang := range c.langs {
		if strings.EqualFold(lang, base) {
			return lang
		}
	}
	return sourceLocale
}

// chosen 是界面设置里选定的语言；空串表示跟随系统。
var chosen atomic.Value

// SetLocale 切换界面语言（BCP 47 标签；空串表示跟随系统）。
func SetLocale(tag string) { chosen.Store(normalize(tag)) }

// Locale 是当前界面语言：设置里选过的，没选就跟随系统。
func Locale() string {
	if tag, _ := chosen.Load().(string); tag != "" {
		return tag
	}
	return systemLocale()
}

// systemLocale 从环境变量读桌面偏好的语言；读不出来时用源语言。
func systemLocale() string {
	for _, name := range []string{"LANGUAGE", "LC_ALL", "LC_MESSAGES", "LANG"} {
		value := os.Getenv(name)
		if value == "" {
			continue
		}
		// LANGUAGE 可以是冒号分隔的偏好列表。
		for _, tag := range strings.Split(value, ":") {
			if tag = normalize(tag); tag != "" {
				return tag
			}
		}
	}
	return sourceLocale
}

// Messages 是某一门语言的文案访问器。
type Messages struct{ locale string }

// In 返回 locale 的文案访问器；"" 表示源语言。
func In(locale string) Messages { return Messages{locale: locale} }

// normalize 把语言标签整理成 BCP 47 的写法（zh_CN.UTF-8 → zh-CN）。
// 不认得的一律返回空串：C、POSIX 这类环境值就是这样被丢掉的。
func normalize(locale string) string {
	s := strings.TrimSpace(locale)
	if i := strings.IndexAny(s, ".@"); i >= 0 {
		s = s[:i]
	}
	s = strings.ReplaceAll(s, "_", "-")
	s = strings.Trim(s, "-")
	parts := strings.Split(s, "-")
	if len(parts) < 1 || len(parts[0]) < 2 || len(parts[0]) > 3 {
		return ""
	}
	for i, p := range parts {
		if p == "" {
			return ""
		}
		if i == 0 {
			for _, r := range p {
				if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')) {
					return ""
				}
			}
			parts[i] = strings.ToLower(p)
			continue
		}
		if len(p) <= 3 {
			// 两位的国家/地区代码（US、CN）全大写。
			parts[i] = strings.ToUpper(p)
		} else {
			// 四位的文字代码（Hans、Latn）首字母大写。
			parts[i] = strings.ToUpper(p[:1]) + strings.ToLower(p[1:])
		}
	}
	return strings.Join(parts, "-")
}

func slicesSort(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// format 展开消息里的占位符与复数：
//
//	{name}                                   直接换成本值
//	{name, plural, =0 {…} one {…} other {…}} 按数值选分支，# 换成数字
//
// 其它形式（不认识的 ICU 语法）原样留着，宁可显示原文也不吞掉内容。
func format(text string, args map[string]any, lang string) string {
	var b strings.Builder
	b.Grow(len(text))
	for i := 0; i < len(text); {
		open := strings.IndexByte(text[i:], '{')
		if open < 0 {
			b.WriteString(text[i:])
			break
		}
		open += i
		b.WriteString(text[i:open])
		closeIdx := matchBrace(text, open)
		if closeIdx < 0 {
			b.WriteString(text[open:])
			break
		}
		b.WriteString(expand(text[open+1:closeIdx], args, lang))
		i = closeIdx + 1
	}
	return b.String()
}

// matchBrace 返回与 text[open] 处的 '{' 配对的 '}' 下标，找不到返回 -1。
func matchBrace(text string, open int) int {
	depth := 0
	for i := open; i < len(text); i++ {
		switch text[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// expand 展开单个占位符（花括号之间的内容）。
func expand(body string, args map[string]any, lang string) string {
	parts := strings.SplitN(body, ",", 3)
	name := strings.TrimSpace(parts[0])
	if name == "" {
		return "{" + body + "}"
	}
	value, ok := args[name]
	if !ok {
		return "{" + body + "}"
	}
	if len(parts) == 1 {
		return fmt.Sprint(value)
	}
	kind := strings.TrimSpace(parts[1])
	if len(parts) < 3 || (kind != "plural" && kind != "selectordinal") {
		return "{" + body + "}"
	}
	n, isNumber := number(value)
	if !isNumber {
		return fmt.Sprint(value)
	}
	branch, found := pickPlural(parts[2], n, lang)
	if !found {
		return "{" + body + "}"
	}
	out := format(branch, args, lang)
	return strings.ReplaceAll(out, "#", formatNumber(n))
}

// pickPlural 从复数分支里按数值挑一条：先找精确的 =N，再按语言的复数类别，最后 other。
func pickPlural(spec string, n float64, lang string) (string, bool) {
	branches := map[string]string{}
	for i := 0; i < len(spec); {
		for i < len(spec) && (spec[i] == ' ' || spec[i] == '\t' || spec[i] == '\n' || spec[i] == '\r') {
			i++
		}
		if i >= len(spec) {
			break
		}
		start := i
		for i < len(spec) && spec[i] != ' ' && spec[i] != '{' {
			i++
		}
		key := spec[start:i]
		for i < len(spec) && spec[i] != '{' {
			i++
		}
		if i >= len(spec) || key == "" {
			break
		}
		end := matchBrace(spec, i)
		if end < 0 {
			break
		}
		branches[key] = spec[i+1 : end]
		i = end + 1
	}
	if len(branches) == 0 {
		return "", false
	}
	if text, ok := branches["="+formatNumber(n)]; ok {
		return text, true
	}
	if text, ok := branches[pluralCategory(lang, n)]; ok {
		return text, true
	}
	if text, ok := branches["other"]; ok {
		return text, true
	}
	return "", false
}

// pluralCategory 返回数值的 CLDR 复数类别（只区分 one 与 other）：
// 中文、日文、韩文等语言不分单复数；英语一类在恰好 1 时用 one。
func pluralCategory(lang string, n float64) string {
	base := strings.ToLower(lang)
	if i := strings.IndexByte(base, '-'); i >= 0 {
		base = base[:i]
	}
	switch base {
	case "zh", "ja", "ko", "vi", "th", "id", "ms", "lo", "my", "km", "yue":
		return "other"
	}
	if n == 1 {
		return "one"
	}
	return "other"
}

// number 把参数值转成数值：只支持整数与浮点，其它返回 false。
func number(v any) (float64, bool) {
	switch x := v.(type) {
	case int:
		return float64(x), true
	case int8:
		return float64(x), true
	case int16:
		return float64(x), true
	case int32:
		return float64(x), true
	case int64:
		return float64(x), true
	case uint:
		return float64(x), true
	case uint8:
		return float64(x), true
	case uint16:
		return float64(x), true
	case uint32:
		return float64(x), true
	case uint64:
		return float64(x), true
	case float32:
		return float64(x), true
	case float64:
		return x, true
	}
	return 0, false
}

// formatNumber 把数值写成正文：整数不带小数点。
func formatNumber(n float64) string {
	if n == float64(int64(n)) {
		return strconv.FormatInt(int64(n), 10)
	}
	return strconv.FormatFloat(n, 'f', -1, 64)
}
