package main

import (
	"context"
	"log"
	"net"
	"os/exec"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"lab15/proto"
)

type server struct {
	rexec.UnimplementedRemoteExecServer
	password string
}

func (s *server) Run(ctx context.Context, req *rexec.RunRequest) (*rexec.RunReply, error) {
	if req.GetPassword() != s.password {
		return nil, status.Error(codes.PermissionDenied, "неверный пароль")
	}

	out, _ := exec.CommandContext(ctx, "sh", "-c", req.GetCommand()).CombinedOutput()
	return &rexec.RunReply{Output: string(out)}, nil
}

func main() {
	listen := ":8008"
	password := "bibbob"

	lis, err := net.Listen("tcp", listen)
	if err != nil {
		log.Fatal(err)
	}

	s := grpc.NewServer()
	rexec.RegisterRemoteExecServer(s, &server{password: password})
	log.Printf("сервер слушает %s", listen)
	log.Fatal(s.Serve(lis))
}
