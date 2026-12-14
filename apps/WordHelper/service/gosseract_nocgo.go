//go:build !cgo

package service

import "fmt"

// 在未启用 cgo 的构建中, OCR 能力不可用. 生产镜像使用 cgo 构建真实实现.

// GetOCRVersion 返回 OCR 引擎版本
func GetOCRVersion() string {
	return "cgo disabled"
}

// GetOCRLanguages 返回 OCR 支持的语言包
func GetOCRLanguages() ([]string, error) {
	return nil, fmt.Errorf("OCR 需要 cgo 构建, 当前构建未启用 cgo")
}

// OCR 识别图片中的文字
func OCR(imgData []byte, lang string) (string, error) {
	return "", fmt.Errorf("OCR 需要 cgo 构建, 当前构建未启用 cgo")
}

// Huihua 灰度化图片
func Huihua(imgData []byte) []byte {
	return nil
}
