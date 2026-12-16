package main

import (
	"fmt"
	"io"
	"net/http"
)

//client-b

func main() {
	url := "http://localhost:8080/api/participant/U1"

	resp, err := http.Get(url)
	if err != nil {
		fmt.Println("ошибка запроса: ", err)
		return
	}

	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		fmt.Println("ошибка чтения: ", err)
		return
	}

	fmt.Println("статус: ", resp.StatusCode)
	fmt.Println("ответ: ", string(data))
}
