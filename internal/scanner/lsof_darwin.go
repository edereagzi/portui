//go:build darwin

package scanner

func init() {
	newLsofScanner = func() Scanner {
		return &LsofScanner{}
	}
}
