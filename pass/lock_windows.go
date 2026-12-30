//go:build windows

package pass

func lockServer(_ string) (func(), error) {
	return func() {}, nil
}
