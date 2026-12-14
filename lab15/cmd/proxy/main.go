package main

import (
	"log"
	"net/http"

	"github.com/gorilla/websocket"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	"lab15/proto"
)

func main() {
	listen := ":8008"
	agent := "185.102.139.161:8008"
	password := "bibbob"

	conn, err := grpc.NewClient(agent, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatal(err)
	}
	client := rexec.NewRemoteExecClient(conn)

	// Страница открыта как file://, браузер шлёт Origin: null — принимаем любой.
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		ws, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = ws.Close() }()

		for {
			_, cmd, err := ws.ReadMessage()
			if err != nil {
				return
			}
			reply, err := client.Run(r.Context(), &rexec.RunRequest{Password: password, Command: string(cmd)})
			out := reply.GetOutput()
			if err != nil {
				out = status.Convert(err).Message()
			}
			if err := ws.WriteMessage(websocket.TextMessage, []byte(out)); err != nil {
				return
			}
		}
	})

	log.Printf("сервер слушает %s", listen)
	log.Fatal(http.ListenAndServe(listen, nil))
}
