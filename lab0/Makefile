all: server client

third_party/wsServer/libws.a:
	test -d third_party/wsServer || git clone https://github.com/Theldus/wsServer third_party/wsServer
	cd third_party/wsServer && git checkout --quiet ada968473fca66b6ac3935589056609dfaf23786
	make -C third_party/wsServer libws.a

server: build/server

build/server: server/server.c third_party/wsServer/libws.a
	mkdir -p build
	gcc -Wall -Wextra -O2 -std=c99 -I third_party/wsServer/include server/server.c third_party/wsServer/libws.a -o build/server -lpthread

client: build/classes/WsChatClient.class

build/classes/WsChatClient.class: client/WsChatClient.java
	mkdir -p build/classes
	javac -encoding UTF-8 -d build/classes client/WsChatClient.java

run-server: build/server
	./build/server 8080

run-client: build/classes/WsChatClient.class
	java -cp build/classes WsChatClient 127.0.0.1 8080

clean:
	rm -rf build

distclean:
	rm -rf build third_party

.PHONY: all server client run-server run-client clean distclean
