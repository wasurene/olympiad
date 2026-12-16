package main

//client-a
import (
	"embed"
	"io/fs"
	"log"
	"net/http"
)

//go:embed static
var staticFS embed.FS

func main() {
	sub, err := fs.Sub(staticFS, "static")
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.FS(sub)))
	log.Println("client-a на :3001")
	log.Fatal(http.ListenAndServe(":3001", mux))
}
