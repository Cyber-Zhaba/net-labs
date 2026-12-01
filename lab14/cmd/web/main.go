package main

import (
	_ "embed"
	"fmt"
	"log"
	"net/http"

	"lab14/upload"
)

var page []byte

func main() {
	listen := "localhost:8080"

	http.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(page)
	})

	http.HandleFunc("POST /upload", func(w http.ResponseWriter, r *http.Request) {
		name := r.FormValue("name")
		if err := upload.File(r.FormValue("path"), name); err != nil {
			_, _ = fmt.Fprintln(w, "Ошибка:", err)
			return
		}
		_, _ = fmt.Fprintln(w, "Файл загружен:", name)
	})

	log.Printf("откройте http://%s", listen)
	log.Fatal(http.ListenAndServe(listen, nil))
}
