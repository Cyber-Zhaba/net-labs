package main

import (
	"bufio"
	"fmt"
	"log"
	"os"

	"lab14/upload"
)

func main() {
	in := bufio.NewScanner(os.Stdin)

	fmt.Print("Путь до файла: ")
	in.Scan()
	path := in.Text()

	fmt.Print("Имя файла на сервере: ")
	in.Scan()
	name := in.Text()

	if err := upload.File(path, name); err != nil {
		log.Fatal(err)
	}
	fmt.Println("Файл загружен:", name)
}
