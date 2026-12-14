//go:build !cgo

package service

import "fmt"

// 在未启用 cgo 的构建中, gojieba 分词能力不可用. 生产镜像使用 cgo 构建真实实现.

// JieBa 结巴分词
// [jieBaType]
//  1: 全模式
//  2: 精确模式
//  3: 搜索引擎模式
//  4: 词性标注
//  5: Tokenize 搜索引擎模式
//  6: Tokenize 默认模式
//  7: Extract
func JieBa(str string, jieBaType int) []interface{} {
	return []interface{}{fmt.Sprintf("分词需要 cgo 构建, 当前构建未启用 cgo (type=%d)", jieBaType)}
}
