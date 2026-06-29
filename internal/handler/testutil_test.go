package handler

import (
	"io"
	"net/http"
	"testing"
)

// httpGet выполняет GET-запрос и возвращает тело ответа целиком.
// Тестовый хелпер - в продовом коде использовался бы более строгий клиент с таймаутами.
func httpGet(t *testing.T, url string) ([]byte, error) {
	t.Helper()

	resp, err := http.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	return io.ReadAll(resp.Body)
}

// httpGetRaw выполняет GET-запрос и возвращает сам http.Response без чтения тела -
// используется, когда тесту нужен только статус-код.
func httpGetRaw(url string) (*http.Response, error) {
	return http.Get(url)
}
