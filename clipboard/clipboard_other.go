//go:build !windows

package clipboard

// WriteText 在非 Windows 平台不可用；保留签名让上层可以交叉编译。
func WriteText(string) bool {
	return false
}
