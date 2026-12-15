HOST = root@net2.yss.su
PORT = 8085

scanner: main.go index.html
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o scanner .

deploy: scanner
	ssh $(HOST) "mkdir -p /root/lab17; tmux kill-session -t lab17 2>/dev/null; true"
	scp scanner $(HOST):/root/lab17/scanner
	ssh $(HOST) "tmux new -d -s lab17 -c /root/lab17 ./scanner -addr :$(PORT)"

.PHONY: deploy
