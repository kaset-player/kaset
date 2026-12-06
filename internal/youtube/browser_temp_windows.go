package youtube

import "errors"

func browserTempDir() (string, error) {
	return "", errors.New("Windows önizlemesinde tarayıcı oturumu desteklenmiyor")
}
