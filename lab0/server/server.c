#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <inttypes.h>
#include <pthread.h>
#include <ws.h>

#define DEFAULT_PORT 8080

static pthread_mutex_t lock = PTHREAD_MUTEX_INITIALIZER;
static ws_cli_conn_t last_client;
static int has_client = 0;

void onopen(ws_cli_conn_t client) {
	char *cli = ws_getaddress(client);
	printf("Подключился клиент: %s\n", cli);
	fflush(stdout);
	ws_sendframe_txt(client, "hello world");
}

void onclose(ws_cli_conn_t client) {
	char *cli = ws_getaddress(client);
	printf("Клиент отключился: %s\n", cli);
	fflush(stdout);

	pthread_mutex_lock(&lock);
	if (has_client && last_client == client) {
		has_client = 0;
	}
	pthread_mutex_unlock(&lock);
}

void onmessage(ws_cli_conn_t client, const unsigned char *msg, uint64_t size,
	int type)
{
	(void)type;

	pthread_mutex_lock(&lock);
	last_client = client;
	has_client = 1;
	pthread_mutex_unlock(&lock);

	printf("Получено сообщение: %s (размер: %" PRIu64 ")\n", msg, size);
	printf("Ответ клиенту: ");
	fflush(stdout);
}

int main(int argc, char **argv) {
	uint16_t port = DEFAULT_PORT;
	char line[4096];

	if (argc > 1) {
		long value = strtol(argv[1], NULL, 10);
		if (value <= 0 || value > 65535) {
			fprintf(stderr, "Некорректный порт: %s\n", argv[1]);
			return EXIT_FAILURE;
		}
		port = (uint16_t)value;
	}

	struct ws_server server = {
		.host = "0.0.0.0",
		.port = port,
		.thread_loop = 1,
		.timeout_ms = 1000,
		.evs.onopen = &onopen,
		.evs.onclose = &onclose,
		.evs.onmessage = &onmessage
	};

	printf("Сервер слушает ws://0.0.0.0:%u\n", (unsigned)port);
	fflush(stdout);

	ws_socket(&server);

	while (fgets(line, sizeof(line), stdin) != NULL) {
		line[strcspn(line, "\n")] = '\0';
		if (line[0] == '\0') {
			continue;
		}

		pthread_mutex_lock(&lock);
		int available = has_client;
		ws_cli_conn_t target = last_client;
		pthread_mutex_unlock(&lock);

		if (!available) {
			printf("Отвечать некому: нет клиента, приславшего сообщение\n");
			fflush(stdout);
			continue;
		}

		if (ws_sendframe_txt(target, line) < 0) {
			printf("Не удалось отправить ответ\n");
		} else {
			printf("Отправлено клиенту: %s\n", line);
		}
		fflush(stdout);
	}

	return EXIT_SUCCESS;
}
