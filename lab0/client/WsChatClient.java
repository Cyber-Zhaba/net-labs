import javax.swing.BorderFactory;
import javax.swing.Box;
import javax.swing.JButton;
import javax.swing.JFrame;
import javax.swing.JLabel;
import javax.swing.JPanel;
import javax.swing.JScrollPane;
import javax.swing.JTextArea;
import javax.swing.JTextField;
import javax.swing.SwingUtilities;
import javax.swing.UIManager;
import java.awt.BorderLayout;
import java.awt.Dimension;
import java.awt.FlowLayout;
import java.awt.Font;
import java.awt.event.WindowAdapter;
import java.awt.event.WindowEvent;
import java.net.URI;
import java.net.URISyntaxException;
import java.net.http.HttpClient;
import java.net.http.WebSocket;
import java.time.Duration;
import java.time.LocalTime;
import java.time.format.DateTimeFormatter;
import java.util.concurrent.CompletionException;
import java.util.concurrent.CompletionStage;
import java.util.concurrent.ExecutionException;

public final class WsChatClient {

  private static final DateTimeFormatter TIME = DateTimeFormatter.ofPattern("HH:mm:ss");

  private static final String DEFAULT_HOST = "127.0.0.1";
  private static final String DEFAULT_PORT = "8080";

  private final HttpClient httpClient = HttpClient.newHttpClient();

  private volatile WebSocket socket;

  private JFrame frame;
  private JTextField hostField;
  private JTextField portField;
  private JButton connectButton;
  private JTextArea historyArea;
  private JTextField messageField;
  private JButton sendButton;

  private final String initialHost;
  private final String initialPort;

  private WsChatClient(String host, String port) {
    this.initialHost = host;
    this.initialPort = port;
  }

  private void show() {
    frame = new JFrame("Лабораторная работа №0 — WebSocket-клиент");
    frame.setDefaultCloseOperation(JFrame.DO_NOTHING_ON_CLOSE);
    frame.setLayout(new BorderLayout(0, 6));

    frame.add(buildConnectionPanel(), BorderLayout.NORTH);
    frame.add(buildHistoryPanel(), BorderLayout.CENTER);
    frame.add(buildInputPanel(), BorderLayout.SOUTH);

    frame.addWindowListener(new WindowAdapter() {
      @Override
      public void windowClosing(WindowEvent event) {
        WebSocket current = socket;
        if (current != null) {
          current.sendClose(WebSocket.NORMAL_CLOSURE, "окно закрыто");
        }
        frame.dispose();
        System.exit(0);
      }
    });

    setConnected(false);
    log("Укажите адрес и порт сервера и нажмите «Подключиться».");

    frame.setSize(720, 480);
    frame.setMinimumSize(new Dimension(480, 320));
    frame.setLocationRelativeTo(null);
    frame.setVisible(true);
  }

  private JPanel buildConnectionPanel() {
    hostField = new JTextField(initialHost, 14);
    portField = new JTextField(initialPort, 5);
    connectButton = new JButton("Подключиться");

    hostField.addActionListener(event -> onConnectButton());
    portField.addActionListener(event -> onConnectButton());
    connectButton.addActionListener(event -> onConnectButton());

    JPanel fields = new JPanel(new FlowLayout(FlowLayout.LEFT, 6, 0));
    fields.add(new JLabel("Хост:"));
    fields.add(hostField);
    fields.add(Box.createHorizontalStrut(6));
    fields.add(new JLabel("Порт:"));
    fields.add(portField);

    JPanel panel = new JPanel(new BorderLayout());
    panel.setBorder(BorderFactory.createEmptyBorder(8, 8, 0, 8));
    panel.add(fields, BorderLayout.CENTER);
    panel.add(connectButton, BorderLayout.EAST);
    return panel;
  }

  private JScrollPane buildHistoryPanel() {
    historyArea = new JTextArea();
    historyArea.setEditable(false);
    historyArea.setLineWrap(true);
    historyArea.setWrapStyleWord(true);
    historyArea.setFont(new Font(Font.MONOSPACED, Font.PLAIN, 13));

    JScrollPane scroll = new JScrollPane(historyArea);
    scroll.setBorder(BorderFactory.createCompoundBorder(
        BorderFactory.createEmptyBorder(0, 8, 0, 8),
        BorderFactory.createTitledBorder("История сообщений")));
    return scroll;
  }

  private JPanel buildInputPanel() {
    messageField = new JTextField();
    sendButton = new JButton("Отправить");

    messageField.addActionListener(event -> sendMessage());
    sendButton.addActionListener(event -> sendMessage());

    JPanel panel = new JPanel(new BorderLayout(6, 0));
    panel.setBorder(BorderFactory.createEmptyBorder(0, 8, 8, 8));
    panel.add(messageField, BorderLayout.CENTER);
    panel.add(sendButton, BorderLayout.EAST);
    return panel;
  }

  private void onConnectButton() {
    if (socket == null) {
      connect();
    } else {
      disconnect();
    }
  }

  private void connect() {
    String host = hostField.getText().trim();
    if (host.isEmpty()) {
      log("Ошибка: не указан адрес сервера.");
      return;
    }

    String portText = portField.getText().trim();
    int port;
    try {
      port = Integer.parseInt(portText);
    } catch (NumberFormatException error) {
      log("Ошибка: порт «" + portText + "» не является числом.");
      return;
    }
    if (port < 1 || port > 65535) {
      log("Ошибка: порт должен лежать в диапазоне 1..65535.");
      return;
    }

    URI uri;
    try {
      uri = new URI("ws://" + host + ":" + port + "/");
    } catch (URISyntaxException error) {
      log("Ошибка: некорректный адрес (" + error.getMessage() + ").");
      return;
    }

    connectButton.setEnabled(false);
    log("Подключение к " + uri + " ...");

    httpClient.newWebSocketBuilder()
        .connectTimeout(Duration.ofSeconds(10))
        .buildAsync(uri, new SocketListener())
        .whenComplete((webSocket, error) -> SwingUtilities.invokeLater(() -> {
          if (error != null) {
            log("Не удалось подключиться: " + describe(error));
            setConnected(false);
          } else {
            socket = webSocket;
            setConnected(true);
            log("Соединение установлено.");
          }
        }));
  }

  private void disconnect() {
    WebSocket current = socket;
    if (current == null) {
      setConnected(false);
      return;
    }

    connectButton.setEnabled(false);
    log("Закрытие соединения ...");
    current.sendClose(WebSocket.NORMAL_CLOSURE, "клиент завершил работу")
        .whenComplete((webSocket, error) -> SwingUtilities.invokeLater(() -> {
          if (error != null) {
            log("Ошибка при закрытии: " + describe(error));
          }
          setConnected(false);
        }));
  }

  private void sendMessage() {
    WebSocket current = socket;
    if (current == null) {
      log("Ошибка: нет соединения с сервером.");
      return;
    }

    String text = messageField.getText();
    if (text.isEmpty()) {
      return;
    }
    messageField.setText("");
    log("→ " + text);

    current.sendText(text, true).whenComplete((webSocket, error) -> {
      if (error != null) {
        SwingUtilities.invokeLater(() -> {
          log("Не удалось отправить сообщение: " + describe(error));
          setConnected(false);
        });
      }
    });
  }

  private final class SocketListener implements WebSocket.Listener {

    private final StringBuilder buffer = new StringBuilder();

    @Override
    public void onOpen(WebSocket webSocket) {
      webSocket.request(1);
    }

    @Override
    public CompletionStage<?> onText(WebSocket webSocket, CharSequence data,
        boolean last) {
      buffer.append(data);
      if (last) {
        String message = buffer.toString();
        buffer.setLength(0);
        log("← " + message);
      }
      webSocket.request(1);
      return null;
    }

    @Override
    public CompletionStage<?> onClose(WebSocket webSocket, int statusCode,
        String reason) {
      log("Соединение закрыто сервером (код " + statusCode
          + (reason.isEmpty() ? "" : ", причина: " + reason) + ").");
      SwingUtilities.invokeLater(() -> setConnected(false));
      return null;
    }

    @Override
    public void onError(WebSocket webSocket, Throwable error) {
      log("Соединение разорвано: " + describe(error));
      SwingUtilities.invokeLater(() -> setConnected(false));
    }
  }

  private void setConnected(boolean value) {
    if (!value) {
      socket = null;
    }
    connectButton.setEnabled(true);
    connectButton.setText(value ? "Отключиться" : "Подключиться");
    hostField.setEnabled(!value);
    portField.setEnabled(!value);
    messageField.setEnabled(value);
    sendButton.setEnabled(value);
    if (value) {
      messageField.requestFocusInWindow();
    }
  }

  private void log(String text) {
    final String line = "[" + LocalTime.now().format(TIME) + "] " + text;
    SwingUtilities.invokeLater(() -> {
      historyArea.append(line + "\n");
      historyArea.setCaretPosition(historyArea.getDocument().getLength());
    });
  }

  private static String describe(Throwable error) {
    Throwable cause = error;
    while ((cause instanceof CompletionException
        || cause instanceof ExecutionException)
        && cause.getCause() != null) {
      cause = cause.getCause();
    }
    String message = cause.getMessage();
    return (message == null || message.isEmpty())
        ? cause.getClass().getSimpleName()
        : message;
  }

  public static void main(String[] args) {
    String host = args.length > 0 ? args[0] : DEFAULT_HOST;
    String port = args.length > 1 ? args[1] : DEFAULT_PORT;

    try {
      UIManager.setLookAndFeel(UIManager.getSystemLookAndFeelClassName());
    } catch (Exception ignored) {
    }

    SwingUtilities.invokeLater(() -> new WsChatClient(host, port).show());
  }
}
