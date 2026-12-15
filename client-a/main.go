package main

//client-a
import (
	"bytes"
	"fmt"
	"io"
	"net/http"
)

func main() {
	url := "http://localhost:8080/api/participant"
	body := `{"code":"U1","order_num":1}`

	resp, err := http.Post(url, "application/json", bytes.NewBufferString(body))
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
