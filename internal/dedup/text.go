package dedup

import (
	"regexp"
	"strings"
)

var (
	reENWord  = regexp.MustCompile(`[a-z0-9][a-z0-9+#.-]{1,}`)
	reZHRun   = regexp.MustCompile(`[\p{Han}]{2,}`)
	reENStart = regexp.MustCompile(`^[a-z0-9]`)
)

var stopBigrams = map[string]struct{}{
	"我们": {}, "你们": {}, "他们": {}, "这个": {}, "那个": {}, "一个": {}, "什么": {}, "怎么": {}, "可以": {},
	"没有": {}, "不是": {}, "就是": {}, "因为": {}, "所以": {}, "如果": {}, "但是": {}, "还是": {}, "已经": {},
	"自己": {}, "今日": {}, "最新": {}, "正式": {}, "宣布": {}, "表示": {},
}

// Tokenize 英文取词，中文取相邻双字（过滤停用词）。
func Tokenize(text string) map[string]struct{} {
	out := make(map[string]struct{})
	lower := strings.ToLower(text)
	for _, w := range reENWord.FindAllString(lower, -1) {
		out[w] = struct{}{}
	}
	for _, run := range reZHRun.FindAllString(lower, -1) {
		runes := []rune(run)
		for i := 0; i < len(runes)-1; i++ {
			pair := string(runes[i : i+2])
			if _, stop := stopBigrams[pair]; !stop {
				out[pair] = struct{}{}
			}
		}
	}
	return out
}

// TokenFound 支持精确命中以及 >=4 字符英文词的前缀命中。
func TokenFound(tok string, have map[string]struct{}) bool {
	if _, ok := have[tok]; ok {
		return true
	}
	if len(tok) >= 4 && reENStart.MatchString(tok) {
		for w := range have {
			if strings.HasPrefix(w, tok) {
				return true
			}
		}
	}
	return false
}

// Jaccard 返回两个词集合的 Jaccard 相似度及交集大小。
func Jaccard(a, b map[string]struct{}) (float64, int) {
	if len(a) == 0 || len(b) == 0 {
		return 0, 0
	}
	inter := 0
	small, large := a, b
	if len(a) > len(b) {
		small, large = b, a
	}
	for k := range small {
		if _, ok := large[k]; ok {
			inter++
		}
	}
	union := len(a) + len(b) - inter
	if union == 0 {
		return 0, 0
	}
	return float64(inter) / float64(union), inter
}
